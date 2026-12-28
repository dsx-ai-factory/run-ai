#!/usr/bin/env bash
# SPDX-FileCopyrightText: Copyright (c) 2025 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
# SPDX-License-Identifier: Apache-2.0
set -euo pipefail

log() { echo "[cloud-agent-start] $*"; }

# Cloud Agent VMs are not systemd-init; start dockerd directly when needed.

if command -v docker &>/dev/null; then
  if ! docker info &>/dev/null; then
    log "starting Docker"
    if ! pgrep -x dockerd &>/dev/null; then
      sudo nohup dockerd --host=unix:///var/run/docker.sock >>/tmp/dockerd.log 2>&1 &
    fi
    for _ in $(seq 1 30); do
      docker info &>/dev/null && break
      sleep 1
    done
  fi
  docker info &>/dev/null || { log "Docker failed to start" >&2; exit 1; }
  log "Docker is ready"
fi