# CLAUDE.md

This file provides guidance to Claude Code (claude.ai/code) when working with code in this repository.

## Overview

InferNex is an end-to-end Helm-based deployment package for the openFuyao AI inference service framework. It provides Kubernetes-native integration for LLM inference with intelligent routing, distributed KVCache management, and observability features.

## Deployment

### Helm Installation

From the repository root:
```bash
cd charts/infernex
helm dependency build
helm install -n istio-system infernex .
```

The chart requires installation in the `istio-system` namespace due to Istio gateway integration. Other components use the namespace specified in `global.namespace` (default: `ai-inference`).

### Uninstall
```bash
helm uninstall -n istio-system infernex
```

## Architecture

The system is composed of multiple subcharts under `charts/infernex/charts/`:

### Core Components

1. **inference-gateway-crds** - Custom Resource Definitions including:
   - Gateway API standard CRDs
   - GIE (Gateway API Inference Extension) manifests
   - Istio CRDs

2. **inference-gateway** - Istio-based gateway with GIE support
   - Creates Gateway resource with specified listeners
   - Installs Istio control plane (istiod) with GIE enabled via `ENABLE_GATEWAY_API_INFERENCE_EXTENSION` env var
   - Service type configurable: NodePort or LoadBalancer

3. **inference-backend** - vLLM-based inference engines supporting two modes:
   - **PD (Prefill-Decode) mode** - Separated prefill and decode engines with proxy server for auto-discovery
   - **Aggregated mode** - Combined inference engine
   - Deploys to namespace specified in `global.namespace`
   - Uses vLLM-ascend image for NPU support

### Optional Components

4. **hermes-router** (external OCI chart) - Intelligent routing system with:
   - KVCache-aware routing via cache-indexer integration
   - Configurable routing plugins (scorer-aggregate-kv-cache-aware, picker-min-random)
   - InferencePool management targeting backend services

5. **cache-indexer** (external OCI chart) - Global KVCache metadata management:
   - Discovers inference backends via label selector `inference-backend=true,openfuyao.com/engine=vllm`
   - Provides RESTful API for KV matching/sorting
   - Subscribes to vLLM KV events via ZMQ

6. **hardware-monitor** - DaemonSet for NPU/GPU health monitoring

7. **hardware-diagnosis** - Hardware diagnostics and failure analysis

8. **nats** - Message queue for observability metrics

9. **kube-prometheus-stack** - Prometheus/Grafana monitoring (optional)

## Configuration Structure

Key configuration in `charts/infernex/values.yaml`:

- `global.namespace` - Target namespace for inference components
- `global.cachePath` - Model cache path (default: `/home/llm_cache`)
- `global.modelName` - Default model name
- `inferenceGateway` - Gateway configuration (className, listeners, serviceType)
- `hermes-router` - Routing plugin configuration
- `inference-backend.services[]` - Array of inference service definitions
  - `mode`: "pd" or "aggregated"
  - `enabled`: boolean
  - `openfuyao.*`: openFuyao-specific labels (model, engine, pdRole, pdGroupID)

### PD Mode Service Structure

For `mode: pd` services:
- `pd.prefill.*` - Prefill engine configuration
- `pd.decode.*` - Decode engine configuration
- `pd.proxyServer.*` - Proxy server for engine discovery
- `pd.kvTransferConfig.*` - Mooncake KV transfer configuration

### Aggregated Mode Service Structure

For `mode: aggregated` services:
- `aggregated.*` - Combined engine configuration

## Label Convention

Backend pods use these labels for discovery:
- `inference-backend: "true"` - Marks inference backend pods
- `openfuyao.com/engine` - Engine type (vllm)
- `openfuyao.com/model` - Model identifier (with `/` replaced by `-`)
- `openfuyao.com/pdRole` - PD role: prefill, decode, aggregated, or leader (for proxy)
- `openfuyao.com/pdGroupID` - PD group identifier
- `openfuyao.com/tpSize` - Tensor parallel size
- `openfuyao.com/dpSize` - Data parallel size

## Template Helpers

Key Helm templates in `charts/infernex/charts/inference-backend/templates/_helpers.tpl`:
- `vllm.instance.labels` - Instance metadata labels
- `vllm.instance.serviceName` - Service name generation
- `vllm.pd.resources` - Calculates NPU resources based on TP/DP size
- `vllm.defaultVolumeMounts` - Standard mounts for NPU devices (`/dev/davinci`, `/usr/local/dcmi`, etc.)

## Key Files

- `charts/infernex/values.yaml` - Main configuration
- `charts/infernex/Chart.yaml` - Chart dependencies
- `charts/infernex/charts/inference-backend/templates/_helpers.tpl` - Reusable template helpers
- `charts/infernex/charts/inference-gateway/templates/gateway.yaml` - Gateway resource
