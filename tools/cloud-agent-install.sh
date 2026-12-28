#!/usr/bin/env bash
# SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
# SPDX-License-Identifier: Apache-2.0
set -euo pipefail

export DEBIAN_FRONTEND=noninteractive

apt_packages() {
  sudo apt-get -o Acquire::http::Timeout=120 -o Acquire::https::Timeout=120 \
    update -qq
  sudo apt-get -o Acquire::http::Timeout=120 -o Acquire::https::Timeout=120 \
    install -y --no-install-recommends \
    docker.io containerd fuse3 fuse-overlayfs iptables curl ca-certificates \
    openssl make git python3
  sudo dpkg --force-confdef --force-confold --configure -a || true
}

docker_daemon_config() {
  sudo mkdir -p /etc/docker
  sudo tee /etc/docker/daemon.json >/dev/null <<'EOF'
{
  "storage-driver": "fuse-overlayfs",
  "registry-mirrors": ["https://mirror.gcr.io"]
}
EOF
  sudo update-alternatives --set iptables /usr/sbin/iptables-legacy 2>/dev/null || true
  sudo usermod -aG docker ubuntu 2>/dev/null || true
}

install_kind() {
  local kind_version="v0.33.0"
  if command -v kind >/dev/null && kind --version 2>/dev/null | grep -q "${kind_version#v}"; then
    return 0
  fi
  local tmp
  tmp="$(mktemp)"
  curl -fsSL \
    "https://github.com/kubernetes-sigs/kind/releases/download/${kind_version}/kind-linux-amd64" \
    -o "${tmp}"
  chmod +x "${tmp}"
  sudo install -m 0755 "${tmp}" /usr/local/bin/kind
  rm -f "${tmp}"
}

install_kubectl() {
  if command -v kubectl >/dev/null; then
    return 0
  fi
  local version tmp
  version="$(curl -fsSL https://dl.k8s.io/release/stable.txt)"
  tmp="$(mktemp)"
  curl -fsSL "https://dl.k8s.io/release/${version}/bin/linux/amd64/kubectl" -o "${tmp}"
  chmod +x "${tmp}"
  sudo install -m 0755 "${tmp}" /usr/local/bin/kubectl
  rm -f "${tmp}"
}

install_helm() {
  if command -v helm >/dev/null; then
    return 0
  fi
  curl -fsSL https://raw.githubusercontent.com/helm/helm/main/scripts/get-helm-3 | bash
}

warm_builder_images() {
  docker_cli() {
    if docker info >/dev/null 2>&1; then
      docker "$@"
    else
      sudo docker "$@"
    fi
  }
  if ! docker_cli info >/dev/null 2>&1; then
    sudo dockerd >/tmp/dockerd-install.log 2>&1 &
    for _ in $(seq 1 60); do
      docker_cli info >/dev/null 2>&1 && break
      sleep 1
    done
    sudo chmod 666 /var/run/docker.sock 2>/dev/null || true
  fi
  docker_cli pull mirror.gcr.io/library/golang:1.27.3 || true
  docker_cli pull mirror.gcr.io/library/golang:1.27.4 || true
}

git_config() {
  touch "${HOME}/.gitconfig"
  if [[ -n "${GITHUB_TOKEN:-}" ]]; then
    git config --file "${HOME}/.gitconfig" \
      url."https://${GITHUB_TOKEN}@github.com/".insteadOf https://github.com/
  fi
}

main() {
  apt_packages
  docker_daemon_config
  install_kind
  install_kubectl
  install_helm
  git_config
  warm_builder_images
}

main "$@"