# InferNex-Bridge 技术规格定义文档

本文件为 InferNex-Bridge 的技术规格说明，设计依据见提案 [OFEP-0040：InferNex 接入 KServe 适配层](https://gitcode.com/openFuyao/ofep/blob/main/ofeps/sig-ai-inference/0040-ofep-Infernex%E6%8E%A5%E5%85%A5kserve%E9%80%82%E9%85%8D%E5%B1%82.md)。

---

## 1. 入口与触发

InferNex-Bridge为用户提供了两种接口部署InferNex，分别是 KServe 侧的 `LLMInferenceService` 和 InferNex-Bridge 侧的 `InferNexService`。


**`LLMInferenceService` 兼容入口**

- **触发条件**：用户创建或更新 `LLMInferenceService`，且其 `metadata.labels` 包含 **`infernex.io/runtime: "true"`**。未带该标签的 `LLMInferenceService` 不进入 InferNex 校验与变更链路。
- **职责划分**：KServe 负责推理引擎与 Router 的编排；InferNex-Bridge 对增强组件按需创建/更新/清理，并与工作负载身份（名称、命名空间、标签）对齐以便发现。
- 本规格中 **`LLMInferenceService` / `LLMInferenceServiceConfig` 兼容入口**依赖 **KServe 0.17.0**（含对应 API 与行为）；其它 KServe 版本不在本规格保证范围内。

**`InferNexService` 入口**

- **触发条件**：用户创建 `InferNexService`（可引用 `InferNexServiceConfig` / 默认模板）。
- **职责划分**：InferNex-Bridge 负责增强组件全生命周期；推理与路由仍由用户在 KServe 侧声明时，通过 `sourceRef` 等与 KServe 对象对齐。


KServe 路径下，推理引擎与路由面由 `LLMInferenceService` 及其配置模板驱动；增强类工作负载由 InferNex-Bridge 按 `InferNexService` / `InferNexServiceConfig` 调和。另可存在由 `InferNexService` 承担 InferNex 完整部署，与前者互斥、由部署模式选定。网关、网格、节点驱动与 NPU 等为集群既有前提，InferNex-Bridge 与 Kserve 侧不负责生命周期管理。

---

## 2. 组件能力与拉起侧

入口与归纳见 §1。下表用于明确 **当前支持范围** 与 **责任边界**（谁负责拉起/调和、谁负责运行时保障）。

| 组件名称 | 拉起侧 | 支持范围与责任边界 |
|----------|--------|----------|
| vLLM-Ascend（推理引擎） | **KServe**（`LLMInferenceService` / 配置模板）或 **InferNex 原生**（`InferNexService`，二选一，由部署模式决定） | LLMInferenceService 路径的推理工作负载由 **KServe** 负责调和与运行时保障；InferNex-Bridge 仅在该路径下管理增强组件与状态汇总。InferNexService 直推路径下，推理工作负载为 `<name>-engine-*`，由 **InferNex-Bridge** 调和。 |
| Hermes-Router | **KServe**（`LLMInferenceService` / 配置模板）或 **InferNex 原生**（`InferNexService`，二选一，由部署模式决定） | LLMInferenceService 路径的 router 工作负载由 **KServe** 负责；InferNexService 直推路径的 `<name>-hermes-router` 由 **InferNex-Bridge** 调和。 |
| Proxy-Server（PD） | **InferNex-Bridge** | 属于增强组件，由 InferNex-Bridge 在 PD 模式下按需创建/更新/清理。 |
| Cache-Indexer | **InferNex-Bridge** | 属于增强组件，由 InferNex-Bridge 负责全生命周期与服务发现配置。 |
| Mooncake Master / Metadata（Redis） | **InferNex-Bridge** | 属于增强组件，由 InferNex-Bridge 负责全生命周期；其依赖的外部存储/网络可用性由集群与用户环境保障。 |
| PD-Orchestrator（ElasticScaler / Tidal / RSG） | **InferNex-Bridge** | 由 InferNex-Bridge 负责部署与配置；推理副本扩缩的「声明式/外部接管」规则见 **§2.1**。 |
| Eagle-Eye（Hardware Monitor / Diagnosis） | **InferNex-Bridge** | 由 InferNex-Bridge 负责部署与清理；若启用该组件，需用户/环境预先提供其依赖（如 NATS、kube-prometheus-stack、节点侧 hostPath/权限等）。 |
| Envoy Gateway | **用户手动安装 Envoy Gateway 控制器与 GatewayClass** | InferNex-Bridge **不**管理网关控制器生命周期；直推 InferNexService 且启用 IGR 时，InferNex-Bridge 可托管/自动生成 Gateway/HTTPRoute/InferencePool 等路由资源；LLMInferenceService 路径下网关与路由以 **KServe 侧配置与行为**为准。 |

---

### 2.1 推理工作负载副本与扩缩

下表仅针对 **推理后端**（aggregate / prefill / decode 的 Deployment 或 KServe 等价工作负载）。

说明（以代码行为为准）：

- 当推理工作负载的 `replicas` 在合并后的 spec 中保持为「未声明」（字段省略/为 `null`）时，控制器会在首次创建时默认副本为 1；后续调和不会持续强制写回 `spec.replicas`，因此允许外部扩缩组件（如 ElasticScaler/HPA）对该 Deployment 执行扩缩。
- 增强组件（cache-indexer、proxy-server、mooncake、PD-Orchestrator 等）由 InferNex-Bridge 负责其期望副本，默认会被调和为 `replicas=1`（除非在 spec 中显式声明副本），因此不属于“仅靠外部 patch Deployment 扩缩”的支持范围。

推荐做法（按入口区分，作为支持范围约束）：

- **LLMInferenceService 路径**：推理工作负载由 KServe 调和。若希望使用外部扩缩（包括由 InferNex-Bridge 部署的 PD-Orchestrator/ElasticScaler 对推理 Deployment 执行扩缩），建议在 `LLMInferenceService` 及其参与合并的配置中保持 `replicas` 为「未声明」（字段省略/为 `null`），避免声明式副本与外部扩缩相互覆盖；如显式声明 `replicas`，则以 KServe 调和结果为准。
- **InferNexService 直推路径**：若希望使用外部扩缩（包括 PD-Orchestrator/ElasticScaler）接管 engine 副本，需在 `spec.engine.*.replicas` 维持为「未声明」（字段省略/为 `null`）；一旦在任一层（用户 CR 或 baseRefs 模板）写了 `replicas`，InferNex-Bridge 将按该值持续收敛到 Deployment。

| 部署入口 | 推理工作负载由谁 reconcile | 不填 `replicas`（merge 后仍为「未声明」） | 填写了 `replicas` |
|----------|---------------------------|----------------------------------------|-------------------|
| **llmisvc**（`infernex.io/runtime=true`） | **KServe** | `LLMInferenceService` 与参与 merge 的 `LLMInferenceServiceConfig` **均不写** `spec.replicas` / `spec.prefill.replicas` 时：首次默认 1，之后可由 KServe `PreserveDeploymentReplicas` 保留外部对推理 Deployment 的 patch（如 HPA）。扩缩推荐改 **llmisvc** 上的 `spec.replicas` / `spec.prefill.replicas`，由 KServe 调和。 | KServe 按合并后的 CR 收敛副本；**不能**指望长期只靠外部 patch 推理 Deployment 而不改 llmisvc。 |
| **InferNexService 直推**（无 `sourceRef`） | **InferNex-Bridge**（`<name>-engine-*`） | `InferNexService` 与 merge 进来的 `InferNexServiceConfig` 在 **`spec.engine.*` 均不写 `replicas`** 时：首次创建 engine Deployment 默认 **1**，之后 reconcile **不覆盖** 集群上已有副本，外部扩缩组件（如 ElasticScaler）可 patch 该 Deployment。 | merge 后 `replicas` 非空：Bridge 每次 reconcile 按该值写回 Deployment，**不支持**仅靠外部 patch 扩缩；要改副本须改 CR（或去掉 `replicas` 字段以重新交给外部）。 |

说明：

- 「不填」指 YAML 中省略 `replicas` 字段（API 中为 `null`），不是写 `0`。
- **任一层** Config/模板若写了 `engine.*.replicas`，merge 后即视为已声明，行为与「用户填写」相同。
- llmisvc 路径下 PD 模式仍以 KServe 对 prefill/decode 工作负载的 spec 为准；InferNexService 直推 PD 下 prefill/decode 各自遵循上表（`engine.pd.prefill` / `engine.pd.decode`）。

---

## 3. 关键约束

### 3.1 `LLMInferenceService` 必须使用 InferNex 运行时标签

走 InferNex 兼容链路时，`LLMInferenceService` **必须**设置：

| 键 | 值 |
|----|-----|
| `infernex.io/runtime` | `true` |

带该标签时，校验 Webhook 要求 **`spec.model.uri` 非空**；Mutating Webhook 才会对集群内已安装的 `LLMInferenceServiceConfig` 执行 §3.2 的补丁。

### 3.2 Mutating Webhook 对 `LLMInferenceServiceConfig` 的两类修改

在 **`infernex.io/runtime=true`** 的 `LLMInferenceService` 创建/更新时，Mutating Webhook 会在 **`LLMInferenceService` 所在命名空间**以及（若不同）**`kserve` 命名空间**中，按名称查找下表所列的 `LLMInferenceServiceConfig`；若对象不存在则跳过，若 `metadata.annotations[infernex.io/llm-inference-service-config-mutated]` 已为 `infernex` 则跳过，否则写入该注解并执行补丁。

**（1）主工作负载模板上的 initContainers（decode / aggregate 侧 LLM-D Sidecar）**

- 仅对配置对象中的 **`spec.template.initContainers`**：**整体替换为空列表**（`[]`），用于移除 KServe 默认模板里挂在**主 Pod 模板**上的 LLM-D decode 相关 init Sidecar。
- **`spec.prefill.template`、`spec.router.scheduler.template`、`spec.worker`、`spec.prefill.worker`** 等路径上的 **`initContainers` 列表不做清空**，仅做 §3.2（2）的安全上下文处理。

**（2）securityContext：去掉 `capabilities.drop` 中的 `ALL`**

对下列 **Pod 形**路径，在 **Pod 级 `securityContext.capabilities.drop`** 以及该路径下 **`containers` / `initContainers` 里每个容器**的 **`securityContext.capabilities.drop`** 中，**删除值为 `ALL` 的项**（大小写不敏感）；删完后若 `drop` 为空则移除相应字段。


**受补丁约束的 `LLMInferenceServiceConfig` 实例**

下列名称为当前发行版中 Webhook 会尝试补丁的 `LLMInferenceServiceConfig` 预设名（aggregate / P/D / data-parallel）：

| `LLMInferenceServiceConfig` 实例 |
|-----------------|
| `kserve-config-llm-template` |
| `kserve-config-llm-worker-data-parallel` |
| `kserve-config-llm-decode-template` |
| `kserve-config-llm-decode-worker-data-parallel` |
| `kserve-config-llm-prefill-template` |
| `kserve-config-llm-prefill-worker-data-parallel` |

**在已走 InferNex 补丁后仍要使用 LLM-D（GPU decode Sidecar）时**

集群内上述 `LLMInferenceServiceConfig` 已带 `infernex.io/llm-inference-service-config-mutated=infernex` 且 **`spec.template.initContainers` 已被清空**。若业务要在同一条 KServe 链路上恢复 LLM-D 所需 init Sidecar，**不要**把规格简化为「仅手工把集群里安装的那份 `LLMInferenceServiceConfig` 文件原样覆盖回去」作为唯一手段；应在 **`LLMInferenceService` 自身 spec** 或 **`LLMInferenceService` 所引用/覆盖的 `LLMInferenceServiceConfig` 片段**中 **显式补回** decode 侧所需的 **`initContainers`**（Sidecar）定义，使最终渲染到 Pod 的模板包含 LLM-D 依赖。


---

## 4. 组件默认版本与镜像地址


| 组件 | 默认版本 | 镜像地址 |
|------|----------|----------|
| vLLM-Ascend（推理引擎） | v0.13.0 | `hub.oepkgs.net/openfuyao/ascend/vllm-ascend` |
| Hermes-Router | 0.21.0 | `cr.openfuyao.cn/openfuyao/hermes-router` |
| proxy-server | 0.22.2 | `cr.openfuyao.cn/openfuyao/proxy-server` |
| cache-indexer | 0.21.1 | `cr.openfuyao.cn/openfuyao/cache-indexer` |
| mooncake-master（sample / `make deploy` 默认模板） | v0.13.0 | `hub.oepkgs.net/openfuyao/ascend/vllm-ascend` |
| mooncake-metadata（Redis） | 7-alpine | `docker.io/library/redis` |
| elastic-scaler | 0.21.1 | `cr.openfuyao.cn/openfuyao/elastic-scaler` |
| tidal | 0.21.0 | `cr.openfuyao.cn/openfuyao/tidal` |
| resource-scaling-group | 0.21.0 | `cr.openfuyao.cn/openfuyao/resource-scaling-group` |
| eagle-eye-hardware-monitor | 0.22.0 | `cr.openfuyao.cn/openfuyao/eagle-eye-hardware-monitor` |
| eagle-eye-hardware-diagnosis | 0.22.0 | `cr.openfuyao.cn/openfuyao/eagle-eye-hardware-diagnosis` |

表中 **镜像地址** 为不含标签的仓库路径；与 **默认版本** 拼接即为完整引用（`镜像地址:默认版本`）。

---

## 5. 验证范围与免责声明（重要）

本规格用于限定当前版本的支持范围与责任边界。除非另有明确说明，InferNex-Bridge **仅对下列前提与组合**给出行为约束与问题归属：

- **KServe 版本**：以文档中注明的版本（如 `0.17.0`）为基线；其它 KServe 版本的 API/行为差异可能导致链路不可用或语义不一致，视为 **未验证范围**。
- **网关与 CRD**：需使用已验证的 Envoy Gateway / Gateway API / GIE（InferencePool 等）CRD 组合；其它网关实现或 CRD 版本差异不在本规格保证范围内。
- **集群环境**：NPU 驱动、网络、存储、节点权限、依赖组件（如 NATS、kube-prometheus-stack）由用户/环境侧保障；由此导致的安装/运行失败不归因于 InferNex-Bridge。
- **制品与配置**：以发布的 OCI Chart、镜像与默认值为准；若用户自行改动 Chart 值、模板或依赖组件配置导致行为变化，属于用户侧变更范围。

若在上述已验证范围之外使用本组件，出现兼容性问题或行为差异，需由使用方自行评估并承担相应风险。

