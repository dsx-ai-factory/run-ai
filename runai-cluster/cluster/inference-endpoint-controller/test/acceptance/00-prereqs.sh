#!/usr/bin/env bash
# SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
# SPDX-License-Identifier: Apache-2.0
# Track A step 0 · admin prerequisites. ✅ upstream, none of it is ours.
# Idempotent: safe to re-run.
set -euo pipefail

GIE_VERSION="${GIE_VERSION:-v1.5.0}"            # last release that ships the reference EPP + x-k8s.io Objective/Rewrite CRDs
AGW_VERSION="${AGW_VERSION:-v1.5.0}"
AGW_NS="${AGW_NS:-agentgateway-system}"
# v2.1.3 is the last kgateway release that routes to an InferencePool with the "kgateway" class:
# v2.2.0 removed it (and the inferenceExtension chart value) in favour of the "agentgateway" class.
KGW_VERSION="${KGW_VERSION:-v2.1.3}"
KGW_NS="${KGW_NS:-kgateway-system}"
source "$(dirname "$0")/gateway-impl.sh"
case "$GATEWAY_IMPL" in
  agentgateway) impl_version="$AGW_VERSION"; GATEWAY_API_VERSION="${GATEWAY_API_VERSION:-v1.6.0}" ;;
  # kgateway v2.1 lists TCPRoute and TLSRoute at v1alpha2, which the v1.6.0 CRDs no longer serve:
  # its controller then never becomes ready. v1.4.0 is the version its documentation installs.
  kgateway)     impl_version="$KGW_VERSION"; GATEWAY_API_VERSION="${GATEWAY_API_VERSION:-v1.4.0}" ;;
esac

step() { printf '\n\033[1;32m== %s\033[0m\n' "$*"; }

install_agentgateway() {
  helm upgrade -i agentgateway-crds oci://cr.agentgateway.dev/charts/agentgateway-crds \
    --version "${AGW_VERSION}" -n "${AGW_NS}" --create-namespace
  helm upgrade -i agentgateway oci://cr.agentgateway.dev/charts/agentgateway \
    --version "${AGW_VERSION}" -n "${AGW_NS}" \
    --set inferenceExtension.enabled=true \
    --wait --timeout 5m
}

install_kgateway() {
  helm upgrade -i kgateway-crds oci://cr.kgateway.dev/kgateway-dev/charts/kgateway-crds \
    --version "${KGW_VERSION}" -n "${KGW_NS}" --create-namespace
  helm upgrade -i kgateway oci://cr.kgateway.dev/kgateway-dev/charts/kgateway \
    --version "${KGW_VERSION}" -n "${KGW_NS}" \
    --set inferenceExtension.enabled=true \
    --wait --timeout 5m
}

# The arm64 image of the kgateway v2.1 proxy carries an x86-64 Envoy. It only runs emulated (Docker
# Desktop on Apple Silicon), and emulation needs a writable root filesystem, so on arm64 nodes the
# class default is relaxed. Does nothing on amd64 nodes.
kgateway_arm64_proxy() {
  kubectl get nodes -o jsonpath='{.items[*].status.nodeInfo.architecture}' | grep -q arm64 || return 0
  kubectl apply -f - <<EOF
apiVersion: gateway.kgateway.dev/v1alpha1
kind: GatewayParameters
metadata:
  name: envoy-writable-rootfs
  namespace: ${KGW_NS}
spec:
  kube:
    envoyContainer:
      securityContext:
        readOnlyRootFilesystem: false
EOF
  kubectl patch gatewayclass kgateway --type merge -p \
    "{\"spec\":{\"parametersRef\":{\"group\":\"gateway.kgateway.dev\",\"kind\":\"GatewayParameters\",\"name\":\"envoy-writable-rootfs\",\"namespace\":\"${KGW_NS}\"}}}"
}

step "1/4 Gateway API ${GATEWAY_API_VERSION} standard CRDs"
kubectl apply --server-side --force-conflicts -f \
  "https://github.com/kubernetes-sigs/gateway-api/releases/download/${GATEWAY_API_VERSION}/standard-install.yaml"

step "2/4 GIE ${GIE_VERSION} CRDs (InferencePool + x-k8s.io InferenceObjective / InferenceModelRewrite)"
kubectl apply --server-side --force-conflicts -f \
  "https://github.com/kubernetes-sigs/gateway-api-inference-extension/releases/download/${GIE_VERSION}/manifests.yaml"
kubectl get crd | grep -E 'inference\.networking' || { echo "GIE CRDs missing"; exit 1; }

step "3/4 ${GATEWAY_IMPL} ${impl_version} CRDs + controller, inference extension on"
"install_${GATEWAY_IMPL}"

step "4/4 GatewayClass accepted?"
for i in $(seq 1 30); do
  if kubectl get gatewayclass "$GATEWAY_CLASS" -o jsonpath='{.status.conditions[?(@.type=="Accepted")].status}' 2>/dev/null | grep -q True; then
    kubectl get gatewayclass "$GATEWAY_CLASS"
    if [ "$GATEWAY_IMPL" = kgateway ]; then kgateway_arm64_proxy; fi
    echo "OK: prerequisites installed"
    exit 0
  fi
  sleep 5
done
echo "GatewayClass ${GATEWAY_CLASS} not Accepted after 150s"; kubectl get gatewayclass; exit 1
