<div align="center">
  <h1 align="center">
      InferNex
  </h1>

  <p><b>Provides end-to-end one-click integration deployment for openFuyao AI inference service framework</b></p>

 [![Docs](https://img.shields.io/badge/docs-live-brightgreen)](https://gitcode.com/openFuyao/sig-ai-inference/blob/main/docs/en/ai_inference_infernex/user_guide/ai_inference_infernex.md)
 [![License](https://img.shields.io/badge/License-Mulan_PSL_v2-blue.svg)](./LICENSE)
 [![Helm](https://img.shields.io/badge/Helm-chart-00a1d6.svg)](https://gitcode.com/openFuyao/sig-ai-inference/blob/main/docs/en/ai_inference_infernex/user_guide/ai_inference_infernex.md#%E5%BC%80%E5%A7%8B%E5%AE%89%E8%A3%85)
 [![GIE](https://img.shields.io/badge/Gateway_API_Inference_Extension-v1.1.0-orange.svg)](https://github.com/kubernetes-sigs/gateway-api-inference-extension)

</div>

<hr>

## Updates

  - [26-03] Added PD-Orchestrator component, supporting dynamic PD group scaling; intelligent routing added disaster recovery capabilities, including automatic traffic switching, fault detection and request retry; inference backend component refactored and updated, supporting configuration of different versions of vLLM inference engines and non-huggingface models.
  - [25-12] Added inference observability sub-component; intelligent routing implemented gateway plugin based on GIE foundational framework.
  - [25-09] Released AI inference integration deployment alpha version! Supporting intelligent routing Hermes-router with KVCache aware and other strategies, xPyD disaggregated inference engine, global KVCache metadata management, Mooncake distributed KVCache management system integration and other features.

## Overview
This project is built based on mainstream LLM inference technology stack and K8s official project GIE (Gateway API Inference Extension), integrating the following K8s-native high-performance, scalable sub-features, aiming to improve inference throughput and reduce latency, providing efficient and reliable technical support for AI service deployment.

**Intelligent Routing System (Hermes-router)**: Gateway plugin implemented based on GIE foundational framework, with dynamic request distribution and load balancing capabilities; supporting diverse computing load awareness, KV hit awareness, request pressure awareness, request length awareness, semantic awareness and other multi-dimensional awareness capabilities. Users can utilize built-in strategy extensions (KVCache aware strategy, PD long/short request bucket strategy) to achieve optimal node routing for inference requests.

**xPyD Disaggregated Inference Engine**: AI inference backend built based on vLLM high-performance inference engine, supporting xPyD architecture, inference node auto-discovery (Proxy Server), Mooncake KVCache storage and multi-instance flexible deployment.

**PD-Orchestrator**: Elastic orchestration component for PD disaggregated scenarios, integrating tidal algorithm, scaling decision framework and dynamic PD group scaling capabilities, supporting metric and event-driven resource scaling, group and intra-group proportional or custom strategy scaling, and opening user-defined decision and resource management logic extensions.

**Distributed KVCache Management**: Using Mooncake Hccl Transfer Engine to achieve high-speed transmission of KVCache between PD nodes.

**Global KVCache Index (cache-indexer)**: Based on vLLM KV Event mechanism and providing RESTful interface, building distributed global KVCache metadata prefix tree, enabling routing KV-aware awareness capability, achieving efficient utilization of global KVCache resources.

**Inference Observability System (eagle-eye)**: Based on Prometheus standard data collection and reporting format, providing key observability metrics for inference scenarios, covering business runtime metrics, system runtime metrics and resource health metrics; through NATS asynchronous message queue publish-subscribe pattern, providing real-time (millisecond-level) observability capability for key business runtime metrics, supporting near real-time decision capability of key acceleration modules.

## Component Versions

This integration deployment solution includes the following sub-components and their version information:

| Component Name | Version | Optional | Description |
|---------|------|------|------|
| inference-backend | latest | Required | Inference engine backend based on vllm/vllm-ascend |
| pd-orchestrator | latest | Required | PD dynamic scaling component |
| Hermes-router | latest | Optional | Intelligent routing system |
| cache-indexer | latest | Optional | Distributed global KVCache metadata management component |
| eagle-eye | latest | Optional | Observability system |
| vLLM-Ascend |0.13.0 | Optional | Inference engine framework. Users can configure other versions of vLLM-Ascend images. |
| Mooncake |0.3.7.post2 | Optional | Distributed KVCache management. Changes with vLLM-Ascend image version. |

> Note: Some components are optional and need to be enabled through configuration. For detailed configuration, please refer to the [Detailed Configuration](#detailed-configuration) section.

## Quick Start

### Helm Deployment

1. Pull the project installation package.
    ```bash
    helm pull oci://cr.openfuyao.cn/charts/infernex --version xxx
    ```
    Where `xxx` needs to be replaced with the specific project installation package version, such as `0.22.1`. The pulled installation package is in compressed package format.

2. Extract the installation package.
    ```bash
    tar -xzvf infernex-xxx.tgz
    ```
    Where `xxx` needs to be replaced with the specific project installation package version, such as `0.22.1`.

3. Install and deploy.

    Taking namespace `ai-inference` and release name `infernex` as example, execute the following command in the same level directory as `infernex`:
    ```bash
    helm install -n ai-inference infernex ./infernex
    ```

### Source Code Deployment:

1. Pull the project from repository.

    ```bash
    git clone https://gitcode.com/openFuyao/InferNex.git
    ```

2. Install and deploy.

    Taking namespace `ai-inference` and release name `infernex` as example, execute the following command in the same level directory as `InferNex`:
    ```bash
    cd InferNex/charts/infernex
    helm dependency build
    helm install -n ai-inference infernex .
    ```

### Detailed Configuration
For detailed configuration instructions, please refer to the [Configure AI Inference Integration Deployment](https://gitcode.com/openFuyao/sig-ai-inference/blob/main/docs/en/ai_inference_infernex/user_guide/ai_inference_infernex.md#%E9%85%8D%E7%BD%AEai%E6%8E%A8%E7%90%86%E9%9B%86%E6%88%90%E9%83%A8%E7%BD%B2) section in the InferNex User Manual.


## Performance

- **Tool & Agent Application Scenario**: Typical workload is pre-designed, long-length and highly repetitive system prompts across different requests. Verified using Mooncake toolagent trace, totaling 23608 requests, theoretical prefix hit rate about 63%, input/output average about 8596/182 tokens. Using random routing as performance baseline, after enabling KVCache aware routing, aggregate side TTFT average reduction about 37%, E2EL average reduction about 9%, PD side TTFT average reduction about 24%, E2EL average reduction about 19%, performance significantly improved.
- **Multi-turn Dialogue System Prompt Reuse Scenario**: Multi-user multi-turn, each user has independent long rules (system prompt reuse), 960 requests / 32 users, system prompt 4096 tokens, question 128 tokens, concurrency 16 per second. Using random routing as performance baseline, after enabling KVCache aware routing, aggregate side TTFT average reduction about 46%, E2EL average reduction about 17%, PD side TTFT average reduction about 27%, E2EL average reduction about 20%, where aggregate scenario performance significantly improved, PD scenario average latency also has obvious improvement.
- **Long/Short Text Request Scenario**: In testing covering blog articles, report writing and other scenarios across 4 datasets, keeping total NPU card count consistent, using random strategy with homogeneous configuration (4 groups of 1P1D) as performance baseline, PD Bucket strategy with heterogeneous configuration (2 PD groups, differentiated resource ratio) TPS improvement range 16%~28%, performance significantly improved.
- **Inference Observability System**: Pod resource occupation CPU <20m, MEM 3000~3500M; second-level reporting function publisher average **collection duration <10ms**, subscriber average log **reception latency <1ms**. Details available at [eagle-eye performance test report](https://gitcode.com/openFuyao/sig-ai-inference/blob/main/reports/performance/eagle-eye%E6%80%A7%E8%83%BD%E6%B5%8B%E8%AF%95%E6%8A%A5%E5%91%8A-v26.03.md).

> Details available at [InferNex performance test report](https://gitcode.com/openFuyao/sig-ai-inference/blob/main/reports/performance/InferNex%E6%95%B4%E4%BD%93%E6%80%A7%E8%83%BD%E6%B5%8B%E8%AF%95%E6%8A%A5%E5%91%8A-v26.03.md).

## Roadmap
  - [26-06] Hermes-router intelligent routing supports awareness and scheduling based on instance resource saturation state, and two-level scheduling among instances under PD disaggregated architecture.
  - [26-06] InferNex-Deployer improves continuous integration pipeline, adds production-level verification of large model PD disaggregation and multi-instance deployment.
  - [26-06] Elastic-scaler focuses on workload distribution acceleration (weights, images, process startup), supporting high-performance elastic scenarios, while complementing event signal-driven scaling and computing power awareness strategies.
  - [26-X] Eagle-Eye near real-time observability will extend dynamic network resource metrics, extend hardware health and sub-health awareness, adapt to A5 generation specifications and promote error code standardization.
  - [26-X] KVCacheX covers Cache-indexer / conductor and Lingxi enablement related directions; planning to incorporate DSA and Hybrid Attention KV offloading capabilities iterative enhancement.
  - [26-X] Planning KServe integration adaptation for unified management of predictive, LLM and other different types of inference Serving and InferNex, llm-d and other computing stack traffic; collaborating with vLLM-ascend community to publish recommended deployment cases based on InferNex.