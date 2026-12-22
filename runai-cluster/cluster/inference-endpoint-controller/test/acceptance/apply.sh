#!/usr/bin/env bash
# SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
# SPDX-License-Identifier: Apache-2.0
# kubectl apply for the manifests that name the Gateway: 01, 02 and the InferenceEndpoint samples.
# The files are written for agentgateway; this swaps in the Gateway name and class of GATEWAY_IMPL.
#   ./apply.sh 01-namespace-gateway.yaml 02-sim-deployment.yaml
set -euo pipefail
source "$(dirname "$0")/gateway-impl.sh"

[ "$#" -gt 0 ] || { echo "usage: $0 <manifest>..." >&2; exit 1; }
for manifest in "$@"; do
  sed -e "s/inference-agw/${GW}/g" \
      -e "s/gatewayClassName: agentgateway/gatewayClassName: ${GATEWAY_CLASS}/" "$manifest" \
    | kubectl apply -f -
done
