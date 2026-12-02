// SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
// SPDX-License-Identifier: Apache-2.0

// Command hf-estimate exercises the model-metadata stage of catalog right-sizing.
package main

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"log"
	"mime"
	"net/http"
	"os"
	"regexp"
	"strings"
	"time"
)

const path = "/api/v1/catalog/right-sizing/estimate"
const limit = 16 << 10

type apiProblem struct {
	status int
	Code   string `json:"reasonCode"`
	Reason string `json:"reason"`
}

func (p *apiProblem) Error() string { return p.Reason }

func response(status int, value any) (int, []byte) {
	body, err := json.Marshal(value)
	if err != nil {
		return 500, []byte(`{"reasonCode":"internal_error","reason":"Cannot encode estimate."}`)
	}
	return status, body
}

func problem(status int, code, message string) (int, []byte) {
	return response(status, &apiProblem{status, code, message})
}

type estimateRequest struct {
	Model, Revision string
	Context, Batch  int64
}

const modelPart = `[a-zA-Z0-9_][a-zA-Z0-9._-]{0,95}`

var modelPattern = regexp.MustCompile("^(" + modelPart + "/)?" + modelPart + "$")
var shaPattern = regexp.MustCompile(`^[0-9a-f]{40}$`)

func parseRequest(input io.Reader) (estimateRequest, error) {
	req := estimateRequest{Revision: "main", Batch: 1}
	data, err := io.ReadAll(io.LimitReader(input, limit+1))
	var fields map[string]json.RawMessage
	if err != nil || len(data) > limit || json.Unmarshal(data, &fields) != nil || fields == nil {
		return req, errors.New("expected a JSON object of at most 16 KiB")
	}
	for name, raw := range fields {
		switch name {
		case "model":
			err = json.Unmarshal(raw, &req.Model)
		case "revision":
			err = json.Unmarshal(raw, &req.Revision)
		case "contextLength":
			err = json.Unmarshal(raw, &req.Context)
		case "batchSize":
			err = json.Unmarshal(raw, &req.Batch)
		default:
			return req, fmt.Errorf("unknown request field %q", name)
		}
		if err != nil || string(raw) == "null" {
			return req, fmt.Errorf("invalid value for %s", name)
		}
	}
	req.Model = strings.TrimSuffix(strings.TrimPrefix(req.Model, "https://huggingface.co/"), "/")
	if !modelPattern.MatchString(req.Model) || strings.Contains(req.Model, "..") || strings.Contains(req.Model, "--") {
		return req, errors.New("model must be a public Hub ID or model URL")
	}
	if req.Revision != "main" && !shaPattern.MatchString(req.Revision) {
		return req, errors.New("revision must be main or a full commit SHA")
	}
	if _, ok := fields["contextLength"]; ok && (req.Context < 1 || req.Context > 1<<31-1) {
		return req, errors.New("invalid contextLength")
	}
	if req.Batch < 1 || req.Batch > 1024 {
		return req, errors.New("batchSize must be from 1 through 1024")
	}
	return req, nil
}

func estimate(ctx context.Context, hub hubClient, input io.Reader) (int, []byte) {
	req, err := parseRequest(input)
	if err != nil {
		return problem(400, "invalid_request", err.Error())
	}
	ctx, cancel := context.WithTimeout(ctx, 90*time.Second)
	defer cancel()
	cp, err := hub.snapshot(ctx, req)
	if err == nil {
		var result estimateResult
		result, err = calculate(req, cp)
		if err == nil {
			return response(200, result)
		}
	}
	if ctx.Err() != nil {
		return problem(503, "estimate_interrupted", "The estimate timed out or was cancelled.")
	}
	var p *apiProblem
	if errors.As(err, &p) {
		return response(p.status, p)
	}
	return response(200, map[string]string{"status": "unavailable", "reasonCode": "unsupported_metadata", "reason": err.Error()})
}

func handler(hub hubClient) http.Handler {
	mux := http.NewServeMux()
	slots := make(chan struct{}, 2)
	mux.HandleFunc("POST "+path, func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		media, _, _ := mime.ParseMediaType(r.Header.Get("Content-Type"))
		var status int
		var body []byte
		if media != "application/json" {
			status, body = problem(415, "invalid_media_type", "Use application/json.")
		} else {
			select {
			case slots <- struct{}{}:
				defer func() { <-slots }()
				status, body = estimate(r.Context(), hub, r.Body)
			default:
				status, body = problem(503, "worker_busy", "Retry after the current estimates finish.")
			}
		}
		w.WriteHeader(status)
		if _, err := w.Write(body); err != nil {
			log.Print(err)
		}
	})
	return mux
}

func main() {
	hub := hubClient{base: "https://huggingface.co", http: &http.Client{Timeout: 15 * time.Second}}
	serve := flag.Bool("serve", false, "serve the local catalog PoC API instead of reading one JSON request from stdin")
	port := flag.Int("port", 8081, "loopback HTTP port")
	flag.Parse()
	if *serve {
		server := &http.Server{
			Addr:              fmt.Sprintf("127.0.0.1:%d", *port),
			Handler:           handler(hub),
			ReadHeaderTimeout: 5 * time.Second,
			ReadTimeout:       10 * time.Second,
			WriteTimeout:      100 * time.Second,
			IdleTimeout:       30 * time.Second,
		}
		log.Printf("Listening on http://%s%s", server.Addr, path)
		log.Fatal(server.ListenAndServe())
	}
	status, body := estimate(context.Background(), hub, os.Stdin)
	fmt.Println(string(bytes.TrimSpace(body)))
	if status != 200 {
		os.Exit(1)
	}
}
