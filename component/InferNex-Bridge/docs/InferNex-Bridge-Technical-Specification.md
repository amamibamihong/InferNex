# InferNex-Bridge 技术规格说明文档

## 0 文档性质

本文件为 InferNex-Bridge 的**技术规格与责任边界契约**。设计依据见提案 [OFEP-0040-InferNex 接入 KServe 适配层](https://gitcode.com/openFuyao/ofep/blob/main/ofeps/sig-ai-inference/0040-ofep-Infernex%E6%8E%A5%E5%85%A5kserve%E9%80%82%E9%85%8D%E5%B1%82.md)。

---

## 1 环境前提

### 1.1 `LLMInferenceService` 入口（KServe）

InferNex-Bridge 目前支持的 KServe 版本为 0.17.0 至 0.19.0（LLMInferenceService 控制器），其它 KServe 版本不在本规格内。KServe 侧安装及集群环境前提见 [LLMInferenceService Prerequisites](https://kserve.github.io/website/docs/0.17/install/llmisvc-install#prerequisites)。

KServe 的 `LLMInferenceServiceConfig` 预设模板（如 `kserve-config-llm-template`）须安装在 `kserve` 命名空间；Mutating Webhook 会在 LLM 所在命名空间与 `kserve` 命名空间中查找并修改预设 Config（见第 2 节）。

### 1.2 `InferNexService` 入口

关于 `InferNexService` 入口的环境前提及直连入口校验规则，请参考 [InferNex Bridge 用户手册](https://gitcode.com/openFuyao/sig-ai-inference/blob/openFuyao-v26.06/docs/zh/ai_inference_infernex/user_guide/ai_inference_infernex_bridge.md)。

---

## 2 Mutating Admission Webhook 补丁说明

InferNex-Bridge 在 KServe 链路上注册 **Mutating Admission Webhook**（类型名：`LLMInferenceService` Mutating）。用户创建或更新带 InferNex 运行时标签的 `LLMInferenceService` 时触发，**不修改** `LLMInferenceService` 对象本身，而是对集群中 KServe 预设的 `LLMInferenceServiceConfig` 模板做一次性适配补丁，使推理后端与路由符合 InferNex 运行要求。本节描述该机制的作用范围与可能影响。

### 2.1 触发条件与修改对象

Mutating Admission Webhook 在 create/update 带有 `infernex.io/runtime=true` 标签的 `LLMInferenceService`（v1alpha1/v1alpha2）时被调用。

实际修改的是集群中已存在的 KServe `LLMInferenceServiceConfig` 预设模板：依次在 LLM 所在命名空间与 `kserve` 命名空间中按 `metadata.name` 查找下列 7 个 Config，存在即尝试修改：

- `kserve-config-llm-template`
- `kserve-config-llm-worker-data-parallel`
- `kserve-config-llm-decode-template`
- `kserve-config-llm-decode-worker-data-parallel`
- `kserve-config-llm-prefill-template`
- `kserve-config-llm-prefill-worker-data-parallel`
- `kserve-config-llm-scheduler`

每个 Config 首次修改成功后写入注解 `infernex.io/llm-inference-service-config-mutated=infernex`；已带该注解的 Config **不会**再次执行修改。升级 Bridge 后若需重新补丁（例如在增加 scheduler tokenizer 处理逻辑之前已修改过的集群），须删除该注解，再 create/update 带 `infernex.io/runtime=true` 的 `LLMInferenceService`，或替换 Config 后重新触发。

### 2.2 修改内容与影响

**Workload 类 Config（前 6 个，不含 scheduler）**

- 清空 `spec.template.initContainers`
- 移除 `spec.template` / `spec.prefill.template` / `spec.worker` / `spec.prefill.worker` 路径上 `capabilities.drop` 中的 `ALL`

`kserve-config-llm-scheduler`（`spec.router.scheduler.template`）

- **保留**：`tokenizer` 容器骨架；可写卷 `tokenizer-tmp` 挂载至 `/tmp`（供 `readOnlyRootFilesystem` 下 torch 使用；Hermes Chart 默认无此项）
- **移除**：llm-d 相关探针、`ports`、`env` 等；`tokenizer-uds` 卷；preset emptyDir `tokenizer-cache`（LLMISVC 侧可用 hostPath `tokenizer-cache` 覆盖）；`main.command`；`main` 容器上的 `tokenizer-uds` 挂载
- **不修改**：`spec.template`；不执行 initContainers 清空；不修改 scheduler 模板上的 `capabilities.drop: ALL`

**与 KServe 默认行为的差异及使用注意**

与 KServe 默认 LLM-D 预设相比，decode 路径不再有 llm-d `initContainers`，scheduler 不再有 llm-d tokenizer sidecar 配置。Workload 模板移除 `drop: ALL`，以便 Ascend / Hermes 运行所需 capability。补丁在 scheduler 上保留 `tokenizer-tmp`；LLMISVC 侧宜显式声明 `tokenizer-tmp` 与 `tokenizer-cache`（与 Chart 一致）。KServe 预设 Config 须安装在 `kserve` 命名空间（见 1.1 节），否则 Webhook 无法完成修改。

若仍需要 LLM-D，不能仅覆盖回 KServe 原始 Config YAML，须在 `LLMInferenceService` 或 patch 型 `LLMInferenceServiceConfig` 中显式补回 decode `initContainers`、scheduler tokenizer 的 llm-d 探针/ports/env/volumeMounts、`tokenizer-*` 卷，以及按需补回 `securityContext.capabilities.drop`。

---

## 3 已验证规格场景（多机多卡）

基于 `release-26.6.0` 版本，在下列双入口下完成 8 种 TP/DP/LWS 规格场景的端到端验证（推理主流程可用）：

- `LLMInferenceService`（1.1 节）：`infernex.io/runtime=true`，KServe reconcile engine/router，Bridge reconcile 增强组件
- `InferNexService`（1.2 节）：无 `spec.sourceRef`，Bridge reconcile engine、Hermes 与增强组件

两种入口下规格矩阵一致（下表各列一次）。对应示例 YAML 位于 [config/examples/llmisvc](https://gitcode.com/openFuyao/InferNex/tree/release-26.6.0/component/InferNex-Bridge/config/examples/llmisvc) 与 [config/examples/insvc](https://gitcode.com/openFuyao/InferNex/tree/release-26.6.0/component/InferNex-Bridge/config/examples/insvc)，文件头部附有规格说明。

### 3.1 聚合模式（Aggregate，3 种）


| #   | 场景        | TP×DP | EP  | 编排              | Pod / NPU 形态    |
| --- | --------- | ----- | --- | --------------- | --------------- |
| 1   | 单机单卡      | 1×1   | 否   | Deployment      | 1 Pod / 1 NPU   |
| 2   | 单机多卡      | 2×1   | 否   | Deployment      | 1 Pod / 2 NPU   |
| 3   | 跨机 MoE 多卡 | 2×2   | 是   | LeaderWorkerSet | 2 Pod / 各 2 NPU |


### 3.2 PD 分离模式（Disaggregated，5 种）


| #   | 场景               | 每角色 TP×DP | EP  | 编排              | Pod / NPU 形态                               |
| --- | ---------------- | --------- | --- | --------------- | ------------------------------------------ |
| 1   | 单机单卡             | 1×1       | 否   | Deployment      | P/D 各 1 Pod；同节点，共 2 NPU                    |
| 2   | 单机多卡             | 2×1       | 否   | Deployment      | P/D 各 1 Pod×2 NPU；同节点，共 4 NPU              |
| 3   | 跨机单卡             | 1×1       | 否   | Deployment      | Prefill@节点 1 + Decode@节点 2；各 1 Pod / 1 NPU |
| 4   | 跨机 MoE 多卡（无 LWS） | 2×2       | 是   | Deployment      | P/D 各 1 Pod×4 NPU；跨节点                      |
| 5   | 跨机 MoE 多卡（LWS）   | 2×2       | 是   | LeaderWorkerSet | P/D 各 1 组 LWS（2 Pod×2 NPU）；跨节点             |


不在上表矩阵范围内的 TP/DP/节点组合视为未验证规格；行为以现场配置与上游 KServe / vLLM-Ascend 为准。

---

## 4 适用范围与边界说明

本规格描述 InferNex-Bridge 在第 1 节「环境前提」满足时的对外交互契约（Admission 行为、默认模板与组件 reconcile 边界）。若使用环境偏离这些前提（例如：KServe 版本不在 0.17.0–0.19.0 范围内、未满足网关前提、用户侧改动 Chart/镜像、或在用户手册示例范围外组合使用），实际行为可能与本规格不一致，需要按现场配置与上游组件行为进行排查与验证。默认镜像见第 5 节；已验证 TP/DP 规格场景见第 3 节。

---

## 5 默认镜像规格

以 Chart release 内置资源为准。`release-26.6.0` 版本内置 openfuyao 组件镜像（含 Eagle-Eye）对齐 `26.6.0` 线。vLLM-Ascend、Mooncake metadata 等引擎/基础镜像版本见下表。


| 组件                                     | 版本/标签   | 镜像                                                                 |
| -------------------------------------- | ------- | ------------------------------------------------------------------ |
| vLLM-Ascend                            | v0.18.0 | `hub.oepkgs.net/openfuyao/ascend/vllm-ascend`                      |
| mooncake-master                        | v0.18.0 | `hub.oepkgs.net/openfuyao/ascend/vllm-ascend`                      |
| mooncake-metadata                      | 8.6.1   | `hub.oepkgs.net/openfuyao/redis`                                   |
| hermes-router                          | 26.6.0  | `cr.openfuyao.cn/openfuyao/hermes-router`                          |
| cache-indexer                          | 26.6.0  | `cr.openfuyao.cn/openfuyao/cache-indexer`                          |
| proxy-server                           | 26.6.0  | `cr.openfuyao.cn/openfuyao/proxy-server`                           |
| elastic-scaler                         | 26.6.0  | `cr.openfuyao.cn/openfuyao/elastic-scaler`                         |
| tidal                                  | 26.6.0  | `cr.openfuyao.cn/openfuyao/tidal`                                  |
| resource-scaling-group                 | 26.6.0  | `cr.openfuyao.cn/openfuyao/resource-scaling-group`                 |
| eagle-eye-hardware-monitor             | 26.6.0  | `cr.openfuyao.cn/openfuyao/eagle-eye-hardware-monitor`             |
| eagle-eye-hardware-diagnosis           | 26.6.0  | `cr.openfuyao.cn/openfuyao/eagle-eye-hardware-diagnosis`           |
| eagle-eye-network-performance-exporter | 26.6.0  | `cr.openfuyao.cn/openfuyao/eagle-eye-network-performance-exporter` |


