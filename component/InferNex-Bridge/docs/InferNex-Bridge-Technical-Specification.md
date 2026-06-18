# InferNex-Bridge 技术规格说明文档

## §0 文档性质

本文件为 InferNex-Bridge 的**技术规格与责任边界契约**。设计依据见提案 [OFEP-0040-InferNex 接入 KServe 适配层](https://gitcode.com/openFuyao/ofep/blob/main/ofeps/sig-ai-inference/0040-ofep-Infernex%E6%8E%A5%E5%85%A5kserve%E9%80%82%E9%85%8D%E5%B1%82.md)。

安装步骤与部署示例见用户手册；Webhook 补丁明细与镜像版本见**附录**。

---

## §1 环境前提


| 部署入口                             | 详见       |
| -------------------------------- | -------- |
| `LLMInferenceService`（KServe 兼容） | **§1.1** |
| `InferNexService`                | **§1.2** |


下列基础设施 **由用户/集群安装维护**；InferNex-Bridge **不负责**，除非下文另有说明。

### 1.1 `LLMInferenceService` 入口（KServe）

InferNex-Bridge **仅**负责增强组件与 `LLMInferenceServiceConfig` 补丁（§5、附录 A）；**engine、Hermes Router、网关**由 **KServe** 调和。

依赖 **KServe 0.17.0 至 0.19.0**（LLMInferenceService 模式）；其它 KServe 版本不在本规格保证范围内。集群须先满足 KServe LLMInferenceService 安装前提，详见 [KServe 0.17 LLMInferenceService Prerequisites](https://kserve.github.io/website/docs/0.17/install/llmisvc-install#prerequisites)（0.18 / 0.19 安装前提与 0.17 一致），主要包括：

- cert-manager
- Gateway API CRDs and Extension CRDs
- Envoy Gateway
- Envoy AI Gateway
- Gateway API resources（GatewayClass、Gateway）
- LWS Operator（LeaderWorkerSet）- 按需安装
- External Load Balancer（本地集群）- 按需安装

**LLMInferenceServiceConfig 命名空间（必须遵循）**

- KServe 预设模板（如 `kserve-config-llm-template`）须安装在 `kserve` 命名空间；`baseRefs` 默认从此解析。
- InferNex-Bridge mutating webhook 在 `kserve` 与 **LLM 所在命名空间**补丁附录 A 名单内 Config；未装于 `kserve` 则无法补丁，可能导致兼容异常。
- scheduler、router 等名单外 Config 由用户/KServe 侧负责。

**InferNex-Bridge 额外前提**：已安装 controller 与 Webhook；Chart 默认 `InferNexServiceConfig` 模板（增强组件）；启用 Eagle-Eye 时需 NATS / kube-prometheus-stack。

### 1.2 `InferNexService` 入口

不经过 KServe LLMInferenceService，**§1.1 中 KServe LLMInferenceService 前置项非必需**（除非同时使用 `LLMInferenceService`）。


| 依赖项                                                    | 说明                                                         |
| ------------------------------------------------------ | ---------------------------------------------------------- |
| **InferNex-Bridge**                                    | 已安装；`InferNexServiceConfig` 在 InferNex-Bridge 模板命名空间（§2.3） |
| **Gateway API + GIE CRD、Envoy Gateway + GatewayClass** | 仅当需要对外暴露推理入口（启用 IGR）时需要；默认不启用 IGR 则不做端到端网关打通               |
| **NATS / kube-prometheus-stack**                       | 仅启用 Eagle-Eye 时需要                                          |


---

## §2 架构与双入口


| 入口                    | 触发条件                       | 推理 / Router         | 增强组件                |
| --------------------- | -------------------------- | ------------------- | ------------------- |
| `LLMInferenceService` | `infernex.io/runtime=true` | **KServe**          | **InferNex-Bridge** |
| `InferNexService`     | 无 `spec.sourceRef`         | **InferNex-Bridge** | **InferNex-Bridge** |


### 2.1 `LLMInferenceService` 入口

带标签的 `LLMInferenceService` 会触发 InferNex-Bridge **自动创建同名** `InferNexService`（`spec.sourceRef` 指向该 LLM）。LLM 删除或去标签 → InferNex-Bridge **删除**该 `InferNexService` 及增强组件。

- **勿**手工改该 `InferNexService` 的 `spec.engine` / router（InferNex-Bridge 不 reconcile engine/router）。
- **Engine / Router**：`LLMInferenceService.baseRefs` → **LLMInferenceServiceConfig**，**KServe** 调和。
- **增强组件**：上述 `InferNexService` reconcile；配置来自其 `baseRefs` → **InferNexServiceConfig**，或 Chart 默认模板 `infernex-default-aggregate-template`、`infernex-default-pd-template`。
- `status` 中 engine/router Ready 标注 **managed by linked LLMInferenceService**，不作为 InferNex-Bridge 整体 Ready 条件。

### 2.2 `InferNexService` 入口

用户直接创建 `InferNexService`（可无 `sourceRef`）。InferNex-Bridge 负责 engine、Hermes、增强组件及可选 IGR 全生命周期。**默认不启用 IGR**（Chart 默认模板中 `spec.intelligentGatewayRouting.router.enabled=false`），仅部署集群内推理引擎与增强组件，**不保证**具备「集群外客户端 → Gateway → Hermes Router → Engine」的端到端访问能力。若需对外入口，须在 `InferNexService` 或 `InferNexServiceConfig` 中按 **aggregate / pd** 模式将 `router.enabled` 设为 `true`，并补齐 Gateway、HTTPRoute、InferencePool 与 Router 模板（配置差异见用户手册）。

### 2.3 `baseRefs` 与 Config 命名空间


| CR                    | `baseRefs` 引用                 | 命名空间                                                              |
| --------------------- | ----------------------------- | ----------------------------------------------------------------- |
| `InferNexService`     | **InferNexServiceConfig**     | InferNex-Bridge 模板 NS（`INFERNEX_TEMPLATE_NAMESPACE` / release NS） |
| `LLMInferenceService` | **LLMInferenceServiceConfig** | 预设须在 `kserve`（§1.1）                                               |


两套 Config **不可混用**。

---

## §3 组件归属


| 组件                                                  | 谁 reconcile                                                       | 说明                                                            |
| --------------------------------------------------- | ----------------------------------------------------------------- | ------------------------------------------------------------- |
| vLLM-Ascend                                         | LLM 入口：**KServe**；`InferNexService` 入口：**InferNex-Bridge**        | 镜像由 Config / CR 提供，即用户自行定义                                    |
| Hermes-Router                                       | LLM 入口：**KServe**；`InferNexService` 入口：**InferNex-Bridge**        | 镜像由 Config / CR 提供，即用户自行定义                                    |
| Proxy-Server、Cache-Indexer、Mooncake、PD-Orchestrator | **InferNex-Bridge**                                               | 增强组件；PD-Orchestrator 含 bundled CRD                            |
| Eagle-Eye                                           | **InferNex-Bridge**（DaemonSet）                                    | 需 NATS、Prometheus 等前提                                         |
| Envoy Gateway 控制器                                   | **用户**                                                            | InferNex-Bridge 不管理                                           |
| IGR（Gateway / HTTPRoute / InferencePool）            | LLM 入口：**KServe**；`InferNexService` 入口且启用 IGR：**InferNex-Bridge** | InferNex-Bridge 托管 IGR 需无 `sourceRef` 且 `router.enabled=true` |


Chart 默认模板（`infernex-default-aggregate-template`、`infernex-default-pd-template`）启用 cache-indexer、mooncake、pdOrchestrator、Eagle-Eye；**IGR 默认关闭**（`router.enabled: false`）。aggregate 与 pd 的对外网关、HTTPRoute、Router 片段需用户自行配置；未配置时**不提供**端到端对外路由，仅保证集群内组件就绪。

**Admission**：无 `sourceRef` 的 `InferNexService` 经 validating webhook 进行 `InferNexService` 字段校验。

---

## §4 副本与扩缩（仅推理 engine）

增强组件与 Hermes（`InferNexService` 入口）副本由 InferNex-Bridge **声明式**管理，不支持仅靠外部 patch。


| 入口                    | reconcile 方         | 省略 `replicas`   | 填写 `replicas`                                                     |
| --------------------- | ------------------- | --------------- | ----------------------------------------------------------------- |
| `LLMInferenceService` | **KServe**          | 默认 1；**支持外部扩缩** | **不支持外部扩缩**：视为声明式期望值                                              |
| `InferNexService`     | **InferNex-Bridge** | 默认 1；**支持外部扩缩** | **不支持外部扩缩**：视为声明式期望值，InferNex-Bridge 将按 CR/Config 持续收敛（外部改副本会被回滚） |


「省略」= YAML 不写该字段（非 `0`）。`no-replicas` 类示例指 **engine** 省略 replicas；Router 仍可写 `replicas: 1`。任一层 Config 写了 `engine.*.replicas` 即视为已声明。

**多 Pod DP 与 LWS**：`engine.*.dataParallelSize` / `dataParallelSizeLocal` 计算 `groupSize`；`groupSize>1` 时 Bridge 创建 **LeaderWorkerSet**（否则 **Deployment**）。LWS 上省略 `replicas` 表示默认 **1 组**（组内 Pod 数 = `groupSize`）；外部 **ResourceScalingGroup** 由用户自建，Bridge 不生成 RSG CR。

**LWS leader / worker 模板**：`engine.*.template` 用于 Deployment Pod 与 LWS **leader**（index 0）；可选 `engine.*.worker` 用于 LWS **非 leader** Pod。省略 `worker`、或 `worker` 无 containers 时，Bridge 将 worker Pod 模板回退为 `template`（与 Phase 1 相同）。`groupSize==1` 时若设置了有效 `worker`（containers 非空），Admission 拒绝。

---

## §5 Admission 行为摘要

**LLM Mutating Webhook**（`infernex.io/runtime=true`）：**不修改** LLM 对象；幂等地 patch `kserve` 与 **LLM 所在命名空间**内附录 A 名单 Config。`spec.model.uri` 等校验归 **KServe**，InferNex-Bridge 无 LLM validating webhook。

**可能影响（简述）**：该 Webhook 会对名单内 `LLMInferenceServiceConfig` 做一次性兼容补丁（详见附录 A）。**Workload 类 6 个 Config**：清空 decode `initContainers`、移除 `drop: ALL`。`**kserve-config-llm-scheduler` 仅**改 `spec.router.scheduler.template`（剥离 llm-d tokenizer 字段、删 `main.command`），**不**写 `spec.template`、**不**清 init、**不**剥 scheduler 的 `drop: ALL`。若需 LLM-D，须在 LLMISVC 或片段 Config 中显式补回相应字段。

**InferNexService Validating Webhook**：仅 **无** `sourceRef`（或非 LLM 的 sourceRef）时校验 **InferNexService** 字段合法性 。

---

## §6 适用范围与边界说明

本规格描述 InferNex-Bridge 在 **§1 环境前提**满足时的对外交互契约（资源归属、Admission 行为、默认模板与组件调和边界）。若使用环境偏离这些前提（例如：KServe 版本不在 0.17.0–0.19.0 范围内、未满足网关前提、用户侧改动 Chart/镜像、或在用户手册示例范围外组合使用），实际行为可能与本规格不一致，需要按现场配置与上游组件行为进行排查与验证。各组件经验证镜像见附录 B；**`LLMInferenceService` / `InferNexService` 多机多卡已验证规格场景**见附录 E。

---

## 附录 A：Webhook 补丁明细

**名单内 Config（7 个）**：`kserve-config-llm-template`、`kserve-config-llm-worker-data-parallel`、`kserve-config-llm-decode-template`、`kserve-config-llm-decode-worker-data-parallel`、`kserve-config-llm-prefill-template`、`kserve-config-llm-prefill-worker-data-parallel`、`kserve-config-llm-scheduler`。

**补丁内容**：

1. **Workload 类 Config**（6 个，**不含** `kserve-config-llm-scheduler`）：清空 `spec.template.initContainers`；去掉 `spec.template` / `spec.prefill.template` / `spec.worker` / `spec.prefill.worker` 上 `capabilities.drop` 中的 `ALL`。
2. `**kserve-config-llm-scheduler` only**（`spec.router.scheduler.template`）：**保留** `tokenizer` 容器骨架与可写 `**tokenizer-tmp`→`/tmp`**（Hermes chart 无此项，供 `readOnlyRootFilesystem` 下 torch 使用）；剥离 llm-d 探针/`ports`/`env` 等；删除 `tokenizer-uds` 与 preset emptyDir `tokenizer-cache`（LLMISVC 用 hostPath `tokenizer-cache` 覆盖）；删除 `main.command` 与 `main` 上 `tokenizer-uds`。**不**执行 workload 补丁。LLMISVC template 宜显式声明 `tokenizer-tmp` 与 `tokenizer-cache`（与 chart 一致）。

**不在名单内**：`kserve-config-llm-router-route`（HTTPRoute-only，通常 no-op）。

**幂等**：每个 Config 首次补丁后写入注解 `infernex.io/llm-inference-service-config-mutated=infernex`；**已带该注解的 Config 不会再次执行补丁**。若集群在增加 scheduler tokenizer 剥离逻辑之前已变异，需删除该注解后重新触发带 `infernex.io/runtime=true` 的 `LLMInferenceService` 创建/更新，或替换 Config 后再触发。

**恢复 LLM-D**：须在 `LLMInferenceService` 或 `LLMInferenceServiceConfig` 片段中**显式**补回 decode 路径的 `initContainers`、scheduler `tokenizer` 的 llm-d 探针/ports/env/volumeMounts 及 `tokenizer-*` 卷，并按需补回相关 `securityContext`（例如 `capabilities.drop`）；勿仅覆盖回原始 Config 文件。

---

## 附录 B：默认镜像版本

以 Chart release（`internal/assets` + chart 模板）为准。**master 分支**内置 openfuyao 组件镜像（含 Eagle-Eye）对齐 **26.6.0-rc.3** 线。vLLM-Ascend、Mooncake metadata 等引擎/基础镜像版本见下表。


| 组件                           | 版本/标签       | 镜像                                                       |
| ---------------------------- | ----------- | -------------------------------------------------------- |
| vLLM-Ascend                  | v0.18.0     | `hub.oepkgs.net/openfuyao/ascend/vllm-ascend`            |
| mooncake-master              | v0.18.0     | `hub.oepkgs.net/openfuyao/ascend/vllm-ascend`            |
| mooncake-metadata            | 8.6.1       | `hub.oepkgs.net/openfuyao/redis`                         |
| hermes-router                | 26.6.0-rc.3 | `cr.openfuyao.cn/openfuyao/hermes-router`                |
| cache-indexer                | 26.6.0-rc.3 | `cr.openfuyao.cn/openfuyao/cache-indexer`                |
| proxy-server                 | 26.6.0-rc.3 | `cr.openfuyao.cn/openfuyao/proxy-server`                 |
| elastic-scaler               | 26.6.0-rc.3 | `cr.openfuyao.cn/openfuyao/elastic-scaler`               |
| tidal                        | 26.6.0-rc.3 | `cr.openfuyao.cn/openfuyao/tidal`                        |
| resource-scaling-group       | 26.6.0-rc.3 | `cr.openfuyao.cn/openfuyao/resource-scaling-group`       |
| eagle-eye-hardware-monitor              | 26.6.0-rc.3 | `cr.openfuyao.cn/openfuyao/eagle-eye-hardware-monitor`              |
| eagle-eye-hardware-diagnosis            | 26.6.0-rc.3 | `cr.openfuyao.cn/openfuyao/eagle-eye-hardware-diagnosis`            |
| eagle-eye-network-performance-exporter  | 26.6.0-rc.3 | `cr.openfuyao.cn/openfuyao/eagle-eye-network-performance-exporter`  |


---

## 附录 C：cache-indexer 引擎发现（`InferNexService` 直管）

cache-indexer **0.22+** 仅从 ConfigMap `<InferNexService名>-cache-indexer-config` 的 `config.yaml` 读取 `discovery.labels`（不再使用 `SERVICE_DISCOVERY_LABEL_SELECTOR` env）。

**直管 PD**（无 `spec.sourceRef` 且 `spec.engine.prefill` 含有效 template）：


| 项                                  | 值                                                       |
| ---------------------------------- | ------------------------------------------------------- |
| 引擎 Pod `infernex.io/pdEngineGroup` | `<namespace>.<InferNexService名>`（`.` 分隔；label 值不可含 `/`） |
| CM `engineKey` / `engineValue`     | `infernex.io/pdEngineGroup` / 同上                        |
| CM `pdRoleValue`                   | `[prefill]`（decode 有 `pdEngineGroup` 但 **不** 被发现）       |
| `openfuyao.com/pdGroupID`          | 短 workload 名（Hermes 路由；与 cache-indexer 解耦）              |


**直管 aggregate**（无 `spec.sourceRef` 且无有效 `spec.engine.prefill`）：


| 项                                   | 值                                 |
| ----------------------------------- | --------------------------------- |
| 引擎 Pod `infernex.io/aggregateGroup` | `<namespace>.<InferNexService名>`  |
| CM `engineKey` / `engineValue`      | `infernex.io/aggregateGroup` / 同上 |
| CM `pdRoleValue`                    | `[aggregate]`                     |


`**spec.sourceRef`（KServe）**：


| 模式  | CM `engineKey` / `engineValue`                                | CM `pdRoleKey` / `pdRoleValue`                                                                                                                                                           |
| --- | ------------------------------------------------------------- | ---------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------- |
| PD  | `app.kubernetes.io/name` / `<LLMISVC名>`（`pdWorkloadIdentity`） | `app.kubernetes.io/component` / `[llminferenceservice-workload-prefill, llminferenceservice-workload-leader-prefill, llminferenceservice-workload-worker-prefill]`（全部 prefill；不含 decode） |
| 聚合  | `app.kubernetes.io/name` / `<LLMISVC名>`（`pdWorkloadIdentity`） | `app.kubernetes.io/component` / `[llminferenceservice-workload, llminferenceservice-workload-leader, llminferenceservice-workload-worker]`（Deployment 聚合 + LWS leader/worker）            |


发现范围限定在 cache-indexer Pod 所在 namespace（`POD_NAMESPACE`）；不同 namespace 下同名 LLMISVC 互不干扰。

---

## 附录 D：Hermes Router 模板契约（`router.template`）

启用 `spec.intelligentGatewayRouting.router` 时，InferNex-Bridge **Admission Webhook** 与 **Service reconcile** 共用下列约定（详见 `component-runtime-matrix.md` § Hermes Router）：


| 项        | 要求                                                          |
| -------- | ----------------------------------------------------------- |
| EPP 容器名  | `**main`**（固定；不可仅用 `epp` 或依赖 `containers[0]`）               |
| EPP 命名端口 | `**grpc**`，`containerPort > 0`（常见 `9002`）                   |
| 可选健康端口   | `grpc-health`（若声明，Bridge 会为 Service 增加第二端口）                 |
| Sidecar  | `tokenizer`、`prediction` 等任意名称与顺序；**不得**承载 `grpc` 作为 EPP 入口 |


**原因**：`EndpointPickerRef` 经 `<infsvc-name>-hermes-router` Service 的 `targetPort` 访问 Pod；若按列表首容器解析端口，tokenizer 在前时会把 `targetPort` 写成 `8000`，Envoy `ext_proc` 连接失败，对外请求常表现为 **HTTP 500 空体**。

**KServe `LLMInferenceService` 路径**：scheduler 模板由 KServe 调和；Bridge 附录 A 补丁保留 `main` 命名。直连 `InferNexService` 时用户须在 `router.template` 中显式满足上表。

---

## 附录 E：已验证规格场景（多机多卡）

基于近期合入 [openFuyao/InferNex master](https://gitcode.com/openFuyao/InferNex/tree/master) 的 InferNex-Bridge 代码，在下列双入口下完成 **8 种** TP/DP/LWS 规格场景的端到端验证（推理主流程可用）：

- **`LLMInferenceService`**（§1.1）：`infernex.io/runtime=true`，KServe 调和 engine/router，Bridge 调和增强组件
- **`InferNexService`**（§1.2）：无 `spec.sourceRef`，Bridge 调和 engine、Hermes 与增强组件

两种入口下 **规格矩阵一致**（下表仅列一次）；示例 YAML 分别位于 [`config/examples/llmisvc`](https://gitcode.com/openFuyao/InferNex/tree/master/component/InferNex-Bridge/config/examples/llmisvc) 与 [`config/examples/insvc`](https://gitcode.com/openFuyao/InferNex/tree/master/component/InferNex-Bridge/config/examples/insvc)，文件头部附有规格说明。

### E.1 聚合模式（Aggregate，3 种）


| # | 场景 | TP×DP | EP | 编排 | Pod / NPU 形态 | LLMISVC 示例 | InferNexService 示例 |
| - | -- | ----- | -- | -- | ------------ | ---------- | ------------------ |
| 1 | 单机单卡 | 1×1 | 否 | Deployment | 1 Pod / 1 NPU | [`llmisvc/aggregate/ag-01-…`](https://gitcode.com/openFuyao/InferNex/blob/master/component/InferNex-Bridge/config/examples/llmisvc/aggregate/ag-01-single-node-single-card.yaml) | [`insvc/aggregate/ag-01-…`](https://gitcode.com/openFuyao/InferNex/blob/master/component/InferNex-Bridge/config/examples/insvc/aggregate/ag-01-single-node-single-card.yaml) |
| 2 | 单机多卡 | 2×1 | 否 | Deployment | 1 Pod / 2 NPU | [`llmisvc/aggregate/ag-02-…`](https://gitcode.com/openFuyao/InferNex/blob/master/component/InferNex-Bridge/config/examples/llmisvc/aggregate/ag-02-single-node-multi-card.yaml) | [`insvc/aggregate/ag-02-…`](https://gitcode.com/openFuyao/InferNex/blob/master/component/InferNex-Bridge/config/examples/insvc/aggregate/ag-02-single-node-multi-card.yaml) |
| 3 | 跨机 MoE 多卡 | 2×2 | 是 | LeaderWorkerSet | 2 Pod / 各 2 NPU | [`llmisvc/aggregate/ag-03-…`](https://gitcode.com/openFuyao/InferNex/blob/master/component/InferNex-Bridge/config/examples/llmisvc/aggregate/ag-03-cross-node-moe-lws.yaml) | [`insvc/aggregate/ag-03-…`](https://gitcode.com/openFuyao/InferNex/blob/master/component/InferNex-Bridge/config/examples/insvc/aggregate/ag-03-cross-node-moe-lws.yaml) |


### E.2 PD 分离模式（Disaggregated，5 种）


| # | 场景 | 每角色 TP×DP | EP | 编排 | Pod / NPU 形态 | LLMISVC 示例 | InferNexService 示例 |
| - | -- | --------- | -- | -- | ------------ | ---------- | ------------------ |
| 1 | 单机单卡 | 1×1 | 否 | Deployment | P/D 各 1 Pod；同节点，共 2 NPU | [`llmisvc/disaggregated/pd-01-…`](https://gitcode.com/openFuyao/InferNex/blob/master/component/InferNex-Bridge/config/examples/llmisvc/disaggregated/pd-01-single-node-single-card.yaml) | [`insvc/disaggregated/pd-01-…`](https://gitcode.com/openFuyao/InferNex/blob/master/component/InferNex-Bridge/config/examples/insvc/disaggregated/pd-01-single-node-single-card.yaml) |
| 2 | 单机多卡 | 2×1 | 否 | Deployment | P/D 各 1 Pod×2 NPU；同节点，共 4 NPU | [`llmisvc/disaggregated/pd-02-…`](https://gitcode.com/openFuyao/InferNex/blob/master/component/InferNex-Bridge/config/examples/llmisvc/disaggregated/pd-02-single-node-multi-card.yaml) | [`insvc/disaggregated/pd-02-…`](https://gitcode.com/openFuyao/InferNex/blob/master/component/InferNex-Bridge/config/examples/insvc/disaggregated/pd-02-single-node-multi-card.yaml) |
| 3 | 跨机单卡 | 1×1 | 否 | Deployment | Prefill@节点 1 + Decode@节点 2；各 1 Pod / 1 NPU | [`llmisvc/disaggregated/pd-03-…`](https://gitcode.com/openFuyao/InferNex/blob/master/component/InferNex-Bridge/config/examples/llmisvc/disaggregated/pd-03-cross-node-single-card.yaml) | [`insvc/disaggregated/pd-03-…`](https://gitcode.com/openFuyao/InferNex/blob/master/component/InferNex-Bridge/config/examples/insvc/disaggregated/pd-03-cross-node-single-card.yaml) |
| 4 | 跨机 MoE 多卡（无 LWS） | 2×2 | 是 | Deployment | P/D 各 1 Pod×4 NPU；跨节点 | [`llmisvc/disaggregated/pd-04-…`](https://gitcode.com/openFuyao/InferNex/blob/master/component/InferNex-Bridge/config/examples/llmisvc/disaggregated/pd-04-cross-node-moe-deployment.yaml) | [`insvc/disaggregated/pd-04-…`](https://gitcode.com/openFuyao/InferNex/blob/master/component/InferNex-Bridge/config/examples/insvc/disaggregated/pd-04-cross-node-moe-deployment.yaml) |
| 5 | 跨机 MoE 多卡（LWS） | 2×2 | 是 | LeaderWorkerSet | P/D 各 1 组 LWS（2 Pod×2 NPU）；跨节点 | [`llmisvc/disaggregated/pd-05-…`](https://gitcode.com/openFuyao/InferNex/blob/master/component/InferNex-Bridge/config/examples/llmisvc/disaggregated/pd-05-cross-node-moe-lws.yaml) | [`insvc/disaggregated/pd-05-…`](https://gitcode.com/openFuyao/InferNex/blob/master/component/InferNex-Bridge/config/examples/insvc/disaggregated/pd-05-cross-node-moe-lws.yaml) |


### E.3 已知限制（cache-indexer / 多 DP）

**多 DP** 场景（尤其 **LWS worker Pod**）下，cache-indexer 连接引擎 **worker** 端口时可能出现失败（日志可见报错）。**不影响推理主流程**，但 **KV cache 命中率可能偏低**。该现象在 **`LLMInferenceService` 与 `InferNexService` 双入口**下均可复现。修复方案仍在讨论中；排查时可对照附录 C 的 `discovery.labels` 与引擎 Pod 端口是否一致。

**不在上表范围内**的 TP/DP/节点组合视为未验证规格；行为以现场配置与上游 KServe / vLLM-Ascend 为准。