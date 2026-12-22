# SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
# SPDX-License-Identifier: Apache-2.0

SERVICE_NAME=workflow-wrapper
include ../../../build/makefile/runai-cluster.mk
include ../../../build/makefile/index.mk
DOCKER_WORK_DIR=${DOCKER_WORK_DIR_CLUSTER}
# The build names the files rather than the package, which skips Go's VCS stamping: its git status of the whole
# monorepo is very slow in the build container.
BUILD_IN_PATH=$(filter-out %_test.go,$(wildcard cmd/*.go))

OS=linux
# Keep tests native while ensuring that the amd64 artifact contains an amd64 binary.
build-go-amd: override ARCH=amd64

.PHONY: build test lint validate format test-dev

build: build-go

test: test-go

test-dev:
	go test ./cmd/...

lint: lint-go

validate:
	test -z "$$(gofmt -l cmd)"
	git diff --check -- .

format: format-go
