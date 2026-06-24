# InferNex-Bridge 技术规格说明文档

## 0 文档性质

本文件为 InferNex-Bridge 的**技术规格与责任边界契约**。设计依据见提案 [OFEP-0040-InferNex 接入 KServe 适配层](https://gitcode.com/openFuyao/ofep/blob/main/ofeps/sig-ai-inference/0040-ofep-Infernex%E6%8E%A5%E5%85%A5kserve%E9%80%82%E9%85%8D%E5%B1%82.md)。

---

## 1 环境前提


| 部署入口                             | 详见       |
| -------------------------------- | -------- |
| `LLMInferenceService`（KServe 兼容） | 1.1 |
| `InferNexService`                | 1.2 |


下列基础设施由用户/集群安装维护；InferNex-Bridge 不负责，除非下文另有说明。

### 1.1 `LLMInferenceService` 入口（KServe）

InferNex-Bridge 仅负责增强组件与 `LLMInferenceServiceConfig` 补丁（§4）；engine、Hermes Router、网关由 KServe reconcile（创建并持续对齐）。`spec.model.uri` 等 LLM 字段校验归 KServe。

依赖 KServe 0.17.0 至 0.19.0（LLMInferenceService 模式）；其它 KServe 版本不在本规格保证范围内。KServe 侧安装及集群环境前提见 [LLMInferenceService Prerequisites（0.17）](https://kserve.github.io/website/docs/0.17/install/llmisvc-install#prerequisites)（0.18 / 0.19 与 0.17 一致，替换文档版本号即可）。

**LLMInferenceServiceConfig 命名空间（必须遵循）**

- KServe 预设模板（如 `kserve-config-llm-template`）须安装在 `kserve` 命名空间；`baseRefs` 默认从此解析。
- Mutating Webhook 在 `kserve` 与 LLM 所在命名空间 patch §4.2 所列 7 个 Config；预设未装于 `kserve` 则无法补丁，可能导致兼容异常。
- scheduler、router 等不在 Webhook 目标名单内的 Config 由用户/KServe 侧负责。

InferNex-Bridge 额外前提：已安装 controller 与 Webhook；Chart 默认 `InferNexServiceConfig` 模板（增强组件）；启用 Eagle-Eye 时需 NATS / kube-prometheus-stack。

### 1.2 `InferNexService` 入口

不经过 KServe LLMInferenceService，1.1 中 KServe 前置项非必需（除非同时使用 `LLMInferenceService`）。


| 依赖项                                                    | 说明                                                         |
| ------------------------------------------------------ | ---------------------------------------------------------- |
| InferNex-Bridge                                    | 已安装；`InferNexServiceConfig` 在 InferNex-Bridge 模板命名空间（2.3） |
| Gateway API + GIE CRD、Envoy Gateway + GatewayClass | 仅当需要对外暴露推理入口（启用 IGR）时需要；默认不启用 IGR 则不保证集群外经 Gateway 访问 |
| NATS / kube-prometheus-stack                       | 仅启用 Eagle-Eye 时需要                                          |


---

## 2 架构与双入口


| 入口                    | 触发条件                       | 推理 / Router         | 增强组件                |
| --------------------- | -------------------------- | ------------------- | ------------------- |
| `LLMInferenceService` | `infernex.io/runtime=true` | KServe          | InferNex-Bridge |
| `InferNexService`     | 无 `spec.sourceRef`         | InferNex-Bridge | InferNex-Bridge |


### 2.1 `LLMInferenceService` 入口

带标签的 `LLMInferenceService` 会触发 InferNex-Bridge 自动创建同名 `InferNexService`（`spec.sourceRef` 指向该 LLM）。LLM 删除或去标签 → InferNex-Bridge 删除该 `InferNexService` 及增强组件。

- 勿手工改该 `InferNexService` 的 `spec.engine` / router（InferNex-Bridge 不 reconcile engine/router）。
- Engine / Router：`LLMInferenceService.baseRefs` → LLMInferenceServiceConfig，由 KServe reconcile。
- 增强组件：上述 `InferNexService` 由 InferNex-Bridge reconcile；配置来自其 `baseRefs` → InferNexServiceConfig，或 Chart 默认模板。
- `status` 中 engine/router Ready 标注 managed by linked LLMInferenceService，不作为 InferNex-Bridge 整体 Ready 条件。

### 2.2 `InferNexService` 入口

用户直接创建 `InferNexService`（可无 `sourceRef`）。InferNex-Bridge 负责 engine、Hermes、增强组件及可选 IGR 全生命周期。

默认不启用 IGR（Chart 默认模板 `router.enabled=false`），仅部署集群内推理引擎与增强组件，**不保证**集群外客户端经 Gateway → Hermes Router → Engine 的访问链路。若需对外入口，须在 CR 或 `InferNexServiceConfig` 中启用 IGR（`router.enabled=true`）；Gateway、HTTPRoute、InferencePool 与 Router 模板配置见用户手册。

### 2.3 `baseRefs` 与 Config 命名空间


| CR                    | `baseRefs` 引用                 | 命名空间                                                              |
| --------------------- | ----------------------------- | ----------------------------------------------------------------- |
| `InferNexService`     | InferNexServiceConfig     | InferNex-Bridge 模板 NS（`INFERNEX_TEMPLATE_NAMESPACE` / release NS） |
| `LLMInferenceService` | LLMInferenceServiceConfig | 预设须在 `kserve`（1.1）                                               |


两套 Config 不可混用。

---

## 3 组件归属（KServe 适配边界）

InferNex-Bridge 定位为 **KServe 适配层**：在 `LLMInferenceService` 入口（§2.1）下，不替代 KServe 编排推理 engine、Hermes Router 与 IGR；通过 Webhook（§4）兼容 KServe 预设 Config，并随关联 `InferNexService` **补齐** InferNex 增强组件。下表以 LLM 入口描述责任切分；`InferNexService` 直连入口（§2.2）不由 KServe 编排，不在此展开。


| 组件 | LLM 入口（`infernex.io/runtime=true`） | Bridge 适配说明 |
| --- | --- | --- |
| vLLM-Ascend | KServe 编排 | Bridge 不参与；Workload 来自 `LLMInferenceService` / `LLMInferenceServiceConfig` |
| Hermes-Router | KServe 编排 | Bridge 不参与 |
| Proxy-Server、Cache-Indexer、Mooncake、PD-Orchestrator | Bridge 补齐 | InferNex 增强组件；随关联 `InferNexService` 创建/删除 |
| Eagle-Eye | Bridge 补齐（可选） | 需 NATS、Prometheus 等前提 |
| Envoy Gateway 控制器 | 用户 | Bridge 不管理 |
| IGR（Gateway / HTTPRoute / InferencePool） | KServe 编排 | Bridge 不参与 |


Chart 默认 `InferNexServiceConfig` 模板预置上述增强组件开关；IGR 仍由 KServe 侧配置，Bridge 默认模板不启用对外路由。Config 兼容补丁与 Validating 规则见 §4。

---

## 4 Admission Webhook

### 4.1 LLM Mutating Webhook

| 项 | 说明 |
| --- | --- |
| 触发条件 | `LLMInferenceService` 带标签 `infernex.io/runtime=true` |
| 修改对象 | **不修改** LLM 本身；在 `kserve` 与 LLM 所在命名空间 patch 下列 Config |
| 校验边界 | `spec.model.uri` 等由 KServe 负责；InferNex-Bridge **无** LLM Validating Webhook |

### 4.2 目标 Config 与补丁内容

Webhook 目标 Config（共 7 个）：

- `kserve-config-llm-template`
- `kserve-config-llm-worker-data-parallel`
- `kserve-config-llm-decode-template`
- `kserve-config-llm-decode-worker-data-parallel`
- `kserve-config-llm-prefill-template`
- `kserve-config-llm-prefill-worker-data-parallel`
- `kserve-config-llm-scheduler`

**Workload 类 Config（前 6 个，不含 scheduler）**

- 清空 `spec.template.initContainers`
- 移除 `spec.template` / `spec.prefill.template` / `spec.worker` / `spec.prefill.worker` 路径上 `capabilities.drop` 中的 `ALL`

**`kserve-config-llm-scheduler`（仅 `spec.router.scheduler.template`）**

- **保留**：`tokenizer` 容器骨架；可写卷 `tokenizer-tmp` 挂载至 `/tmp`（供 `readOnlyRootFilesystem` 下 torch 使用；Hermes Chart 默认无此项）
- **移除**：llm-d 相关探针、`ports`、`env` 等；`tokenizer-uds` 卷；preset emptyDir `tokenizer-cache`（LLMISVC 侧可用 hostPath `tokenizer-cache` 覆盖）；`main.command`；`main` 容器上的 `tokenizer-uds` 挂载
- **不修改**：`spec.template`；不执行 initContainers 清空；不修改 scheduler 模板上的 `capabilities.drop: ALL`

**不在目标名单内**

- `kserve-config-llm-router-route`（HTTPRoute-only，通常不产生变更）

### 4.3 影响与使用注意

| 影响面 | 说明 |
| --- | --- |
| 与 KServe 默认 LLM-D 预设的差异 | decode 路径不再有 llm-d `initContainers`；scheduler 不再有 llm-d tokenizer sidecar 配置。若仍需要 LLM-D，须在 `LLMInferenceService` 或 patch 型 `LLMInferenceServiceConfig` 中**显式补回**相应字段 |
| 安全上下文 | Workload 模板移除 `drop: ALL`，以便 Ascend / Hermes 运行所需 capability |
| Hermes scheduler | 补丁保留 `tokenizer-tmp`；LLMISVC 侧宜显式声明 `tokenizer-tmp` 与 `tokenizer-cache`（与 Chart 一致） |
| 命名空间 | KServe 预设 Config 须在 `kserve` NS（见 1.1），否则 Webhook 无法 patch |
| 恢复 LLM-D | 不能仅覆盖回 KServe 原始 Config YAML；须在 LLMISVC 或 patch 型 `LLMInferenceServiceConfig` 中显式补回 decode `initContainers`、scheduler tokenizer 的 llm-d 探针/ports/env/volumeMounts、`tokenizer-*` 卷，以及按需补回 `securityContext.capabilities.drop` |

### 4.4 幂等与升级

- 每个 Config 首次补丁后写入注解 `infernex.io/llm-inference-service-config-mutated=infernex`；已带该注解的 Config **不会**再次执行补丁
- 升级 Bridge 后若需重新 patch（例如在增加 scheduler tokenizer 处理逻辑之前已变异过的集群）：删除该注解，再 create/update 带 `infernex.io/runtime=true` 的 `LLMInferenceService`，或替换 Config 后重新触发

### 4.5 InferNexService Validating Webhook

**跳过校验**

- `spec.sourceRef` 指向 `LLMInferenceService` 的自动关联对象（KServe 链路）
- 处于 Terminating 的 `InferNexService`（避免删除 finalizer 时因模板已删而卡住）

**直连入口（无 LLM `sourceRef`）校验项**

- 可选组件（cache-indexer、Mooncake、PD-Orchestrator 子组件、Eagle-Eye 等）若出现在 spec 中，`enabled` 须显式设为 `true` 或 `false`
- merge `baseRefs` 与平台默认模板后的 effective spec：`spec.engine` 须完整（aggregate/decode 写 `template`，PD 写 `prefill.template`）；容器 `image` 必填
- `groupSize==1`（由 `dataParallelSize` / `dataParallelSizeLocal` 计算）时禁止设置有效 `worker` 模板
- 启用 IGR（`router.enabled=true`）时：Gateway / HTTPRoute / InferencePool 的 `ref` 与 `spec` **互斥**；须通过 merge 后的 effective spec 校验

**Hermes Router 模板契约**（启用 IGR 且 `router.enabled=true` 时）

Router Pod 模板须包含名为 `main` 的 Hermes EPP（Endpoint Picker）容器，且该容器声明命名端口 `grpc`（`containerPort > 0`）。其它 sidecar（tokenizer、prediction 等）名称与顺序不限。Bridge 据此解析 Service `targetPort`。

---

## 5 已验证规格场景（多机多卡）

基于近期合入 [openFuyao/InferNex master](https://gitcode.com/openFuyao/InferNex/tree/master) 的 InferNex-Bridge 代码，在下列双入口下完成 8 种 TP/DP/LWS 规格场景的端到端验证（推理主流程可用）：

- `LLMInferenceService`（§1.1）：`infernex.io/runtime=true`，KServe reconcile engine/router，Bridge reconcile 增强组件
- `InferNexService`（§1.2）：无 `spec.sourceRef`，Bridge reconcile engine、Hermes 与增强组件

两种入口下规格矩阵一致（下表各列一次）。对应示例 YAML 位于 [`config/examples/llmisvc`](https://gitcode.com/openFuyao/InferNex/tree/master/component/InferNex-Bridge/config/examples/llmisvc) 与 [`config/examples/insvc`](https://gitcode.com/openFuyao/InferNex/tree/master/component/InferNex-Bridge/config/examples/insvc)，文件头部附有规格说明。

### 5.1 聚合模式（Aggregate，3 种）


| # | 场景 | TP×DP | EP | 编排 | Pod / NPU 形态 |
| - | -- | ----- | -- | -- | ------------ |
| 1 | 单机单卡 | 1×1 | 否 | Deployment | 1 Pod / 1 NPU |
| 2 | 单机多卡 | 2×1 | 否 | Deployment | 1 Pod / 2 NPU |
| 3 | 跨机 MoE 多卡 | 2×2 | 是 | LeaderWorkerSet | 2 Pod / 各 2 NPU |


### 5.2 PD 分离模式（Disaggregated，5 种）


| # | 场景 | 每角色 TP×DP | EP | 编排 | Pod / NPU 形态 |
| - | -- | --------- | -- | -- | ------------ |
| 1 | 单机单卡 | 1×1 | 否 | Deployment | P/D 各 1 Pod；同节点，共 2 NPU |
| 2 | 单机多卡 | 2×1 | 否 | Deployment | P/D 各 1 Pod×2 NPU；同节点，共 4 NPU |
| 3 | 跨机单卡 | 1×1 | 否 | Deployment | Prefill@节点 1 + Decode@节点 2；各 1 Pod / 1 NPU |
| 4 | 跨机 MoE 多卡（无 LWS） | 2×2 | 是 | Deployment | P/D 各 1 Pod×4 NPU；跨节点 |
| 5 | 跨机 MoE 多卡（LWS） | 2×2 | 是 | LeaderWorkerSet | P/D 各 1 组 LWS（2 Pod×2 NPU）；跨节点 |

不在上表矩阵范围内的 TP/DP/节点组合视为未验证规格；行为以现场配置与上游 KServe / vLLM-Ascend 为准。

---

## 6 适用范围与边界说明

本规格描述 InferNex-Bridge 在 §1 环境前提满足时的对外交互契约（资源归属、Admission 行为、默认模板与组件 reconcile 边界）。若使用环境偏离这些前提（例如：KServe 版本不在 0.17.0–0.19.0 范围内、未满足网关前提、用户侧改动 Chart/镜像、或在用户手册示例范围外组合使用），实际行为可能与本规格不一致，需要按现场配置与上游组件行为进行排查与验证。默认镜像见附录 A；已验证 TP/DP 规格场景见 §5。

---

## 附录 A：默认镜像版本

以 Chart release（`internal/assets` + chart 模板）为准。master 分支内置 openfuyao 组件镜像（含 Eagle-Eye）对齐 26.6.0-rc.3 线。vLLM-Ascend、Mooncake metadata 等引擎/基础镜像版本见下表。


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

