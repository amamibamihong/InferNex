
<div align="center">
  <h1 align="center">
      InferNex-Bridge
  </h1>

  <p><b>InferNex 接入 KServe 的适配层，支持双 CRD 声明式部署</b></p>

[![Docs](https://img.shields.io/badge/docs-live-brightgreen)](https://gitcode.com/openFuyao/sig-ai-inference/blob/main/docs/zh/ai_inference_infernex/user_guide/ai_inference_infernex_bridge.md)
[![License](https://img.shields.io/badge/License-Mulan_PSL_v2-blue.svg)](../../LICENSE)
[![Helm](https://img.shields.io/badge/Helm-chart-00a1d6.svg)](https://gitcode.com/openFuyao/sig-ai-inference/blob/main/docs/zh/ai_inference_infernex/user_guide/ai_inference_infernex_bridge.md#%E5%BC%80%E5%A7%8B%E5%AE%89%E8%A3%85)
[![KServe](https://img.shields.io/badge/KServe-LLMInferenceService-326ce5.svg)](https://kserve.github.io/website/docs/0.17/install/llmisvc-install)

</div>

<hr>

## Overview

InferNex-Bridge 是 InferNex 接入 KServe 的**适配层**（Controller + Webhook），按推理实例部署并调和 Mooncake、cache-indexer、PD-Orchestrator、Eagle-Eye 等增强组件。提供两种部署形式：一是 **KServe + InferNex-Bridge**，通过 `LLMInferenceService` 声明推理实例；二是 **`InferNexService` 直连**，由 InferNex-Bridge 统一编排，不经过 KServe。与 [InferNex 主 chart](../../README.md) 的一键 Helm 全栈安装为不同入口。


| 入口                    | 触发条件                          | 推理 Engine / Hermes 路由  | 增强组件（Mooncake、cache-indexer、PD-Orchestrator、Eagle-Eye 等） |
| --------------------- | ----------------------------- | ---------------------- | -------------------------------------------------------- |
| `LLMInferenceService` | `infernex.io/runtime: "true"` | **KServe** 部署          | **InferNex-Bridge** 部署                                   |
| `InferNexService`     | 无 `spec.sourceRef`            | **InferNex-Bridge** 部署 | **InferNex-Bridge** 部署                                   |


增强组件能力范围与 [InferNex 集成部署](https://gitcode.com/openFuyao/sig-ai-inference/blob/main/docs/zh/ai_inference_infernex/user_guide/ai_inference_infernex.md) 一致。架构与责任边界见 [OFEP-0040](https://gitcode.com/openFuyao/ofep/blob/main/ofeps/sig-ai-inference/0040-ofep-Infernex%E6%8E%A5%E5%85%A5kserve%E9%80%82%E9%85%8D%E5%B1%82.md)、[技术规格](docs/InferNex-Bridge-Technical-Specification.md)。

## Quick Start

### 前置依赖

- Kubernetes 集群，`kubectl`、Helm v3+。
- **KServe 路径**：已安装 [KServe](https://kserve.github.io/website/docs/0.17/install/llmisvc-install)（版本 0.17.0–0.19.0，须支持 `LLMInferenceService`）；网关访问时需 Envoy Gateway 及 Gateway API、GIE 相关 CRD。
- **推理集群**：NPU Operator、LWS 等，详见 [InferNex 用户手册 — 前提条件](https://gitcode.com/openFuyao/sig-ai-inference/blob/main/docs/zh/ai_inference_infernex/user_guide/ai_inference_infernex.md#%E5%89%8D%E6%8F%90%E6%9D%A1%E4%BB%B6)。

### Helm 部署

```bash
# 源码
git clone https://gitcode.com/openFuyao/InferNex.git
cd InferNex/component/InferNex-Bridge
helm upgrade --install infernex-bridge ./chart/infernex-bridge \
  -n infernex-bridge-system --create-namespace --wait --timeout 10m

# OCI（推荐）
helm upgrade --install infernex-bridge oci://cr.openfuyao.cn/charts/infernex-bridge \
  --version 0.0.0-latest \
  -n infernex-bridge-system --create-namespace --wait --timeout 10m
```

### 验证部署

```bash
kubectl get pods,svc -n infernex-bridge-system
kubectl get mutatingwebhookconfiguration,validatingwebhookconfiguration | grep infernex-bridge
```

Webhook 与证书就绪后再创建推理实例。安装参数、卸载及实例部署详见 [InferNex Bridge 用户手册](https://gitcode.com/openFuyao/sig-ai-inference/blob/main/docs/zh/ai_inference_infernex/user_guide/ai_inference_infernex_bridge.md)。

### 部署示例

KServe 路径在 `LLMInferenceService` 上设置 `infernex.io/runtime: "true"`；直连路径使用 `InferNexService` + `InferNexServiceConfig`。


| 模式                  | 示例                                                                                                                             |
| ------------------- | ------------------------------------------------------------------------------------------------------------------------------ |
| LLMISVC 聚合          | [aggregate_llmisvc_no_storage_initializer_example.yaml](config/examples/aggregate_llmisvc_no_storage_initializer_example.yaml) |
| LLMISVC P/D         | [pd_llmisvc_no_storage_initializer_example.yaml](config/examples/pd_llmisvc_no_storage_initializer_example.yaml)               |
| InferNexService 聚合  | [aggregate_infernexservice_example.yaml](config/examples/aggregate_infernexservice_example.yaml)                               |
| InferNexService P/D | [pd_infernexservice_example.yaml](config/examples/pd_infernexservice_example.yaml)                                             |


```bash
cd InferNex/component/InferNex-Bridge/config/examples
kubectl apply -f <example>.yaml
```

