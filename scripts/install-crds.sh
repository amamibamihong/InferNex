#!/usr/bin/env bash
set -euo pipefail

GATEWAY_API_VERSION="${GATEWAY_API_VERSION:-v1.2.1}"
INFERENCE_EXTENSION_CRDS_URL="${INFERENCE_EXTENSION_CRDS_URL:-}"

echo "[CRDS] Installing Gateway API CRDs ${GATEWAY_API_VERSION}"
kubectl apply -f "https://github.com/kubernetes-sigs/gateway-api/releases/download/${GATEWAY_API_VERSION}/standard-install.yaml"

if [[ -n "${INFERENCE_EXTENSION_CRDS_URL}" ]]; then
  echo "[CRDS] Installing Inference Extension CRDs from ${INFERENCE_EXTENSION_CRDS_URL}"
  kubectl apply -f "${INFERENCE_EXTENSION_CRDS_URL}"
else
  echo "[CRDS] INFERENCE_EXTENSION_CRDS_URL not set. Skipping Inference Extension CRDs."
fi

echo "[CRDS] Done."


