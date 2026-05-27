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

入口与归纳见 §1。下表约定谁负责把该组件部署到集群里。

| 组件名称 | 拉起侧 | 规格状态 |
|----------|--------|----------|
| vLLM-Ascend（推理引擎） | **KServe**（`LLMInferenceService` / 配置模板）或 **InferNex 原生**（`InferNexService`，二选一，由部署模式决定） | **已实现**：LLMInferenceService 路径由 KServe 负责；InferNexService 直推路径由 InferNex-Bridge 调和 `<name>-engine-*` 工作负载 |
| Hermes-Router | **KServe**（`LLMInferenceService` / 配置模板）或 **InferNex 原生**（`InferNexService`，二选一，由部署模式决定） | **已实现**：LLMInferenceService 路径由 KServe 负责；InferNexService 直推路径由 InferNex-Bridge 调和 `<name>-hermes-router` 工作负载 |
| Proxy-Server（PD） | **InferNex-Bridge** | 功能已实现（PD模式下触发） |
| Cache-Indexer | **InferNex-Bridge** | 功能已实现 |
| Mooncake Master / Metadata（Redis） | **InferNex-Bridge** | 功能已实现 |
| PD-Orchestrator（ElasticScaler / Tidal / RSG） | **InferNex-Bridge** | 部署已实现；推理副本扩缩语义见 **§2.1**（ElasticScaler 等作为外部扩缩组件时的入口与限制） |
| Eagle-Eye（Hardware Monitor / Diagnosis） | **InferNex-Bridge** | 已实现业务侧Monitor和Diagnosis的功能，如果用户需要使用Eagle-Eye，则需要预先安装Nats和Kube-Prometheus-Stack；默认开启该组件的部署，如不使用也不影响其他组件的运行 |
| Istio / Envoy Gateway | **用户手动安装对应的网关控制器和网关** | KServe 与 InferNex-Bridge 不管理生命周期；目前暂时只支持Envoy网关 |

---

### 2.1 推理工作负载副本与扩缩

下表仅针对 **推理后端**（aggregate / prefill / decode 的 Deployment 或 KServe 等价工作负载）。**增强组件**（cache-indexer、hermes-router、proxy-server、mooncake、PD-Orchestrator 自身 Deployment 等）始终由 InferNex-Bridge 按 spec 声明式管副本，**不支持**仅靠外部 patch 其 Deployment 扩缩。

推荐做法（按入口区分）：

- **LLMInferenceService 路径**：通过 `LLMInferenceService.spec.replicas` / `LLMInferenceService.spec.prefill.replicas` 等字段声明期望副本，由 KServe 调和；不建议长期仅 patch 推理 Deployment 而不改 CR。
- **InferNexService 直推路径**：若希望由外部扩缩组件（如 ElasticScaler）接管 engine 副本，需在 `spec.engine.*.replicas` 维持为「未声明」（字段省略/为 `null`）；一旦在任一层（用户 CR 或 baseRefs 模板）写了 `replicas`，InferNex-Bridge 将按该值持续收敛到 Deployment。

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

