<div align="center">
  <h1 align="center">
      Hermes-router
  </h1>

  [![Docs](https://img.shields.io/badge/docs-live-brightgreen)](https://gitcode.com/openFuyao/sig-ai-inference/blob/main/docs/zh/ai_inference_hermes_routing/user_guide/ai_inference_hermes_routing.md)
   [![License](https://img.shields.io/badge/License-Mulan_PSL_v2-blue.svg)](./LICENSE)
   [![Go Version](https://img.shields.io/badge/Go-1.24.5-blue.svg)](https://golang.org/)
   [![GIE](https://img.shields.io/badge/Gateway_API_Inference_Extension-v1.1.0-orange.svg)](https://github.com/kubernetes-sigs/gateway-api-inference-extension)
</div>
<br/>

## About

Hermes-router 是一个基于 K8s GIE 框架构建的智能路由 EPP（Endpointer Picker）组件，支持 kv cache aware、bucket 等多种路由策略，通过将推理请求路由到最合适的后端服务实例，优化大语言模型（LLM）推理服务的效率和性能。

## Updates

- [2025-12] 基于 K8s GIE（Gateway API Inference Extension）重构，现支持与 Istio 等开源网关集成，新增3种适用于PD分离架构的路由策略：分桶调度策略 pd-bucket、随机调度策略 pd-random-bucket 以及多因素KVCache感知策略 pd-kv-cache-aware。新架构支持开发者快速创建新的路由策略。
- [2025-09] v25.09 首版本发布，基于 Gin 实现高性能路由策略，退出2种适用于PD聚合架构的路由策略：多因素KVCache感知策略 kv-cache-aware、轮询路由策略。

## Overview

- 设计遵循 K8s GIE 框架，天然支持 K8s 网关体系，可集成 Istio 等多种开源网关，支持以可插拔组件形式加入已有网关的集群，增加AI推理路由能力。
- 提供多种创新路由策略，支持 PD 聚合/分离多种推理后端架构。
   - kv-cache-aware(PD aggregate/disaggregate)：支持自定义得分函数的多因素KV Cache感知路由策略，在多轮对话等存在重复请求的场景提升推理性能。
   - pd-bucket (PD disaggregate)：支持自定义参数的分桶调度策略，在长短请求、中高并发场景提升推理吞吐量。
- 动态推理服务发现，支持在运行时新增/删除推理后端，从而灵活调整推理资源投入。

## Architecture

Hermes-router处理推理请求分为以下步骤：

1. **服务发现**：Hermes-router 通过 InferencePool 资源发现匹配的后端模型服务 Pod
2. **模型匹配**：当请求到达 Gateway 时，Gateway 通过 HTTPRoute 将请求转发到 InferencePool
3. **路由决策**：InferencePool 调用 Hermes-router 作为 EPP 进行路由决策：
   - Filter 插件：过滤符合条件的 Pod（如按 Prefill/Decode 角色过滤）
   - Scorer 插件：对每个 Pod 进行评分（考虑负载、KV Cache 命中率等）
   - Picker 插件：根据评分选择最优的 Pod 或 Pod组
4. **请求转发**：Gateway 根据 Hermes-router 的决策结果，将请求转发到选中的后端 Pod

## Quick Start

本项目提供了两个完整的示例，演示如何使用 Hermes-router 实现不同的路由策略。

### 示例 1: PD Bucket 路由 (`1_pd_bucket`)

#### 场景说明

在 PD Bucket 路由模式下，Hermes-router 会将推理请求的 Prefill 阶段和 Decode 阶段分别路由到专用的 Prefill Pod 和 Decode Pod，通过负载均衡算法（Bucket 算法）来平衡各 Pod 的负载。

#### 组件说明

该示例包含以下 Helm Charts：

- **gateway**: 部署 Kubernetes Gateway 资源，作为流量入口
- **hermes-router**: 部署 Hermes-router 和 InferencePool，配置 PD Bucket 路由策略
- **vllm-pd**: 部署支持 PD 分离的 vLLM 服务（包含 Leader、Prefill、Decode Pod）

#### 使用方法

1. **进入示例目录**：
   ```bash
   cd examples/1_pd_bucket
   ```

2. **配置参数**（可选）：
   编辑 `charts/hermes-router/values.yaml` 文件，根据需要调整以下配置：
   - `inferencepool.inferenceExtension.image`: Hermes-router 镜像地址和版本
   - `inferencepool.inferencePool.modelServers.matchLabels`: 后端服务的标签选择器
   - 路由策略参数（alpha、beta、decayFactor、bucketSeperateLength 等）

3. **部署服务**：
   ```bash
   # 部署 Gateway
   helm install inference-gateway ./charts/gateway -n <namespace> --create-namespace
   
   # 部署 vLLM PD 服务
   helm install vllm-pd ./charts/vllm-pd -n <namespace>
   
   # 部署 Hermes-router
   helm install vllm-qwen-qwen3-8b ./charts/hermes-router -n <namespace> -f ../profiles/epp-pd-bucket.yaml
   ```

4. **验证部署**：
   ```bash
   # 检查 Gateway 状态
   kubectl get gateway -n <namespace>
   
   # 检查 InferencePool 状态
   kubectl get inferencepool -n <namespace>
   
   # 检查 Hermes-router Pod 状态
   kubectl get pods -n <namespace> -l inferencepool=<INFERENCEPOOL_NAME>-epp
   
   # 检查 vLLM Pod 状态
   kubectl get pods -n <namespace> -l openfuyao.com/pdRole
   ```

5. **发送测试请求**：
   ```bash
   # 获取 Gateway 地址
   GATEWAY_IP=$(kubectl get gateway inference-gateway -n <namespace> -o jsonpath='{.status.addresses[0].value}')
   
   # 发送推理请求
   curl -X POST http://${GATEWAY_IP}/v1/completions \
     -H "Content-Type: application/json" \
     -d '{
       "model": "Qwen/Qwen3-8B",
       "prompt": "Hello, how are you?",
       "max_tokens": 100
     }'
   ```

#### 配置说明

PD Bucket 路由的关键配置位于 `charts/hermes-router/values.yaml` 中的 `pluginsCustomConfig` 部分：

- **filter-by-pd-label**: 根据 Pod 标签过滤 Leader、Prefill、Decode 角色
- **scorer-pd-bucket**: PD Bucket 评分器，根据负载情况对 Pod 进行评分
- **picker-random-pd-bucket**: 随机选择 PD Bucket 中的 Pod
- **pd-header-handler**: 在请求头中注入 Prefill/Decode Pod 地址信息

### 示例 2: KV Cache 感知路由 (`2_kv_aware`)

此示例演示了如何使用 Hermes-router 实现基于 KV Cache 命中率的智能路由。

#### 场景说明

在 KV Cache 感知路由模式下，Hermes-router 会实时查询 KV Cache 管理器，获取每个后端实例的 Cache 命中情况，优先将请求路由到 Cache 命中率更高的实例，从而减少重复计算，提升推理效率。

#### 组件说明

该示例包含以下 Helm Charts：

- **gateway**: 部署 Kubernetes Gateway 资源
- **hermes-router**: 部署 Hermes-router 和 InferencePool，配置 KV Cache 感知路由策略
- **vllm-pd**: 部署支持 KV Cache 的 vLLM 服务
- **vllm**: 部署标准的 vLLM 服务（可选）

#### 使用方法

1. **进入示例目录**：
   ```bash
   cd examples/2_kv_aware
   ```

2. **配置 KV Cache 管理器**：
   确保 KV Cache 管理器服务（cache-indexer-service）已部署并正常运行。编辑 `charts/hermes-router/values.yaml`，配置 KV Cache 管理器的连接信息：
   ```yaml
   pluginsCustomConfig:
     epp-aggregate-kv-cache-aware.yaml: |
       ...
       plugins:
       - type: scorer-aggregate-kv-cache-aware
         parameters:
           kvCacheManagerIP: cache-indexer-service  # 全局KV Cache管理服务地址
           kvCacheManagerPort: 8080
           kvCacheManagerPath: /match_sort
           kvCacheManagerTimeout: 10  # 超时时间（秒）
   ```

3. **部署服务**：
   ```bash
   # 部署 Gateway
   helm install inference-gateway ./charts/gateway -n <namespace> --create-namespace
   
   # 部署 vLLM 服务
   helm install vllm-pd ./charts/vllm-pd -n <namespace>
   
   # 部署 Hermes-router
   helm install vllm-qwen-qwen3-8b ./charts/hermes-router -n <namespace> -f ../profiles/epp-pd-kv-cache-aware.yaml
   ```

4. **验证和测试**：
   参考示例 1 的验证步骤，检查各组件状态并发送测试请求。

#### 配置说明

KV Cache 感知路由的关键配置：

- **scorer-aggregate-kv-cache-aware**: 聚合 KV Cache 感知评分器，综合考虑：
  - `kvCacheHitNotRateWeight`: KV Cache 未命中率权重
  - `xpuCacheUsageWeight`: XPU Cache 使用率权重
  - `waitingRequestWeight`: 等待请求数量权重
- **picker-min-random**: 选择评分最低的 Pod（Cache 命中率最高、负载最低）

### 路由策略配置

项目在 `examples/profiles/` 目录下提供了多种路由策略的配置模板：

- **epp-pd-bucket.yaml**: 纯 PD Bucket 路由策略
- **epp-kv-cache-aware.yaml**: 纯 KV Cache 感知路由策略
- **epp-pd-kv-cache-aware.yaml**: PD + KV Cache 组合路由策略
- **epp-random-pd-bucket.yaml**: 随机 PD Bucket 路由策略

您可以将这些配置文件的内容复制到 `charts/hermes-router/values.yaml` 的 `pluginsCustomConfig` 部分，或通过 `pluginsConfigFile` 引用外部配置文件。

## 本地构建

### 镜像构建

#### 构建参数

- `COMMIT`：当前git commit的哈希值
- `VERSION`：组件版本
- `SOURCE_DATE_EPOCH`：镜像rootfs的时间戳

#### 构建命令

- 构建并推送到指定OCI仓库

  <details open>
  <summary>使用<code>docker</code></summary>

  ```bash
  docker buildx build . -f <path/to/dockerfile> \
      -o type=image,name=<oci/repository>:<tag>,oci-mediatypes=true,rewrite-timestamp=true,push=true \
      --platform=linux/amd64,linux/arm64 \
      --provenance=false \
      --build-arg=COMMIT=$(git rev-parse HEAD) \
      --build-arg=VERSION=0.0.0-latest \
      --build-arg=SOURCE_DATE_EPOCH=$(git log -1 --pretty=%ct)
  ```

  </details>
  <details>
  <summary>使用<code>nerdctl</code></summary>

  ```bash
  nerdctl build . -f <path/to/dockerfile> \
      -o type=image,name=<oci/repository>:<tag>,oci-mediatypes=true,rewrite-timestamp=true,push=true \
      --platform=linux/amd64,linux/arm64 \
      --provenance=false \
      --build-arg=COMMIT=$(git rev-parse HEAD) \
      --build-arg=VERSION=0.0.0-latest \
      --build-arg=SOURCE_DATE_EPOCH=$(git log -1 --pretty=%ct)
  ```

  </details>

  其中，`<path/to/dockerfile>`为Dockerfile路径，`<oci/repository>`为镜像地址，`<tag>`为镜像tag

- 构建并导出OCI Layout到本地tarball

  <details open>
  <summary>使用<code>docker</code></summary>

  ```bash
  docker buildx build . -f <path/to/dockerfile> \
      -o type=oci,name=<oci/repository>:<tag>,dest=<path/to/oci-layout.tar>,rewrite-timestamp=true \
      --platform=linux/amd64,linux/arm64 \
      --provenance=false \
      --build-arg=COMMIT=$(git rev-parse HEAD) \
      --build-arg=VERSION=0.0.0-latest \
      --build-arg=SOURCE_DATE_EPOCH=$(git log -1 --pretty=%ct)
  ```

  </details>
  <details>
  <summary>使用<code>nerdctl</code></summary>

  ```bash
  nerdctl build . -f <path/to/dockerfile> \
      -o type=oci,name=<oci/repository>:<tag>,dest=<path/to/oci-layout.tar>,rewrite-timestamp=true \
      --platform=linux/amd64,linux/arm64 \
      --provenance=false \
      --build-arg=COMMIT=$(git rev-parse HEAD) \
      --build-arg=VERSION=0.0.0-latest \
      --build-arg=SOURCE_DATE_EPOCH=$(git log -1 --pretty=%ct)
  ```

  </details>

  其中，`<path/to/dockerfile>`为Dockerfile路径，`<oci/repository>`为镜像地址，`<tag>`为镜像tag，`path/to/oci-layout.tar`为tar包路径

- 构建并导出镜像rootfs到本地目录

  <details open>
  <summary>使用<code>docker</code></summary>

  ```bash
  docker buildx build . -f <path/to/dockerfile> \
      -o type=local,dest=<path/to/output>,platform-split=true \
      --platform=linux/amd64,linux/arm64 \
      --provenance=false \
      --build-arg=COMMIT=$(git rev-parse HEAD) \
      --build-arg=VERSION=0.0.0-latest
  ```

  </details>
  <details>
  <summary>使用<code>nerdctl</code></summary>

  ```bash
  nerdctl build . -f <path/to/dockerfile> \
      -o type=local,dest=<path/to/output>,platform-split=true \
      --platform=linux/amd64,linux/arm64 \
      --provenance=false \
      --build-arg=COMMIT=$(git rev-parse HEAD) \
      --build-arg=VERSION=0.0.0-latest
  ```

  </details>

  其中，`<path/to/dockerfile>`为Dockerfile路径，`path/to/output`为本地目录路径

### Helm Chart构建

- 打包Helm Chart

  ```bash
  helm package <path/to/chart> -u \
      --version=0.0.0-latest \
      --app-version=openFuyao-<version>
  ```

  其中，`<path/to/chart>`为Chart文件夹路径，`<version>`为openFuyao版本号，如`v25.xx`

- 推送Chart包到指定OCI仓库

  ```bash
  helm push <path/to/chart.tgz> oci://<oci/repository>:<tag>
  ```

  其中，`<path/to/chart.tgz>`为Chart包路径，`<oci/repository>`为Chart包推送地址，`<tag>`为Chart包tag
