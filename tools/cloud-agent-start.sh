#!/usr/bin/env bash
# SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
# SPDX-License-Identifier: Apache-2.0
set -euo pipefail

export DOCKERHUB_PROXY="${DOCKERHUB_PROXY:-mirror.gcr.io/}"

sudo update-alternatives --set iptables /usr/sbin/iptables-legacy 2>/dev/null || true

docker_ready() {
  docker info >/dev/null 2>&1
}

ensure_socket_access() {
  if [[ -S /var/run/docker.sock ]]; then
    sudo chmod 666 /var/run/docker.sock 2>/dev/null || true
  fi
}

if ! docker_ready; then
  ensure_socket_access
fi

if ! docker_ready; then
  if ! pgrep -x dockerd >/dev/null; then
    sudo mkdir -p /var/run
    rm -f /var/run/docker.pid 2>/dev/null || true
    sudo dockerd >>/tmp/dockerd.log 2>&1 &
  fi
  for _ in $(seq 1 90); do
    ensure_socket_access
    docker_ready && break
    sleep 1
  done
fi

if ! docker_ready; then
  echo "Docker daemon not reachable; see /tmp/dockerd.log" >&2
  tail -20 /tmp/dockerd.log >&2 || true
  exit 1
fi

exit 0