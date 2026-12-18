#!/usr/bin/env bash
# SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
# SPDX-License-Identifier: Apache-2.0
set -euo pipefail

if command -v sudo >/dev/null 2>&1; then
  SUDO=sudo
else
  SUDO=
fi

# shellcheck source=/dev/null
[ -f /etc/profile.d/runai-cloud-proxy.sh ] && . /etc/profile.d/runai-cloud-proxy.sh

docker_group_cmd() {
  if groups | grep -q '\bdocker\b'; then
    "$@"
  elif command -v sg >/dev/null 2>&1; then
    sg docker -c "$*"
  else
    $SUDO "$@"
  fi
}

docker_ready() {
  docker_group_cmd docker info >/dev/null 2>&1 && return 0
  $SUDO docker info >/dev/null 2>&1
}

if [ -S /var/run/docker.sock ] && ! docker_ready; then
  $SUDO rm -f /var/run/docker.sock
fi

if ! docker_ready; then
  if ! pgrep -x dockerd >/dev/null; then
    $SUDO mkdir -p /etc/docker
    if [ ! -f /etc/docker/daemon.json ]; then
      echo '{"storage-driver": "fuse-overlayfs"}' | $SUDO tee /etc/docker/daemon.json >/dev/null
    fi
    : > /tmp/runai-dockerd.log
    $SUDO dockerd >>/tmp/runai-dockerd.log 2>&1 &
  fi
  for _ in $(seq 1 60); do
    sleep 1
    docker_ready && break
  done
fi

if ! docker_ready; then
  echo "Docker daemon did not become ready; see /tmp/runai-dockerd.log" >&2
  exit 1
fi

exec tail -F /tmp/runai-dockerd.log