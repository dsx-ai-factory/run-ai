# SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
# SPDX-License-Identifier: Apache-2.0

GINKGO_PROCS?=4
GINKGO_COMPILERS?=4
GINKGO_TIMEOUT?=9m

include ../../build/makefile/control-plane.mk
include ../../build/makefile/index.mk

OPENAPI_GENERATOR_VERSION_SERVER=v7.12.0
OPENAPI_GENERATOR_VERSION_CLIENT_GO=v7.12.0

# Change for every new service
SERVICE_NAME=cluster-service

VERSIONED_CLIENT=true

GITHUB_REPO_NAME=run-ai
SHARED_PACKAGES_PATH=pkg
OPENAPI_CLIENT_NAME_GO=client
SHARED_PACKAGES_PATH_ABS=control-plane/cluster-service/pkg

GINKGO_COMMAND+=--skip-package=integration-tests

PACKAGE=github.com/dsx-ai-factory/run-ai/control-plane/cluster-service

# Compile-time switch that replaces the authorization client (and the other service clients) with
# permissive mocks. It is baked into the binary with -ldflags, so it cannot be changed at runtime.
# Never set it for a release build; only the integration-tests binary is built with it (see below).
USE_MOCKS?=false
GO_LDFLAGS='-X ${PACKAGE}/internal/buildflags.useMocks=${USE_MOCKS}'

# The integration-tests binary is built into its own directory so the mock build can never end up
# in bin/, which is what the release image is built from.
INTEG_BIN_DIR=bin/integration

##@ Basic Commands

test: build test-ginkgo integration-tests ## Run unit tests + integration tests.
.PHONY: test

# Builds the mock-enabled service binaries (USE_MOCKS=true) into ${INTEG_BIN_DIR}.
build-go-integration:
	@ mkdir -p ${INTEG_BIN_DIR}
	$(MAKE) build-go BUILD_DIR=${INTEG_BIN_DIR} USE_MOCKS=true
.PHONY: build-go-integration

build-integration-tests: openapi-build build-go-integration build-integration-tests-generic
	docker compose --profile tests -f ./integration-tests/docker-compose.yaml build

integration-tests: build-integration-tests ## Build and run the docker-compose environment and the integration tests.
	docker compose --profile tests -f ./integration-tests/docker-compose.yaml up -V --remove-orphans --force-recreate --abort-on-container-exit || ${FAILURE_MESSAGE_HANDLER}
.PHONY: integration-tests

# Starts the environment without the tests container, so the tests can be run from an IDE.
integration-tests-debug: build-integration-tests ## Build and run the docker-compose environment only.
	docker compose -f ./integration-tests/docker-compose.yaml up -V --remove-orphans --force-recreate --abort-on-container-exit
.PHONY: integration-tests-debug

lint: lint-go ## Run linter.
.PHONY: lint

validate: openapi-validate validate-mockery ## Run validate.
.PHONY: validate

purify: purify-go ## Purify the code.
.PHONY: purify

build: openapi-build build-go ## Build the service.
.PHONY: build

##@ OpenAPI

openapi-lint: openapi-lint-generic ## Lint the swagger bundle.
.PHONY: openapi-lint

local-deploy: export OS=linux
local-deploy: export ARCH=amd64
local-deploy: openapi-generate-code build-go docker-build-generic docker-push-generic
    ## Build and push the docker image.
.PHONY: local-deploy
