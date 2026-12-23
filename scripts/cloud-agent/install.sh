#!/usr/bin/env bash
# SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
# SPDX-License-Identifier: Apache-2.0
set -euo pipefail

REPO_ROOT="$(cd "$(dirname "${BASH_SOURCE[0]}")/../.." && pwd)"
# shellcheck source=/dev/null
cd "${REPO_ROOT}"
OS="${OS:-linux}"
ARCH="${ARCH:-amd64}"

export DOCKERHUB_PROXY="${DOCKERHUB_PROXY:-mirror.gcr.io/}"

mkdir -p "${HOME}/.cache/go-build-docker-gocache" "${HOME}/.cache/go-build-docker-gopath"
touch "${HOME}/.gitconfig"

if [[ -n "${GITHUB_TOKEN:-}" ]]; then
  git config --file "${HOME}/.gitconfig" url."https://${GITHUB_TOKEN}@github.com/".insteadOf "https://github.com/"
  git config --global --add safe.directory "${REPO_ROOT}" 2>/dev/null || true
fi

install_bin() {
  local name="$1" url="$2"
  if command -v "${name}" >/dev/null 2>&1; then
    return 0
  fi
  local tmp
  tmp="$(mktemp)"
  curl -fsSL "${url}" -o "${tmp}"
  chmod +x "${tmp}"
  sudo mv "${tmp}" "/usr/local/bin/${name}"
}

# kind.sigs.k8s.io is not always reachable from restricted egress; GitHub release works.
if ! command -v kind >/dev/null 2>&1; then
  install_bin kind "https://github.com/kubernetes-sigs/kind/releases/download/v0.33.0/kind-${OS}-${ARCH}"
fi

if ! command -v kubectl >/dev/null 2>&1; then
  kver="$(curl -fsSL https://dl.k8s.io/release/stable.txt)"
  install_bin kubectl "https://dl.k8s.io/release/${kver}/bin/${OS}/${ARCH}/kubectl"
fi

if ! command -v helm >/dev/null 2>&1; then
  curl -fsSL https://raw.githubusercontent.com/helm/helm/main/scripts/get-helm-3 | bash
fi

# Warm images used by shared Makefiles and local-dev Kind (best-effort; mirror avoids Docker Hub EOFs).
KIND_NODE_DIGEST="sha256:a1ed56cfb0e7b93589bdf97c8cd566405a265939e3620fc4f5de89adff580ae5"
if command -v docker >/dev/null 2>&1; then
  docker_cmd() {
    if docker info >/dev/null 2>&1; then docker "$@"; else sg docker -c "docker $*"; fi
  }
  docker_cmd image inspect "${DOCKERHUB_PROXY}library/golang:1.27.3" >/dev/null 2>&1 \
    || docker_cmd pull "${DOCKERHUB_PROXY}library/golang:1.27.3" || true
  docker_cmd image inspect "kindest/node:v1.37.0@${KIND_NODE_DIGEST}" >/dev/null 2>&1 \
    || {
      docker_cmd pull "${DOCKERHUB_PROXY}kindest/node:v1.37.0" \
        && docker_cmd tag "${DOCKERHUB_PROXY}kindest/node:v1.37.0" "kindest/node:v1.37.0" \
        && docker_cmd tag "${DOCKERHUB_PROXY}kindest/node:v1.37.0" "kindest/node:v1.37.0"
    } || true
  docker_cmd image inspect registry:2 >/dev/null 2>&1 \
    || {
      docker_cmd pull "${DOCKERHUB_PROXY}library/registry:2" \
        && docker_cmd tag "${DOCKERHUB_PROXY}library/registry:2" registry:2
    } || true
fi

echo "Run.ai cloud-agent install complete."