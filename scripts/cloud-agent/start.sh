#!/usr/bin/env bash
# SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
# SPDX-License-Identifier: Apache-2.0
set -euo pipefail

export DOCKERHUB_PROXY="${DOCKERHUB_PROXY:-mirror.gcr.io/}"
export PATH="/usr/local/bin:${PATH}"

if command -v docker >/dev/null 2>&1 && docker info >/dev/null 2>&1; then
  exit 0
fi

if ! command -v dockerd >/dev/null 2>&1; then
  echo "dockerd not found; install Docker before starting agents." >&2
  exit 0
fi

sudo mkdir -p /etc/docker
if [[ ! -f /etc/docker/daemon.json ]]; then
  sudo tee /etc/docker/daemon.json >/dev/null <<'EOF'
{
  "storage-driver": "fuse-overlayfs",
  "registry-mirrors": ["https://mirror.gcr.io"]
}
EOF
fi

if command -v update-alternatives >/dev/null 2>&1; then
  sudo update-alternatives --set iptables /usr/sbin/iptables-legacy 2>/dev/null || true
  sudo update-alternatives --set ip6tables /usr/sbin/ip6tables-legacy 2>/dev/null || true
fi

if ! pgrep -x dockerd >/dev/null 2>&1; then
  sudo dockerd >>/tmp/dockerd.log 2>&1 &
  for _ in $(seq 1 30); do
    sudo docker info >/dev/null 2>&1 && break
    sleep 1
  done
fi

# Group membership from image build may not apply until re-login; widen socket for ubuntu agent user.
if [[ -S /var/run/docker.sock ]]; then
  sudo chmod 666 /var/run/docker.sock 2>/dev/null || true
fi