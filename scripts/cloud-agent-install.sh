#!/usr/bin/env bash
set -euo pipefail

# SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
# SPDX-License-Identifier: Apache-2.0

# Idempotent Cloud Agent bootstrap for local-dev.sh workflows (Docker + Kind toolchain).

export DEBIAN_FRONTEND=noninteractive

if ! command -v docker >/dev/null; then
  sudo apt-get update -qq
  sudo apt-get install -y -qq docker.io fuse-overlayfs iptables ca-certificates curl
  sudo DEBIAN_FRONTEND=noninteractive apt-get install -y -o Dpkg::Options::="--force-confdef" -o Dpkg::Options::="--force-confold" fuse3 fuse-overlayfs || true
fi

sudo mkdir -p /etc/docker
if [[ ! -f /etc/docker/daemon.json ]] || ! sudo grep -q mirror.gcr.io /etc/docker/daemon.json 2>/dev/null; then
  sudo tee /etc/docker/daemon.json >/dev/null <<'EOF'
{
  "storage-driver": "fuse-overlayfs",
  "registry-mirrors": ["https://mirror.gcr.io"]
}
EOF
fi

sudo update-alternatives --set iptables /usr/sbin/iptables-legacy 2>/dev/null || true
sudo update-alternatives --set ip6tables /usr/sbin/ip6tables-legacy 2>/dev/null || true
sudo usermod -aG docker "${USER:-ubuntu}" 2>/dev/null || true

if [[ -f /proc/sys/kernel/keys/maxkeys ]]; then
  cur_maxkeys=$(cat /proc/sys/kernel/keys/maxkeys)
  if [[ "${cur_maxkeys}" -lt 800 ]]; then
    sudo sysctl -w kernel.keys.maxkeys=800 kernel.keys.maxbytes=200000 >/dev/null 2>&1 || true
  fi
fi

_inotify_need_instances=8192
_inotify_need_watches=524288
_cur_inst=$(cat /proc/sys/fs/inotify/max_user_instances 2>/dev/null || echo "")
_cur_watch=$(cat /proc/sys/fs/inotify/max_user_watches 2>/dev/null || echo "")
_inotify_args=""
[[ -n "${_cur_inst}" && ${_cur_inst} -lt ${_inotify_need_instances} ]] && \
  _inotify_args+=" fs.inotify.max_user_instances=${_inotify_need_instances}"
[[ -n "${_cur_watch}" && ${_cur_watch} -lt ${_inotify_need_watches} ]] && \
  _inotify_args+=" fs.inotify.max_user_watches=${_inotify_need_watches}"
if [[ -n "${_inotify_args}" ]]; then
  sudo sysctl -w ${_inotify_args} >/dev/null 2>&1 || true
fi

# Pin kind/kubectl/helm versions used by local-dev.sh so agents do not depend on first-run download time.
KIND_VERSION="v0.33.0"
OS=linux
ARCH=$(uname -m)
case "${ARCH}" in
  x86_64) ARCH=amd64 ;;
  aarch64) ARCH=arm64 ;;
esac

if ! command -v kind >/dev/null; then
  tmp=$(mktemp)
  curl -fsSL "https://github.com/kubernetes-sigs/kind/releases/download/${KIND_VERSION}/kind-${OS}-${ARCH}" -o "${tmp}"
  chmod +x "${tmp}"
  sudo mv "${tmp}" /usr/local/bin/kind
fi

if ! command -v kubectl >/dev/null; then
  version=$(curl -fsSL https://dl.k8s.io/release/stable.txt)
  tmp=$(mktemp)
  curl -fsSL "https://dl.k8s.io/release/${version}/bin/${OS}/${ARCH}/kubectl" -o "${tmp}"
  chmod +x "${tmp}"
  sudo mv "${tmp}" /usr/local/bin/kubectl
fi

if ! command -v helm >/dev/null; then
  curl -fsSL https://raw.githubusercontent.com/helm/helm/main/scripts/get-helm-3 | bash
fi

command -v make >/dev/null || sudo apt-get install -y -qq make
command -v go >/dev/null || sudo apt-get install -y -qq golang-go

if ! sg docker -c "docker buildx version" >/dev/null 2>&1; then
  buildx_ver="v0.30.1"
  arch="$(uname -m)"
  case "${arch}" in
    x86_64) arch=amd64 ;;
    aarch64) arch=arm64 ;;
  esac
  mkdir -p "${HOME}/.docker/cli-plugins"
  curl -fsSL "https://github.com/docker/buildx/releases/download/${buildx_ver}/buildx-${buildx_ver}.linux-${arch}" \
    -o "${HOME}/.docker/cli-plugins/docker-buildx"
  chmod +x "${HOME}/.docker/cli-plugins/docker-buildx"
  sudo mkdir -p /usr/local/lib/docker/cli-plugins
  sudo cp "${HOME}/.docker/cli-plugins/docker-buildx" /usr/local/lib/docker/cli-plugins/docker-buildx
fi

# QEMU binfmt for linux/amd64 image builds on arm64 hosts.
if command -v docker >/dev/null; then
  sg docker -c "docker info >/dev/null 2>&1 || true" 2>/dev/null || true
  if sg docker -c "docker run --rm --platform linux/amd64 busybox true" 2>/dev/null; then
    :
  elif sg docker -c "docker run --privileged --rm tonistiigi/binfmt --install amd64" 2>/dev/null; then
    sg docker -c "docker run --rm --platform linux/amd64 busybox true"
  fi
fi

if [[ -n "${GITHUB_TOKEN:-}" ]]; then
  export GOPRIVATE="${GOPRIVATE:-github.com/run-ai/*}"
  git config --global url."https://${GITHUB_TOKEN}@github.com/".insteadOf "https://github.com/" 2>/dev/null || true
fi

echo "cloud-agent-install: complete"