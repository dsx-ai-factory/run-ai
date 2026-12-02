// SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
// SPDX-License-Identifier: Apache-2.0

// Command hf-estimate exercises the model-metadata stage of catalog right-sizing.
package main

import (
	"bytes"
	"context"
	_ "embed"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"log"
	"mime"
	"net/http"
	"os"
	"os/exec"
	"time"
)

//go:embed estimate.py
var worker string

const path = "/api/v1/catalog/right-sizing/estimate"
const limit = 16 << 10

func problem(status int, code, message string) (int, []byte) {
	return status, fmt.Appendf(nil, `{"reasonCode":%q,"reason":%q}`, code, message)
}

func estimate(ctx context.Context, python string, input io.Reader) (int, []byte) {
	data, err := io.ReadAll(io.LimitReader(input, limit+1))
	if err != nil || !json.Valid(data) || len(data) > limit {
		return problem(400, "invalid_request", "Expected a JSON request of at most 16 KiB.")
	}
	ctx, cancel := context.WithTimeout(ctx, 90*time.Second)
	defer cancel()
	// The parent owns cleanup even if the deadline kills the Python worker.
	dir, err := os.MkdirTemp("", "runai-model-estimate-*")
	if err != nil {
		return problem(503, "worker_unavailable", "Could not create a temporary snapshot directory.")
	}
	defer func() {
		if err := os.RemoveAll(dir); err != nil {
			log.Printf("clean up model snapshot: %v", err)
		}
	}()
	cmd := exec.CommandContext(ctx, python, "-I", "-c", worker)
	cmd.Env = append(os.Environ(), "TMPDIR="+dir, "HF_HOME="+dir, "HF_TOKEN=", "HF_TOKEN_PATH="+os.DevNull,
		"HF_HUB_CACHE="+dir, "HF_HUB_OFFLINE=1")
	cmd.Stdin = bytes.NewReader(data)
	cmd.Stderr = os.Stderr
	output, err := cmd.Output()
	if ctx.Err() != nil {
		return problem(503, "estimate_interrupted", "The estimate timed out or was cancelled.")
	}
	if err == nil && json.Valid(output) {
		return 200, output
	}
	var exit *exec.ExitError
	if errors.As(err, &exit) && json.Valid(output) {
		switch exit.ExitCode() {
		case 2:
			return 400, output
		case 3:
			return 404, output
		case 4:
			return 503, output
		}
	}
	return problem(503, "worker_unavailable", "Check the Python interpreter and pinned hf-mem installation.")
}

func handler(python string) http.Handler {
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
				status, body = estimate(r.Context(), python, r.Body)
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
	python := flag.String("python", "python3", "Python interpreter with the pinned worker requirements installed")
	serve := flag.Bool("serve", false, "serve the local catalog PoC API instead of reading one JSON request from stdin")
	port := flag.Int("port", 8081, "loopback HTTP port")
	flag.Parse()
	if *serve {
		server := &http.Server{
			Addr:              fmt.Sprintf("127.0.0.1:%d", *port),
			Handler:           handler(*python),
			ReadHeaderTimeout: 5 * time.Second,
			ReadTimeout:       10 * time.Second,
			WriteTimeout:      100 * time.Second,
			IdleTimeout:       30 * time.Second,
		}
		log.Printf("Listening on http://%s%s", server.Addr, path)
		log.Fatal(server.ListenAndServe())
	}
	status, body := estimate(context.Background(), *python, os.Stdin)
	fmt.Println(string(bytes.TrimSpace(body)))
	if status != 200 {
		os.Exit(1)
	}
}
