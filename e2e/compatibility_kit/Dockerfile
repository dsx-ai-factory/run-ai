# syntax=docker/dockerfile:1.7
# SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
# SPDX-License-Identifier: Apache-2.0
#
# Every test this kit runs (--grep @k8s-flav-cert-kit-temp) is API-only: no
# `page` fixture, no chromium.launch(), no BrowserEngine. Playwright is used
# purely as a test runner, which needs no browser binaries — so this stays on a
# plain Node base instead of mcr.microsoft.com/playwright (~1.2GB of chromium
# that is never executed and carries most of that image's CVE findings).
#
# Build node-pty with the same Node binary and a glibc version compatible
# with the Ubuntu runtime. Only the production dependency tree, CLI binaries
# and report generator are copied from build stages.
#
# The suite comes from the build context. This file lives in the repository it
# packages, so the image carries the e2e/ tree of the checkout it is built
# from: the tests, compatibility_kit/start.sh and kit-common/ all come from one
# commit. The build context must be e2e/ (the directory that holds
# package.json), and e2e/.dockerignore is what keeps local leftovers --
# node_modules, reports, logs, env files, saved tokens, kit tarballs -- out of
# it. The .dockerignore next to this file is not read: Docker only takes the
# one at the context root. Build with `make build` from compatibility_kit/, or
# from e2e/ with:
#   docker buildx build -f compatibility_kit/Dockerfile .
# Untracked files that .dockerignore does not name are copied too, so build
# what you ship from a clean checkout of that commit.
#
# workloads_kit/Dockerfile is built the same way; keep the two in step.

# Use the same patched Go toolchain and network stack for both CLI tools.
ARG GO_VERSION=1.26.12
ARG X_TEXT_VERSION=0.44.0
ARG X_NET_VERSION=0.64.0

# ---------------------------------------------------------------------------
# Build native dependencies with the same Node binary as the runtime.
# ---------------------------------------------------------------------------
FROM node:24.24.0-bookworm AS node

# ---------------------------------------------------------------------------
# kubectl: built from source rather than copied from registry.k8s.io/kubectl.
# Throwaway stage -- only /out/kubectl is promoted.
# ---------------------------------------------------------------------------
# Build the upstream kubectl entry point against the matching Kubernetes
# modules, updating the network stack and OpenTelemetry trace together.
#
# Cross-compiled on the build platform (CGO off, like upstream), so an
# emulated arm64 build does not run the Go compiler under QEMU. Bump
# KUBECTL_VERSION and the x/ pins together; `go get` fails the build if a pin
# is lower than what the k8s modules require.
FROM --platform=$BUILDPLATFORM golang:${GO_VERSION} AS kubectl
ARG TARGETOS
ARG TARGETARCH
ARG X_TEXT_VERSION
ARG X_NET_VERSION
ARG OTEL_VERSION=1.47.0
ARG KUBECTL_VERSION=1.37.1
WORKDIR /src
COPY <<'EOF' main.go
/*
Copyright 2014 The Kubernetes Authors.

Licensed under the Apache License, Version 2.0 (the "License");
you may not use this file except in compliance with the License.
You may obtain a copy of the License at

    http://www.apache.org/licenses/LICENSE-2.0

Unless required by applicable law or agreed to in writing, software
distributed under the License is distributed on an "AS IS" BASIS,
WITHOUT WARRANTIES OR CONDITIONS OF ANY KIND, either express or implied.
See the License for the specific language governing permissions and
limitations under the License.
*/

package main

import (
	"os"

	"k8s.io/component-base/cli"
	"k8s.io/component-base/logs"
	"k8s.io/kubectl/pkg/cmd"
	"k8s.io/kubectl/pkg/cmd/util"

	// Import to initialize client auth plugins.
	_ "k8s.io/client-go/plugin/pkg/client/auth"
)

func main() {
	// We need to manually parse the arguments looking for verbosity flag and
	// set appropriate level here, because in the normal flow the flag parsing,
	// including the logging verbosity, happens inside cli.RunNoErrOutput.
	// Doing it here ensures we can continue using klog during kubectl command
	// construction, which includes handling plugins and parsing .kuberc file,
	// for example.
	logs.GlogSetter(cmd.GetLogVerbosity(os.Args)) // nolint:errcheck
	command := cmd.NewDefaultKubectlCommand()
	if err := cli.RunNoErrOutput(command); err != nil {
		// Pretty-print the error and exit with an error.
		util.CheckErr(err)
	}
}
EOF
RUN M="v0.${KUBECTL_VERSION#1.}" \
    && go mod init kubectl \
    && go get go.opentelemetry.io/otel/trace@v${OTEL_VERSION} k8s.io/kubectl@$M k8s.io/component-base@$M k8s.io/client-go@$M \
              golang.org/x/text@v${X_TEXT_VERSION} golang.org/x/net@v${X_NET_VERSION} \
    && go mod tidy
# Version strings as the upstream release build stamps them, so
# `kubectl version --client` still reports v1.37.1.
RUN V="v${KUBECTL_VERSION}" && MINOR="$(echo "$KUBECTL_VERSION" | cut -d. -f2)" && \
    LD="-s -w" && \
    for p in k8s.io/component-base/version k8s.io/client-go/pkg/version; do \
      LD="$LD -X $p.gitVersion=$V -X $p.gitMajor=1 -X $p.gitMinor=$MINOR -X $p.gitTreeState=clean"; \
    done && \
    CGO_ENABLED=0 GOOS=$TARGETOS GOARCH=$TARGETARCH \
      go build -trimpath -ldflags "$LD" -o /out/kubectl . \
    && go version -m /out/kubectl > /tmp/buildinfo \
    && grep -E "go.opentelemetry.io/otel/trace[[:space:]]+v${OTEL_VERSION}[[:space:]]" /tmp/buildinfo \
    && grep -E "golang.org/x/text[[:space:]]+v${X_TEXT_VERSION}([[:space:]]|$)" /tmp/buildinfo \
    && grep -E "golang.org/x/net[[:space:]]+v${X_NET_VERSION}([[:space:]]|$)" /tmp/buildinfo

# ---------------------------------------------------------------------------
# Self-hosted credential discovery needs the values of an existing release.
# Link Helm's GetValues action without shipping install or dry-run commands.
# ---------------------------------------------------------------------------
FROM --platform=$BUILDPLATFORM golang:${GO_VERSION} AS helm-values
ARG TARGETOS
ARG TARGETARCH
ARG X_TEXT_VERSION
ARG X_NET_VERSION
ARG HELM_VERSION=4.3.3
ARG OTEL_VERSION=1.47.0
WORKDIR /src
COPY kit-common/helm-values.go kit-common/helm-values_test.go ./
RUN go mod init kit-helm-values \
    && go get helm.sh/helm/v4@v${HELM_VERSION} go.opentelemetry.io/otel/trace@v${OTEL_VERSION} \
        golang.org/x/text@v${X_TEXT_VERSION} golang.org/x/net@v${X_NET_VERSION} \
    && go mod tidy
RUN CGO_ENABLED=0 go test -trimpath .
RUN CGO_ENABLED=0 GOOS=$TARGETOS GOARCH=$TARGETARCH \
      go build -trimpath -ldflags="-s -w" -o /out/kit-helm-values . \
    && go version -m /out/kit-helm-values > /tmp/buildinfo \
    && grep -F "helm.sh/helm/v4" /tmp/buildinfo | grep -F "v${HELM_VERSION}" \
    && grep -E "golang.org/x/net[[:space:]]+v${X_NET_VERSION}[[:space:]]" /tmp/buildinfo

# ---------------------------------------------------------------------------
# deps-js: install the suite's node_modules on the build platform. Throwaway
# stage -- /app/e2e is promoted into deps below.
# ---------------------------------------------------------------------------
# npm is JavaScript running JavaScript: under QEMU, as when an arm64 image is
# built on an amd64 host, `npm ci` takes several times as long as it does
# natively and comes to dominate the build.
# Everything npm installs is platform-independent files except two things:
# native addons compiled by node-gyp, and optional dependencies with os/cpu
# fields, which npm selects for the target with --os and --cpu. So, like the
# kubectl stage, this runs on $BUILDPLATFORM with install scripts off, and the
# suite's one native addon (node-pty, see deps) is rebuilt for the target below.
#
# The lockfile's only os/cpu-gated package is fsevents (darwin, optional), so
# --cpu changes nothing today; it is here so a future optional dependency with
# per-arch binaries lands as the arm64 variant in the arm64 image. npm names
# architectures like process.arch (x64, arm64), TARGETARCH like Go (amd64).
#
# Keep this build-platform image in sync with the target Node stage.
FROM --platform=$BUILDPLATFORM node:24.24.0-bookworm AS deps-js
ARG TARGETARCH

# Keep browser binaries out of the image: this kit runs API-only tests, and
# chromium would bring most of a browser image's CVE findings with it.
# Redundant with --ignore-scripts, kept so the intent survives if that flag
# ever goes.
ENV PLAYWRIGHT_SKIP_BROWSER_DOWNLOAD=1

# The manifests go in first, so the install layer is rebuilt when the
# dependencies change rather than on every edit to a test.
WORKDIR /app/e2e
COPY package.json package-lock.json ./
RUN case "$TARGETARCH" in amd64) CPU=x64 ;; *) CPU="$TARGETARCH" ;; esac && \
    npm ci --omit=dev --ignore-scripts --os=linux --cpu="$CPU" --no-audit --no-fund

# The suite itself, from the build context (e2e/, filtered by
# e2e/.dockerignore). That file excludes node_modules, so this cannot
# overwrite the install above with a host's copy.
COPY . .

# ---------------------------------------------------------------------------
# deps: compile node-pty for the target platform. Throwaway stage -- only
# /app/e2e is promoted into the final image.
# ---------------------------------------------------------------------------
# The CLI module imports the native addon even during test discovery.
FROM node AS deps

COPY --from=deps-js /app/e2e /app/e2e
WORKDIR /app/e2e
RUN npm rebuild node-pty && \
    node -e "require('node-pty')"

# ---------------------------------------------------------------------------
# Allure is platform independent. Install the CLI once on the build
# platform and use the target's headless JRE to render reports.
# ---------------------------------------------------------------------------
FROM --platform=$BUILDPLATFORM node:24.24.0-bookworm AS tools
RUN npm install -g allure-commandline@2.46.2

# allure-commandline (2.46.1 and earlier) bundles jackson-databind and
# jackson-core 2.22.2 in dist/lib and in the jira/xray plugins' lib dirs, which
# carry HIGH advisories (databind: GHSA-cxp5-3px4-pw24, GHSA-wv8q-qhhj-9h54; core:
# GHSA-p6pp-m3f8-5c89, GHSA-7hhh-6rmp-j9qf; all fixed in 2.22.3). Swap every
# copy for 2.22.3 from Maven Central, pinned by SHA-256. It is a patch release
# on the same 2.22 line as the bundled jackson-annotations. The launcher lists
# the jars by name in its CLASSPATH, so rename them there too; the plugins load
# whatever is in their lib/ dir.
ARG JACKSON_VERSION=2.22.3
RUN set -eu; \
    ALLURE_DIST=/usr/local/lib/node_modules/allure-commandline/dist; \
    for spec in \
      jackson-databind:556db5439e206114346043f68d200497dc96a0bca62a360a81784092ebd0e0a9 \
      jackson-core:8a501126a385b25841915d839508f8a66e2a0dbc8a6709d055ef3b3e852b094c; do \
      artifact="${spec%%:*}"; sha256="${spec#*:}"; \
      jar="com/fasterxml/jackson/core/${artifact}/${JACKSON_VERSION}/${artifact}-${JACKSON_VERSION}.jar"; \
      curl -fsSLo "/tmp/${artifact}.jar" "https://repo1.maven.org/maven2/$jar" || \
        curl -fsSLo "/tmp/${artifact}.jar" "https://maven-central.storage-download.googleapis.com/maven2/$jar"; \
      printf '%s  %s\n' "$sha256" "/tmp/${artifact}.jar" | sha256sum --check -; \
      for old in $(find "$ALLURE_DIST" -name "${artifact}-*.jar"); do \
        rm -f "$old"; \
        cp "/tmp/${artifact}.jar" "$(dirname "$old")/${artifact}-${JACKSON_VERSION}.jar"; \
      done; \
      sed -i -E "s#${artifact}-[0-9.]+\.jar#${artifact}-${JACKSON_VERSION}.jar#g" \
        "$ALLURE_DIST/bin/allure"; \
      rm -f "/tmp/${artifact}.jar"; \
      test "$(find "$ALLURE_DIST" -name "${artifact}-*.jar" | wc -l)" -eq 3; \
      ! find "$ALLURE_DIST" -name "${artifact}-*.jar" ! -name "${artifact}-${JACKSON_VERSION}.jar" | grep -q .; \
      grep -q "${artifact}-${JACKSON_VERSION}.jar" "$ALLURE_DIST/bin/allure"; \
    done

# ---------------------------------------------------------------------------
# Pin each platform manifest because the Ubuntu tag can be republished.
# Use the JRE selected by the target architecture for Allure.
# ---------------------------------------------------------------------------
FROM nvcr.io/nvidia/base/ubuntu@sha256:fdfe3e69644d4c52ccdf2195413d1037e17b0b2bc8ff000806c548cafdc686b6 AS ubuntu-amd64
FROM nvcr.io/nvidia/base/ubuntu@sha256:f659db60ee772d4187d336881b4e59518eaaa53dda42908809580be1e4022706 AS ubuntu-arm64
FROM ubuntu-${TARGETARCH}
ARG TARGETARCH
RUN --mount=type=cache,id=kit-apt-${TARGETARCH},target=/var/lib/apt/lists,sharing=locked \
    export DEBIAN_FRONTEND=noninteractive \
    && apt-get update \
    && apt-get upgrade -y --no-install-recommends \
    && apt-get install -y --no-install-recommends \
        ca-certificates curl findutils gawk libstdc++6 openjdk-17-jre-headless unzip zip \
    && test -s /etc/ssl/certs/ca-certificates.crt \
    && test "$(printf ok | base64 -w 0)" = b2s=
SHELL ["/bin/bash", "-c"]

# Set working directory
WORKDIR /app

# node only -- npm and npx stay behind in the Node build stage.
COPY --from=node /usr/local/bin/node /usr/local/bin/node
COPY --from=kubectl /out/kubectl /usr/local/bin/kubectl
COPY --from=helm-values /out/kit-helm-values /usr/local/bin/kit-helm-values
ENV RUNAI_KIT_HELM_VALUES=true
COPY --from=tools /usr/local/lib/node_modules/allure-commandline /usr/local/lib/node_modules/allure-commandline
RUN ln -s ../lib/node_modules/allure-commandline/bin/allure /usr/local/bin/allure

# Set environment variables
ENV HOME=/home/runai
ENV KUBECONFIG=/home/runai/.kube/config
# Allow legacy OpenSSL algorithms if needed (for Node.js 18+)
ENV NODE_OPTIONS="--openssl-legacy-provider"
# Keep browser binaries out of the image (see the deps stage).
ENV PLAYWRIGHT_SKIP_BROWSER_DOWNLOAD=1

# e2e/NOTICE inventories the suite's third-party dependencies; regenerate it
# with build/scripts/generate-notice.py when package-lock.json changes.
COPY NOTICE NOTICE

# start.sh hardcodes /app/e2e. The suite arrives with node_modules already
# installed (and node-pty already compiled) by the deps stage.
COPY --from=deps /app/e2e /app/e2e
WORKDIR /app/e2e

# No `npx playwright install` — see the PLAYWRIGHT_SKIP_BROWSER_DOWNLOAD note above.

# Fail the build if any runtime tool cannot start on this rootfs, and if npm
# or npx made it into the image. curl is the runai CLI installer's hard
# dependency.
RUN curl --version && \
    node --version && \
    node -e "require('node-pty')" && \
    java -version && \
    kubectl version --client && \
    test -x /usr/local/bin/kit-helm-values && \
    allure --version && \
    ./node_modules/.bin/playwright --version && \
    ! command -v npm && ! command -v npx

# Build guard: fail the build if any glob copy in the image --
# globally installed or from the suite's node_modules -- falls inside
# CVE-2025-64756's vulnerable ranges [10.2.0, 10.5.0) or [11.0.0, 11.1.0).
RUN status=0 && \
    for p in $(find /usr/local/lib/node_modules /app/e2e/node_modules \
                 -path '*/node_modules/glob/package.json' 2>/dev/null); do \
      v="$(node -p "require('${p}').version")" && \
      case "$v" in \
        10.2.*|10.3.*|10.4.*|11.0.*) echo "vulnerable glob ${v} at ${p}" >&2; status=1 ;; \
      esac; \
    done && \
    exit "$status"

# Promote the kit entry point. start.sh validates its inputs and writes the
# kubeconfig itself, to ${KUBECONFIG:-$HOME/.kube/config}, which is writable
# by uid 65532. It sources kit-common/kit-utils.sh, relative to /app/e2e, for
# the credential mask and the report counters; both ship from this checkout,
# so neither can fall behind the other. start.sh has no `set -e`, so a helper
# that is missing would just be "command not found". Fail the build if
# kit-utils.sh does not define the helpers start.sh uses, or if the mask does
# not work with this image's sed.
RUN cp /app/e2e/compatibility_kit/start.sh /app/e2e/start.sh && \
    chmod +x /app/e2e/start.sh && \
    bash -c 'source /app/e2e/kit-common/kit-utils.sh && \
      for fn in redact_secrets redact_secrets_in_dir allure_stat; do \
        type -t "$fn" >/dev/null || { echo "start.sh uses ${fn}, which kit-utils.sh does not define" >&2; exit 1; }; \
      done && \
      redact_self_test || { echo "the credential mask in kit-utils.sh is not working" >&2; exit 1; }'

# Create a non-root runtime user and writable output/configuration directories.
# Runs last so the chown covers the suite and the promoted entry point.
# start.sh bootstraps from /kubeconfig/config before using $KUBECONFIG. Point
# that legacy input at the non-root path so the Makefile can mount a
# UID-65532-owned volume at $HOME/.kube.
RUN mkdir -p \
        /app/allure-results \
        /app/allure-report \
        /app/test-results \
        /app/e2e/results \
        /home/runai/.kube \
        /kubeconfig \
    && ln -s /home/runai/.kube/config /kubeconfig/config \
    && printf 'runai:x:65532:\n' >> /etc/group \
    && printf 'runai:x:65532:65532:RunAI compatibility kit:/home/runai:/usr/sbin/nologin\n' >> /etc/passwd \
    && chown -R 65532:65532 /app /home/runai

# Expose port for Allure report serving (optional)
EXPOSE 8080

USER 65532:65532

ENTRYPOINT ["/app/e2e/start.sh"]
