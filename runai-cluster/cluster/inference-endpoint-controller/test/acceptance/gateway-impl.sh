# SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
# SPDX-License-Identifier: Apache-2.0
# Sourced by the acceptance scripts: the Gateway controller under test.
#   GATEWAY_IMPL=agentgateway   default
#   GATEWAY_IMPL=kgateway       Envoy data plane, GatewayClass "kgateway"
# Sets GATEWAY_CLASS and the Gateway name GW (GW keeps a value the caller exported).

GATEWAY_IMPL="${GATEWAY_IMPL:-agentgateway}"
case "$GATEWAY_IMPL" in
  agentgateway) GATEWAY_CLASS=agentgateway; GW="${GW:-inference-agw}" ;;
  kgateway)     GATEWAY_CLASS=kgateway;     GW="${GW:-inference-kgw}" ;;
  *) echo "GATEWAY_IMPL must be agentgateway or kgateway, got '${GATEWAY_IMPL}'" >&2; exit 1 ;;
esac
