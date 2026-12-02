// SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
// SPDX-License-Identifier: Apache-2.0

package services

import (
	"context"
	"net/http"
	"time"

	"github.com/dsx-ai-factory/run-ai/control-plane/catalog-service/internal/generated/pkg/api"
	catalogconfig "github.com/dsx-ai-factory/run-ai/control-plane/catalog-service/pkg/config"
	"github.com/dsx-ai-factory/run-ai/control-plane/catalog-service/pkg/services/modelmemory"
)

type ModelMemoryAPIService struct{ calculator *modelmemory.Service }

func NewModelMemoryAPIService(settings *catalogconfig.ModelMemory) *ModelMemoryAPIService {
	client := &http.Client{Timeout: time.Duration(settings.HubRequestTimeoutSec) * time.Second}
	return &ModelMemoryAPIService{calculator: modelmemory.New(settings.HubBaseURL, client, time.Duration(settings.CacheTTLSeconds)*time.Second, settings.Timeout(), settings.MaxConcurrent)}
}

func (s *ModelMemoryAPIService) CalculateModelMemory(ctx context.Context, request api.ModelMemoryRequest) (api.ImplResponse, error) {
	result, err := s.calculator.Calculate(ctx, request)
	if err != nil {
		return api.Response(int(err.Code), err), nil
	}
	return api.Response(http.StatusOK, result), nil
}
