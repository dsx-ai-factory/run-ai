#!/usr/bin/env bash
set -euo pipefail

# SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
# SPDX-License-Identifier: Apache-2.0

# Install ingress using images built locally (see cloud-agent-prefetch-ingress.sh).
# Strips digest pins so Kind can use images loaded via `kind load docker-image`.

DEPLOY_URL="https://raw.githubusercontent.com/kubernetes/ingress-nginx/controller-v1.12.3/deploy/static/provider/kind/deploy.yaml"
MANIFEST="$(mktemp)"

curl -fsSL "${DEPLOY_URL}" -o "${MANIFEST}"
sed -E 's/@sha256:[a-f0-9]+//g' "${MANIFEST}" > "${MANIFEST}.nopin"
kubectl apply -f "${MANIFEST}.nopin"

for img in \
  "registry.k8s.io/ingress-nginx/kube-webhook-certgen:v1.5.4" \
  "registry.k8s.io/ingress-nginx/controller:v1.12.3"; do
  if docker image inspect "${img}" >/dev/null 2>&1; then
    kind load docker-image "${img}" --name "${KIND_CLUSTER:-runai-local}" || true
  fi
done

kubectl wait --namespace ingress-nginx \
  --for=condition=ready pod \
  --selector=app.kubernetes.io/component=controller \
  --timeout=300s