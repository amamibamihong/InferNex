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

Hermes-router 是一个基于 K8s GIE 框架构建的智能路由 EPP（Endpointer Picker）组件，支持 kv cache aware、bucket 等多种高级路由策略，通过将推理请求路由到最合适的后端服务实例，优化大语言模型（LLM）推理服务的效率和性能。

## 最新进展 🔥
- [2026-03] 新增生产场景容灾能力，包含自动切流、故障感知以及推理请求重试。
- [2025-12] 基于 K8s GIE（Gateway API Inference Extension）重构，现支持与 Istio 等开源网关集成，新增3种适用于PD分离架构的路由策略：分桶调度策略 pd-bucket、随机调度策略 pd-random-bucket 以及多因素KVCache感知策略 pd-kv-cache-aware。新架构支持开发者快速创建新的路由策略。
- [2025-09] v25.09 首版本发布，基于 Gin 实现高性能路由策略，推出2种适用于聚合架构的路由策略：多因素KVCache感知策略 kv-cache-aware、轮询路由策略。

## 关键特性

- 设计遵循 K8s GIE 框架，天然支持 K8s 网关体系，可集成 Istio 等多种开源网关，支持以可插拔组件形式加入已有网关的集群，提升AI推理性能。
- 提供多种创新路由策略，支持 聚合/PD分离等多种推理后端架构。
   - kv-cache-aware(PD aggregate/disaggregate)：支持自定义得分函数的多因素KV Cache感知路由策略，在KV Cache高重复率场景（工具/智能体、多轮对话等）显著提升推理性能。
   - pd-bucket (PD disaggregate)：支持自定义参数的分桶调度策略，在长短请求、中高并发场景提升推理吞吐量。
- 动态推理服务发现，支持在运行时新增/删除推理后端，灵活进行路由调度。
- 基于 Istio 等开源网关提供容灾能力。

## 整体架构

Hermes-router处理推理请求分为以下步骤：

1. **服务发现**：Hermes-router 通过 InferencePool 资源发现匹配的后端模型服务 Pod；
2. **模型匹配**：当请求到达 Gateway 时，Gateway 通过 HTTPRoute 将请求转发到 InferencePool；
3. **路由决策**：InferencePool 调用 Hermes-router 作为 EPP 进行路由决策：
   - Filter 插件：过滤符合条件的 Pod（如按 Prefill/Decode 角色过滤）；
   - Scorer 插件：对每个 Pod 进行评分（考虑负载、KV Cache 命中率等）；
   - Picker 插件：根据评分选择最优的 Pod 或 Pod组；
4. **请求转发**：Gateway 根据 Hermes-router 的决策结果，将请求转发到选中的后端 Pod；
5. **请求重试**（可选）：Gateway 检测到请求异常，重新选取后端 Pod 发送请求。

## 快速开始

这里演示在聚合架构下部署 Hermes-router，路由策略使用 kv-cache-aware。

### 场景说明

在 KV Cache 感知路由模式下，Hermes-router 会实时查询 KV Cache 管理器 cache-indexner，获取每个后端实例的 KV Cache 命中情况，优先将请求路由到命中率更高的实例，从而减少重复计算，提升推理效率。

### 组件说明

该示例包含以下 Helm Charts：

- **gateway**: 部署 Kubernetes Gateway 资源
- **hermes-router**: 部署 Hermes-router 和 InferencePool，配置 KV Cache 感知路由策略
- **vllm**: 部署标准的聚合 vLLM 服务（本示例使用）
- **vllm-pd**: 部署 PD 分离的 vLLM 服务（可选）

### 开始部署

1. **进入仓库根目录**
   ```bash
   cd /path/to/hermes-router
   ```

2. **配置 Prefix Cache 数据源**
    确保 Prefix Cache 数据源已部署并能为请求控制阶段写入 endpoint 上的 `PrefixCacheMatchInfo`。KV Cache scorer 现在直接消费该属性，不再读取 scorer 侧的 manager 连接参数。对应配置示例如下：
    ```yaml
    inferenceExtension:
       pluginsConfigFile: default-plugins.yaml
       routing:
          enabled: true
          deploymentMode: aggregate
          profile: kv-cache-aware
          tokenizer:
             model: Qwen/Qwen3-8B
             socketPath: /var/run/tokenizer/tokenizer.sock
          requestTracking:
             storeName: hermes-inflight
             persistence:
                enabled: false
          cacheIndexer:
             address: http://cache-indexer-service:8080
          kvCacheAware:
             kvCacheNotHitRateWeight: 1.0
             xpuCacheUsageWeight: 1.0
             waitingRequestWeight: 1.0
             inflightWeight: 1.0
    ```

      当 `routing.profile=kv-cache-aware` 时，Chart 会自动渲染 `tokenizer`、`prefix-cache-producer`、`request-lifecycle-tracker` 和 `inflight-data-producer`。其中 `prefix-cache-producer` 会消费 tokenizer 生成的 `TokenizedPrompt`，因此需要显式设置 `inferenceExtension.routing.tokenizer.model`，并确保最终解析出的 `tokenizer.socketPath` 上有可用的 tokenizer 后端。`routing.tokenizer.backend` 在插件里默认就是 `hf`，所以 values 和示例里不再默认暴露；只有需要覆盖成非默认行为时再显式设置。若启用了 chart 管理的 tokenizer sidecar，则 `routing.tokenizer.socketPath` 可以省略，模板会默认复用 `inferenceExtension.tokenizer.socketPath`，避免在 plugin 和 sidecar 两处重复维护同一个 UDS 路径。`standalone` chart 的默认 values 已经按这个方式收口；`hermes-router` chart 则可以通过环境覆盖显式开启或接入现有 tokenizer sidecar。同时也需要配置 `inferenceExtension.routing.cacheIndexer.address` 与 `inferenceExtension.routing.requestTracking.storeName`。`requestTracking.persistence.enabled` 默认关闭；只有显式开启时才需要配置落盘路径。`prefix-cache-filter` 相关阈值配置位于 `inferenceExtension.routing.prefixCacheFilter`，当前仅 prediction 路由会消费它；如果不配置，Chart 会默认使用 `threshold: 0.5`。

    当前仓库提供 3 个 KV 感知 scorer：`kvcache-aware-scorer` 仅用于聚合部署，`pd-kvcache-aware-scorer` 仅用于 PD 分离部署，`auto-kvcache-aware-scorer` 自动识别两种 endpoint 形态并分别打分。

   如需开启容灾能力，详见[独立部署时开启容灾](https://gitcode.com/openFuyao/sig-ai-inference/blob/main/docs/zh/ai_inference_hermes_routing/user_guide/ai_inference_hermes_routing.md#%E7%8B%AC%E7%AB%8B%E9%83%A8%E7%BD%B2%E6%97%B6%E5%BC%80%E5%90%AF%E5%AE%B9%E7%81%BE)

3. **部署服务**
   ```bash
   # 更新本地 chart 依赖
   helm dependency update charts/hermes-router

   # 部署 Gateway
   helm install inference-gateway ./charts/gateway -n <namespace> --create-namespace
   
   # 部署 vLLM 服务
   helm install vllm ./charts/vllm -n <namespace>
   
   # 部署 Hermes-router
   helm install vllm-qwen-qwen3-8b ./charts/hermes-router -n <namespace> -f examples/profiles/aggregate-kv-cache-aware.yaml
   ```
4. **验证部署**（可选）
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

5. **发送测试请求**（可选）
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

### 相关文档

更多项目细节请见：
- [Hermes-router 开发指南](https://gitcode.com/openFuyao/sig-ai-inference/blob/main/docs/zh/ai_inference_hermes_routing/developer_guide/ai_inference_hermes_routing_plugin_in_development_guide.md)
- [Hermes-router 用户手册](https://gitcode.com/openFuyao/sig-ai-inference/blob/main/docs/zh/ai_inference_hermes_routing/user_guide/ai_inference_hermes_routing.md)
