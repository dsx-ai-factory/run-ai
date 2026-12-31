# SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
# SPDX-License-Identifier: Apache-2.0

include ../../build/makefile/control-plane.mk
include ../../build/makefile/index.mk

# Change for every new service
SERVICE_NAME=identity-manager

# Build/run the whole cmd package (not just cmd/main.go) so all files in
# package main are compiled together.
BUILD_IN_PATH=./cmd
RUN_CMD=go run ./cmd

# Customize code generation properties for this specific service
OPENAPI_GENERATOR_ADDITIONAL_PROPERTY_ADD_RESPONSE_HEADERS=true

OPENAPI_GENERATOR_VERSION_SERVER=v7.12.0
OPENAPI_GENERATOR_VERSION_CLIENT_GO=v7.12.0

VERSIONED_CLIENT=true

GITHUB_REPO_NAME=run-ai
SHARED_PACKAGES_PATH=pkg
OPENAPI_CLIENT_NAME_GO=client
SHARED_PACKAGES_PATH_ABS=control-plane/identity-manager/pkg

##@ Basic Commands

test: build-go test-go ## Run unit-tests + integration tests
	$(MAKE) docker-compose-integration-tests-up; \
	STATUS=$$?; \
	docker compose --profile "*" -f ./integration-tests/docker-compose.yaml down -v --remove-orphans; \
	exit $$STATUS
.PHONY: test

unit-test: build  test-go ## Run unit-tests.
.PHONY: unit-test

# Run integration tests locally with the localdebug profile
run-local: build-go-integration
	cd integration-tests && docker-compose --profile localdebug up --build -V --remove-orphans --force-recreate --abort-on-container-exit
.PHONY: run-local

build-keycloak:
	cd ../keycloak-extensions && make build
.PHONY: build-keycloak


build-go-integration:
	${MAKE} build-go BUILD_FLAGS=use_mocks:true BUILD_DIR=bin/integration
.PHONY: build-go-integration

build-integration-tests: build-keycloak build-go-integration build-integration-tests-generic
	# build dockers
	docker compose -f ./integration-tests/docker-compose.yaml build

# --no-attach keycloak-extensions: it's a run-to-completion init job (exits 0
# once it's staged the Keycloak payload), not a long-lived service. Without
# this, `up`'s default "abort the stack when any attached container exits"
# behavior tears everything down the moment it finishes.
docker-compose-integration-tests-up: build-integration-tests
	docker compose --profile "*" -f ./integration-tests/docker-compose.yaml up -V --remove-orphans --force-recreate --no-attach keycloak-extensions --exit-code-from identity-manager-tests || ${FAILURE_MESSAGE_HANDLER}
.PHONY: docker-compose-integration-tests-up

docker-compose-integration-tests-debug: build-integration-tests
	docker compose --profile "*" -f ./integration-tests/docker-compose.yaml up -V --remove-orphans --force-recreate --no-attach keycloak-extensions --abort-on-container-failure
.PHONY: docker-compose-integration-tests-debug

coverage:
	go tool cover -html=c.out
.PHONY: coverage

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
