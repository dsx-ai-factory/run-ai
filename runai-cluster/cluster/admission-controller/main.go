/*
 * SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
 * SPDX-License-Identifier: Apache-2.0
 */

package main

import (
	"context"
	"log"

	"github.com/rs/zerolog"

	"github.com/dsx-ai-factory/run-ai/runai-cluster/cluster/admission-controller/pkg/config"
	"github.com/dsx-ai-factory/run-ai/runai-cluster/cluster/admission-controller/pkg/server"
	rcpconfig "github.com/dsx-ai-factory/run-ai/runai-common-packages/config"

	_ "github.com/dsx-ai-factory/run-ai/runai-common-packages/fips"
)

func initLogging(useDebugLogLevel bool) {
	if !useDebugLogLevel {
		zerolog.SetGlobalLevel(zerolog.InfoLevel)
	} else {
		zerolog.SetGlobalLevel(zerolog.DebugLevel)
	}
}

func main() {
	if err := rcpconfig.Register[*config.AdmissionControllerConfig](); err != nil {
		log.Fatalf("Failed to register configuration: %v", err)
	}
	initLogging(config.Config().UseDebugLogLevel)

	ctx, cancel := context.WithCancel(context.Background())
	defer func() {
		cancel()
	}()

	server := server.NewServer()
	err := server.Start(ctx)
	if err != nil {
		log.Printf("Failed to start: %v", err)
	}
}
