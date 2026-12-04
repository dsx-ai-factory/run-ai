// SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
// SPDX-License-Identifier: Apache-2.0

// Package modelmemory calculates inference memory from immutable checkpoint metadata.
package modelmemory

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"regexp"
	"strings"
	"time"

	"github.com/dsx-ai-factory/run-ai/control-plane/catalog-service/internal/generated/pkg/api"
	"github.com/dsx-ai-factory/run-ai/runai-common-packages/cache/v2"
	"github.com/dsx-ai-factory/run-ai/runai-common-packages/cache/v2/options"
	"github.com/dsx-ai-factory/run-ai/runai-common-packages/logging"
	"github.com/dsx-ai-factory/run-ai/runai-common-packages/runaictx"
)

const (
	estimatorVersion  = "runai-tp-v1"
	hubUnavailable    = "hub_unavailable"
	defaultRevision   = "main"
	statusEstimated   = "estimated"
	statusUnavailable = "unavailable"
	familyGPTOss      = "gpt_oss"
)
const modelPart = `[a-zA-Z0-9_][a-zA-Z0-9._-]{0,95}`

var modelPattern = regexp.MustCompile("^(" + modelPart + "/)?" + modelPart + "$")
var shaPattern = regexp.MustCompile(`^[0-9a-f]{40}$`)

type estimateRequest struct {
	Model, Revision string
	Context, Batch  int64
}

type apiProblem struct {
	status        int
	code, message string
}

func (p *apiProblem) Error() string { return p.message }

type Service struct {
	hub            hubClient
	timeout        time.Duration
	slots          chan struct{}
	cacheAvailable bool
}

func New(base string, client *http.Client, ttl, timeout time.Duration, maxConcurrent int) *Service {
	err := cache.RegisterStore[api.ModelMemoryResponse](options.Ttl(ttl), options.MaxRecordSizeKB(64))
	if err != nil {
		logging.Warnf("Failed to register model memory cache: %v", err)
	}
	return &Service{hub: hubClient{strings.TrimRight(base, "/"), client}, timeout: timeout, slots: make(chan struct{}, maxConcurrent), cacheAvailable: err == nil}
}

func normalize(in api.ModelMemoryRequest) (estimateRequest, error) {
	req := estimateRequest{Model: strings.TrimSuffix(strings.TrimPrefix(in.Model, "https://huggingface.co/"), "/"), Revision: defaultRevision, Batch: 1}
	if !modelPattern.MatchString(req.Model) || strings.Contains(req.Model, "..") || strings.Contains(req.Model, "--") {
		return req, errors.New("model must be a Hugging Face model ID or canonical model URL")
	}
	if in.Revision != nil {
		req.Revision = *in.Revision
	}
	if req.Revision != defaultRevision && !shaPattern.MatchString(req.Revision) {
		return req, errors.New("revision must be main or a full lowercase commit SHA")
	}
	if in.ContextLength != nil {
		req.Context = *in.ContextLength
		if req.Context < 1 || req.Context > 1<<31-1 {
			return req, errors.New("contextLength must be between 1 and 2147483647")
		}
	}
	if in.BatchSize != nil {
		req.Batch = *in.BatchSize
	}
	if req.Batch < 1 || req.Batch > 1024 {
		return req, errors.New("batchSize must be between 1 and 1024")
	}
	return req, nil
}

func (s *Service) key(req estimateRequest, sha string) string {
	return fmt.Sprintf("%s:%s:%s@%s:%d:%d", estimatorVersion, s.hub.base, req.Model, sha, req.Context, req.Batch)
}

func (s *Service) cached(ctx context.Context, key string) *api.ModelMemoryResponse {
	if s.cacheAvailable {
		result, err := cache.Get[api.ModelMemoryResponse](ctx, key)
		if err == nil {
			return result
		}
	}
	return nil
}

// Calculate resolves mutable refs before consulting the cache. A pinned cache hit
// can be served without reaching the Hub. Only successful calculations are cached.
func (s *Service) Calculate(ctx context.Context, in api.ModelMemoryRequest) (api.ModelMemoryResponse, *api.Error) {
	var result api.ModelMemoryResponse
	req, err := normalize(in)
	if err != nil {
		return result, api.NewError(400, "Invalid memory estimate request", err)
	}
	ctx, cancel := context.WithTimeout(ctx, s.timeout)
	defer cancel()
	if req.Revision != defaultRevision {
		if hit := s.cached(ctx, s.key(req, req.Revision)); hit != nil {
			return *hit, nil
		}
	}
	select {
	case s.slots <- struct{}{}:
		defer func() { <-s.slots }()
	default:
		return result, api.NewError(503, "Model memory calculator is busy", nil)
	}
	info, err := s.hub.resolve(ctx, req)
	if err != nil {
		return unavailable(ctx, req.Model, "", err)
	}
	key := s.key(req, info.SHA)
	if req.Revision == defaultRevision {
		if hit := s.cached(ctx, key); hit != nil {
			return *hit, nil
		}
	}
	cp, err := s.hub.snapshot(ctx, req, info)
	if err != nil {
		return unavailable(ctx, req.Model, info.SHA, err)
	}
	result, err = calculate(req, cp)
	if err != nil {
		return unavailable(ctx, req.Model, info.SHA, err)
	}
	if s.cacheAvailable && result.Status == statusEstimated {
		if err := cache.Set(ctx, key, result); err != nil {
			logging.WithCtx(runaictx.LoggerHook(ctx)).Warnf("Failed to cache model memory estimate: %v", err)
		}
	}
	return result, nil
}

func unavailable(ctx context.Context, model, revision string, err error) (api.ModelMemoryResponse, *api.Error) {
	var result api.ModelMemoryResponse
	if ctx.Err() != nil {
		return result, api.NewError(http.StatusServiceUnavailable, "Model memory calculation interrupted", ctx.Err())
	}
	var failure *apiProblem
	if errors.As(err, &failure) {
		return result, api.NewError(failure.status, failure.code, errors.New(failure.message))
	}
	return api.ModelMemoryResponse{
		Model: model, Revision: revision, EstimatorVersion: estimatorVersion, Status: statusUnavailable,
		Layouts: []api.ModelMemoryLayout{}, ReasonCode: "unsupported_metadata", Reason: err.Error(),
	}, nil
}
