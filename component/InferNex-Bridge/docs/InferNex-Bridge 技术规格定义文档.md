# InferNex-Bridge 技术规格定义文档

## §0 文档性质

本文件为 InferNex-Bridge 的**技术规格与责任边界契约**。设计依据见提案 [OFEP-0040-InferNex 接入 KServe 适配层](https://gitcode.com/openFuyao/ofep/blob/main/ofeps/sig-ai-inference/0040-ofep-Infernex%E6%8E%A5%E5%85%A5kserve%E9%80%82%E9%85%8D%E5%B1%82.md)。

**阅读顺序**：先 **§1 环境前提**（按入口读 §1.1 或 §1.2）→ §2 架构 → 其余章节。安装步骤与部署示例见用户手册；Webhook 补丁明细与镜像版本见**附录**。

---

## §1 环境前提

| 部署入口 | 详见 |
| --- | --- |
| **`LLMInferenceService`**（KServe 兼容） | **§1.1** |
| **`InferNexService`** | **§1.2** |

下列基础设施 **由用户/集群安装维护**；InferNex-Bridge **不负责**，除非下文另有说明。

### 1.1 `LLMInferenceService` 入口（KServe LLMIsvc）

InferNex-Bridge **仅**负责增强组件与 `LLMInferenceServiceConfig` 补丁（§5、附录 A）；**engine、Hermes Router、网关**由 **KServe** 调和。

前置条件以 KServe 官方文档为准：`https://kserve.github.io/website/docs/0.17/install/llmisvc-install#prerequisites`。

本规格仅在 **KServe 0.17.0** 且满足上述文档列出的前置条件时生效，主要包括（按官方文档列举）：

- cert-manager
- Gateway API CRDs and Extension CRDs
- Envoy Gateway
- Envoy AI Gateway
- Gateway API resources（GatewayClass、Gateway）
- LWS Operator（LeaderWorkerSet）
- External Load Balancer（for local clusters）

**`LLMInferenceServiceConfig` 命名空间（必遵）**

- KServe 预设模板（如 `kserve-config-llm-template`）须安装在 **`kserve`** 命名空间；`baseRefs` 默认从此解析。
- Bridge mutating webhook 在 **`kserve`** 与 **LLM 所在命名空间**补丁附录 A 名单内 Config；未装于 `kserve` 则无法补丁，可能导致兼容异常。
- scheduler、pipeline-parallel 等名单外 Config 由用户/KServe 侧负责。

**InferNex-Bridge 额外前提**：已安装 controller 与 Webhook；Chart 默认 `InferNexServiceConfig` 模板（增强组件）；启用 Eagle-Eye 时需 NATS / kube-prometheus-stack。

### 1.2 `InferNexService` 入口

不经过 KServe LLMIsvc，**§1.1 中 LWS、Envoy AI Gateway 等非必需**（除非同时使用 `LLMInferenceService`）。

- **InferNex-Bridge**：已安装；`InferNexServiceConfig` 在 Bridge 模板命名空间（§2.3）。
- **Envoy Gateway / Gateway API / GIE CRD**：仅在启用 IGR（托管 Gateway/HTTPRoute/InferencePool）时需要。
- **NPU / Ascend**：engine 节点可用。
- **NATS / kube-prometheus-stack**：仅在启用 Eagle-Eye 时需要。

**PD-Orchestrator**：启用时 Chart 已 bundled 相关 CRD 与 controller，由 InferNex-Bridge reconcile，**无需**用户另装。

---

## §2 架构与双入口

| 入口 | 触发条件 | 推理 / Router | 增强组件 |
| --- | --- | --- | --- |
| **`LLMInferenceService`** | `infernex.io/runtime=true` | **KServe** | **InferNex-Bridge** |
| **`InferNexService`** | 无 `spec.sourceRef` | **InferNex-Bridge** | **InferNex-Bridge** |

### 2.1 `LLMInferenceService` 入口

带标签的 `LLMInferenceService` 会触发 InferNex-Bridge **自动创建同名** `InferNexService`（`spec.sourceRef` 指向该 LLM）。LLM 删除或去标签 → Bridge **删除**该 `InferNexService` 及增强组件。

- **勿**手工改该 `InferNexService` 的 `spec.engine` / router（Bridge 不 reconcile engine/router）。
- **Engine / Router**：`LLMInferenceService.baseRefs` → **LLMInferenceServiceConfig**，**KServe** 调和。
- **增强组件**：上述 `InferNexService` reconcile；配置来自其 `baseRefs` → **InferNexServiceConfig**，或 Chart 默认模板 `infernex-default-*`。
- `status` 中 engine/router Ready 标注 **managed by linked LLMInferenceService**，不作为 Bridge 整体 Ready 条件。

### 2.2 `InferNexService` 入口

用户直接创建 `InferNexService`（可无 `sourceRef`）。Bridge 负责 engine、Hermes、增强组件及可选 IGR 全生命周期。

### 2.3 `baseRefs` 与 Config 命名空间

| CR | `baseRefs` 引用 | 命名空间 |
| --- | --- | --- |
| `InferNexService` | **InferNexServiceConfig** | Bridge 模板 NS（`INFERNEX_TEMPLATE_NAMESPACE` / release NS） |
| `LLMInferenceService` | **LLMInferenceServiceConfig** | 预设须在 **`kserve`**（§1.1） |

两套 Config **不可混用**。

---

## §3 组件归属

| 组件 | 谁 reconcile | 说明 |
| --- | --- | --- |
| vLLM-Ascend | LLM 入口：**KServe**；`InferNexService` 入口：**Bridge** | 镜像由 Config / CR 提供，不在 Bridge embedded assets |
| Hermes-Router | 同上 | 同上 |
| Proxy-Server、Cache-Indexer、Mooncake、PD-Orchestrator | **Bridge** | 增强组件；PD-Orchestrator 含 bundled CRD |
| Eagle-Eye | **Bridge**（DaemonSet） | 需 NATS、Prometheus 等前提 |
| Envoy Gateway 控制器 | **用户** | Bridge 不管理 |
| IGR（Gateway / HTTPRoute / InferencePool） | LLM 入口：**KServe**；`InferNexService` 入口且启用 IGR：**Bridge** | Bridge 托管 IGR 需无 `sourceRef` 且 `router.enabled=true` |

Chart 默认模板启用 cache-indexer、mooncake、pdOrchestrator、Eagle-Eye；IGR router 默认 disabled。

**Admission**：无 `sourceRef` 的 `InferNexService` 经 validating webhook；`sourceRef` 指向 LLM 的自动创建者 **跳过**校验。

---

## §4 副本与扩缩（仅推理 engine）

增强组件与 Hermes（`InferNexService` 入口）副本由 Bridge **声明式**管理，不支持仅靠外部 patch。

| 入口 | reconcile 方 | 省略 `replicas` | 填写 `replicas` |
| --- | --- | --- | --- |
| **`LLMInferenceService`** | **KServe** | 首次默认 1；之后可能保留外部 patch（KServe `PreserveDeploymentReplicas`，Bridge **不保证**） | KServe 按 CR 收敛 |
| **`InferNexService`** | **Bridge** | 首次默认 1；之后 **不覆盖**集群副本，可供 ElasticScaler 等 patch | Bridge 每次写回 Deployment |

「省略」= YAML 不写该字段（非 `0`）。`no-replicas` 类示例指 **engine** 省略 replicas；Router 仍可写 `replicas: 1`。任一层 Config 写了 `engine.*.replicas` 即视为已声明。

---

## §5 Admission 行为摘要

可通过 `ENABLE_WEBHOOKS=false` 关闭。

**LLM Mutating Webhook**（`infernex.io/runtime=true`）：**不修改** LLM 对象；幂等地 patch **`kserve` + LLM 所在 NS** 内附录 A 名单 Config。`spec.model.uri` 等校验归 **KServe**，Bridge 无 LLM validating webhook。

**InferNexService Validating Webhook**：仅 **无** `sourceRef`（或非 LLM 的 sourceRef）时校验；LLM 联动自动创建者跳过。

---

## §6 验证范围与免责声明

InferNex-Bridge **仅**对 **§1 前提**下的行为给约束与问题归属；其中 `LLMInferenceService` 入口的前置条件以 KServe 0.17 官方文档为准（见 §1.1 链接）。若 KServe 版本不为 0.17.0、未满足官方 prerequisite、网关/CRD 组合不同、用户自行改 Chart/镜像、或在用户手册示例范围外使用，均属于 **未经测试范围**，风险由使用方承担。默认镜像与 engine/Router 验证组合见附录 B。

---

## 附录 A：Webhook 补丁明细

**名单内 Config（6 个）**：`kserve-config-llm-template`、`kserve-config-llm-worker-data-parallel`、`kserve-config-llm-decode-template`、`kserve-config-llm-decode-worker-data-parallel`、`kserve-config-llm-prefill-template`、`kserve-config-llm-prefill-worker-data-parallel`。

**补丁内容**：（1）清空 `spec.template.initContainers`（移除 LLM-D decode init）；（2）去掉各 Pod 路径 `securityContext.capabilities.drop` 中的 `ALL`。

**不在名单内**：`*-pipeline-parallel`、`kserve-config-llm-scheduler` 等 → Bridge 不补丁。

**恢复 LLM-D**：须在 LLM 或 Config 片段中**显式补回** `initContainers`，勿仅覆盖回原始 Config 文件。

---

## 附录 B：默认镜像版本

以 Chart release（`internal/assets` + chart 模板）为准。

### B.1 Bridge embedded 组件

| 组件 | 版本/标签 | 镜像 |
| --- | --- | --- |
| proxy-server | 0.22.2 | `cr.openfuyao.cn/openfuyao/proxy-server` |
| cache-indexer | 0.21.1 | `cr.openfuyao.cn/openfuyao/cache-indexer` |
| mooncake-metadata | 7-alpine | `docker.io/library/redis` |
| elastic-scaler | 0.21.1 | `cr.openfuyao.cn/openfuyao/elastic-scaler` |
| tidal | latest* | `cr.openfuyao.cn/openfuyao/tidal` |
| resource-scaling-group | 0.21.0 | `cr.openfuyao.cn/openfuyao/resource-scaling-group` |
| eagle-eye-hardware-monitor | 0.22.0 | `cr.openfuyao.cn/openfuyao/eagle-eye-hardware-monitor` |
| eagle-eye-hardware-diagnosis | 0.22.0 | `cr.openfuyao.cn/openfuyao/eagle-eye-hardware-diagnosis` |

\* tidal 暂用 `latest`（补丁更新中），后续 release 将固定版本。

### B.2 平台模板与其它

- **mooncake-master**：`hub.oepkgs.net/openfuyao/ascend/vllm-ascend:v0.13.0` 内运行 `mooncake_master`（非独立镜像）。
- **engine / Hermes（验证组合）**：`quay.io/ascend/vllm-ascend:v0.13.0` + `cr.openfuyao.cn/openfuyao/hermes-router:0.22.0`（两种入口、aggregate/pd 均同）。
