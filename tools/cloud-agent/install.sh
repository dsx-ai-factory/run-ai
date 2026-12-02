#!/usr/bin/env bash
# SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
# SPDX-License-Identifier: Apache-2.0
set -euo pipefail

[ ! -d '/agent/repos/run-ai' ] || cd '/agent/repos/run-ai' || exit $?

GO_VERSION=1.27.4
export DEBIAN_FRONTEND=noninteractive

if command -v sudo >/dev/null 2>&1; then
  SUDO=sudo
else
  SUDO=
fi

$SUDO apt-get update -qq
$SUDO apt-get install -y -qq \
  docker.io \
  fuse3 \
  fuse-overlayfs \
  make \
  git \
  curl \
  python3 \
  openssl \
  ca-certificates \
  build-essential \
  >/dev/null || true

$SUDO DEBIAN_FRONTEND=noninteractive apt-get install -y \
  -o Dpkg::Options::="--force-confdef" \
  -o Dpkg::Options::="--force-confold" \
  fuse3 fuse-overlayfs docker.io 2>/dev/null || true

if [ ! -x /usr/local/go/bin/go ] || ! /usr/local/go/bin/go version 2>/dev/null | grep -q "go${GO_VERSION} "; then
  tmpgo="$(mktemp)"
  curl -fsSL "https://go.dev/dl/go${GO_VERSION}.linux-amd64.tar.gz" -o "${tmpgo}"
  $SUDO rm -rf /usr/local/go
  $SUDO tar -C /usr/local -xzf "${tmpgo}"
  rm -f "${tmpgo}"
fi
$SUDO ln -sf /usr/local/go/bin/go /usr/local/bin/go

install_kind() {
  local kind_version="v0.33.0"
  if command -v kind >/dev/null && kind --version 2>/dev/null | grep -q "${kind_version#v}"; then
    return 0
  fi
  local tmpkind
  tmpkind="$(mktemp)"
  curl -fsSL "https://github.com/kubernetes-sigs/kind/releases/download/${kind_version}/kind-linux-amd64" -o "${tmpkind}"
  chmod +x "${tmpkind}"
  $SUDO install -m 0755 "${tmpkind}" /usr/local/bin/kind
}

install_kubectl() {
  if command -v kubectl >/dev/null; then
    return 0
  fi
  local version
  version="$(curl -fsSL https://dl.k8s.io/release/stable.txt)"
  local tmpkube
  tmpkube="$(mktemp)"
  curl -fsSL "https://dl.k8s.io/release/${version}/bin/linux/amd64/kubectl" -o "${tmpkube}"
  chmod +x "${tmpkube}"
  $SUDO install -m 0755 "${tmpkube}" /usr/local/bin/kubectl
}

install_helm() {
  if command -v helm >/dev/null; then
    return 0
  fi
  curl -fsSL https://raw.githubusercontent.com/helm/helm/main/scripts/get-helm-3 | bash
}

install_kind
install_kubectl
install_helm

$SUDO usermod -aG docker "${USER:-ubuntu}" 2>/dev/null || true
$SUDO update-alternatives --set iptables /usr/sbin/iptables-legacy 2>/dev/null || true
$SUDO update-alternatives --set ip6tables /usr/sbin/ip6tables-legacy 2>/dev/null || true
$SUDO mkdir -p /etc/docker
echo '{"storage-driver": "fuse-overlayfs"}' | $SUDO tee /etc/docker/daemon.json >/dev/null

$SUDO tee /etc/profile.d/runai-cloud-proxy.sh >/dev/null <<'EOF'
# Prefer GCR mirror for Docker Hub pulls when direct Hub layer CDN is blocked.
export DOCKERHUB_PROXY="${DOCKERHUB_PROXY:-mirror.gcr.io/}"
EOF

mkdir -p "${HOME}/.cache/go-build-docker-gocache" "${HOME}/.cache/go-build-docker-gopath"
touch "${HOME}/.gitconfig"

docker_group_cmd() {
  if groups | grep -q '\bdocker\b'; then
    "$@"
  elif command -v sg >/dev/null 2>&1; then
    sg docker -c "$*"
  else
    $SUDO "$@"
  fi
}

ensure_dockerd() {
  if docker info >/dev/null 2>&1; then
    return 0
  fi
  if $SUDO docker info >/dev/null 2>&1; then
    return 0
  fi
  if ! pgrep -x dockerd >/dev/null; then
    : > /tmp/runai-dockerd.log
    $SUDO dockerd >>/tmp/runai-dockerd.log 2>&1 &
    for _ in $(seq 1 30); do
      sleep 1
      docker_group_cmd docker info >/dev/null 2>&1 && return 0
    done
    return 1
  fi
}

ensure_dockerd
docker_group_cmd docker pull mirror.gcr.io/library/golang:"${GO_VERSION}" >/dev/null

export DOCKERHUB_PROXY="${DOCKERHUB_PROXY:-mirror.gcr.io/}"
cd runai-application-packages/validation
docker_group_cmd env DOCKERHUB_PROXY="${DOCKERHUB_PROXY}" make test