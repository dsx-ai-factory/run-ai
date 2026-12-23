#!/usr/bin/env bash
# SPDX-FileCopyrightText: Copyright (c) 2025 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
# SPDX-License-Identifier: Apache-2.0
set -euo pipefail

KIND_VERSION="v0.33.0"
NODE_VERSION="22.23.4"
ARCH="$(uname -m)"
case "${ARCH}" in
  x86_64) DL_ARCH="amd64" ;;
  aarch64) DL_ARCH="arm64" ;;
  *) echo "unsupported architecture: ${ARCH}" >&2; exit 1 ;;
esac

log() { echo "[cloud-agent-install] $*"; }

ensure_kind() {
  if command -v kind &>/dev/null; then
    local installed pinned="${KIND_VERSION#v}"
    installed="$(kind --version 2>/dev/null | awk '{print $3}')"
    if [[ -n "${installed}" ]] && [[ "$(printf '%s\n' "${installed}" "${pinned}" | sort -V | head -1)" == "${pinned}" ]]; then
      return 0
    fi
  fi
  log "installing kind ${KIND_VERSION}"
  local tmp
  tmp="$(mktemp)"
  curl -fsSL "https://kind.sigs.k8s.io/dl/${KIND_VERSION}/kind-linux-${DL_ARCH}" -o "${tmp}"
  chmod +x "${tmp}"
  sudo mv "${tmp}" /usr/local/bin/kind
}

ensure_kubectl() {
  command -v kubectl &>/dev/null && return 0
  log "installing kubectl"
  local version tmp
  version="$(curl -fsSL https://dl.k8s.io/release/stable.txt)"
  tmp="$(mktemp)"
  curl -fsSL "https://dl.k8s.io/release/${version}/bin/linux/${DL_ARCH}/kubectl" -o "${tmp}"
  chmod +x "${tmp}"
  sudo mv "${tmp}" /usr/local/bin/kubectl
}

ensure_helm() {
  command -v helm &>/dev/null && return 0
  log "installing helm"
  curl -fsSL https://raw.githubusercontent.com/helm/helm/main/scripts/get-helm-3 | bash
}

ensure_node() {
  command -v node &>/dev/null && return 0
  if [[ ! -d "${HOME}/.nvm" ]]; then
    curl -fsSL https://raw.githubusercontent.com/nvm-sh/nvm/v0.40.3/install.sh | bash
  fi
  # shellcheck disable=SC1091
  export NVM_DIR="${HOME}/.nvm"
  # shellcheck source=/dev/null
  . "${NVM_DIR}/nvm.sh"
  nvm install "${NODE_VERSION}"
  nvm alias default "${NODE_VERSION}"
  sudo ln -sf "${NVM_DIR}/versions/node/v${NODE_VERSION}/bin/node" /usr/local/bin/node
  sudo ln -sf "${NVM_DIR}/versions/node/v${NODE_VERSION}/bin/npm" /usr/local/bin/npm
  sudo ln -sf "${NVM_DIR}/versions/node/v${NODE_VERSION}/bin/npx" /usr/local/bin/npx
}

ensure_java() {
  command -v java &>/dev/null && return 0
  log "installing OpenJDK 21"
  sudo DEBIAN_FRONTEND=noninteractive apt-get update -qq
  sudo DEBIAN_FRONTEND=noninteractive apt-get install -y -qq openjdk-21-jdk-headless
}

install_e2e_package() {
  local dir="$1"
  [[ -d "${dir}" ]] || return 0
  [[ -f "${dir}/package.json" ]] || return 0
  log "npm ci in ${dir}"
  (
    cd "${dir}"
    if [[ -f package-lock.json ]]; then
      npm ci --no-audit --no-fund
    else
      npm install --no-audit --no-fund
    fi
    npx playwright install --with-deps chromium
  )
}

ensure_kind
ensure_kubectl
ensure_helm
ensure_node
ensure_java

install_e2e_package "/agent/repos/run-ai/e2e"
install_e2e_package "/agent/repos/runai-e2e-internal/e2e"

log "done"