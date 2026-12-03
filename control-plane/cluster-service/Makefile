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

INTEG_BIN_DIR=bin/integration

# Plain assignment, not ?=: a USE_MOCKS exported in the environment (other services
# still read it at runtime) must not reach a release build. Only the command-line
# value passed by build-go-integration overrides it.
USE_MOCKS=false
BUILDFLAGS_PACKAGE=github.com/dsx-ai-factory/run-ai/runai-common-packages/config/buildflags
GO_LDFLAGS='-X ${BUILDFLAGS_PACKAGE}.useMocks=${USE_MOCKS}'

# A mock binary may only be written to ${INTEG_BIN_DIR}, which the release image never copies.
ifneq (${USE_MOCKS},false)
ifneq (${BUILD_DIR},${INTEG_BIN_DIR})
$(error USE_MOCKS=${USE_MOCKS} is only allowed with BUILD_DIR=${INTEG_BIN_DIR}; use 'make build-go-integration')
endif
endif

##@ Basic Commands

test: build test-ginkgo integration-tests ## Run unit tests + integration tests.
.PHONY: test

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
