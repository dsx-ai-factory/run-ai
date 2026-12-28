#!/usr/bin/env bash
set -euo pipefail

# SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
# SPDX-License-Identifier: Apache-2.0

DOCKER_SOCK=/var/run/docker.sock

docker_ready() {
  [[ -S "${DOCKER_SOCK}" ]] && docker info >/dev/null 2>&1
}

start_dockerd() {
  if docker_ready; then
    return 0
  fi
  if pgrep -x dockerd >/dev/null; then
    for _ in $(seq 1 45); do
      docker_ready && return 0
      sleep 1
    done
  fi
  sudo nohup dockerd >>/tmp/dockerd.log 2>&1 &
  disown -a 2>/dev/null || true
  for _ in $(seq 1 90); do
    docker_ready && return 0
    sleep 1
  done
  echo "cloud-agent-start: dockerd failed to become ready" >&2
  tail -30 /tmp/dockerd.log >&2 || true
  return 1
}

start_dockerd
_runai_user="${USER:-ubuntu}"
if [[ -S /var/run/docker.sock ]]; then
  sudo setfacl -m "u:${_runai_user}:rw" /var/run/docker.sock 2>/dev/null || true
fi
docker info >/dev/null