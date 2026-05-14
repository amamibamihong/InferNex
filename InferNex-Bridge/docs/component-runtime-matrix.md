# InferNexService 组件运行时矩阵（当前实现）

本文档用于说明当前 controller 实现下，各组件在运行时会创建/注入哪些资源与参数，便于评审是否需要补齐。

## 结论先看

- `Service` 逻辑是 **通用组件能力**，不是只给 `proxy-server`。
- 只要组件进入 `desired` 且 `servicePort > 0`，就会创建/更新同名 `Service`（`<infsvc-name>-<component>`）。
- `proxy-server` 是特例：除了通用 `Deployment + Service` 外，还会有 `ServiceAccount/Role/RoleBinding`（仅同 namespace pod 发现场景）。

## 组件 -> 运行时资源

| 组件键（component） | 触发条件（简化） | Deployment | Service | Proxy 专属 RBAC |
| --- | --- | --- | --- | --- |
| `cache-indexer` | `spec.components.cacheIndexer.enabled != false` | 是 | `servicePort > 0` 时创建 | 否 |
| `mooncake-master` | `spec.components.mooncake.master.enabled != false` | 是 | `servicePort > 0` 时创建 | 否 |
| `mooncake-metadata` | `spec.components.mooncake.metadataServer.enabled != false` | 是 | `servicePort > 0` 时创建 | 否 |
| `pd-orchestrator-elastic-scaler` | `spec.components.pdOrchestrator.elasticScaler.enabled != false` | 是 | `servicePort > 0` 时创建 | 否 |
| `pd-orchestrator-tidal` | `spec.components.pdOrchestrator.tidal.enabled != false` | 是 | `servicePort > 0` 时创建 | 否 |
| `pd-orchestrator-rsg` | `spec.components.pdOrchestrator.resourceScalingGroup.enabled != false` | 是 | `servicePort > 0` 时创建 | 否 |
| `eagle-eye-hardware-monitor` | `spec.components.eagleEye.hardwareMonitor.enabled != false` | 是 | `servicePort > 0` 时创建 | 否 |
| `eagle-eye-hardware-diagnosis` | `spec.components.eagleEye.hardwareDiagnosis.enabled != false` | 是 | `servicePort > 0` 时创建 | 否 |
| `hermes-router` | `spec.intelligentGatewayRouting.router.enabled != false` | 是 | `servicePort > 0` 时创建 | 否（见下 Hermes：专用 SA + Role） |
| `proxy-server` | `shouldLaunchProxyServer=true` 且 `spec.engine.pd.proxyServer.enabled != false` | 是 | 是（若未配端口默认 `8000`） | 条件性创建（见下） |

## 通用 Deployment/Service 规则

### Deployment（全部组件通用）

- Deployment 名称：`<infsvc-name>-<component>`（启用 `spec.intelligentGatewayRouting.router` 时，controller 使用组件名 **`hermes-router`**，例如 `qwen3-8b-aggregate-hermes-router`）
- selector/pod labels（基础三项）：
  - `app.kubernetes.io/name`: 默认 `infernex-component`（`proxy-server` 在 PD 场景会覆盖）
  - `infernex.io/owner`: `<infsvc-name>`
  - `infernex.io/component`: `<component>`

### Service（全部组件通用）

- 创建条件：`plan.ServicePort > 0`
- Service 名称：`<infsvc-name>-<component>`
- Service labels：
  - `app.kubernetes.io/name=infernex-component`
  - `infernex.io/owner=<infsvc-name>`
  - `infernex.io/component=<component>`
  - `infernex.io/managed-service=true`
- selector：与该组件 Deployment selector 一致
- 端口：
  - `spec.ports[0].port = servicePort`
  - `targetPort` 取首容器首端口（优先端口名，其次 containerPort）；未声明端口时 **`cache-indexer` 默认 `28080`，其余组件默认 `8000`**
- 协议：`TCP`

### Hermes Router（`spec.intelligentGatewayRouting.router`）

- Deployment/Service 名：`<infsvc-name>-hermes-router`；Pod 使用专用 ServiceAccount **`<infsvc-name>-hermes-router-sa`**，并绑定命名空间 **Role**，授予 Hermes/EPP 对 **pods**、**inferencepools**（`inference.networking.k8s.io`）、**inferenceobjectives**（`inference.networking.x-k8s.io`）的 `get/list/watch`（与默认 `ServiceAccount` 无权限导致的 `forbidden: cannot list` 问题对应）。
- 由 controller 托管的 **InferencePool** 的 `EndpointPickerRef` 指向 **`<infsvc-name>-hermes-router`** Service；**端口与 Bridge 为该 Service 声明的 `servicePort` 对齐（默认 8000）**，通过 `targetPort` 转发到 Pod 上的 Hermes gRPC（如 `grpc:9002`）。若 `endpointPickerRef` 仍指向不存在的 **`inference-gateway`** Service，或端口写成 **9002** 而 Service 仅暴露 **8000**，`ai-gateway-controller` / Envoy 会出现 **NotAccepted** 或 **`ext_proc ... no_healthy_upstream`**，经 Gateway 访问常为 **HTTP 500 且无响应体**。
- Controller **不会**根据 PD 标签或其它运行时状态去生成、改写 router 容器参数（例如 `--pool-name`、`--config-text` 及其中的 `EndpointPickerConfig`）。这些 **全部由用户在 `router.template` 中编写**（与 `insvc_yaml/pd_infernexservice_mooncake.yaml`、`insvc_yaml/aggregate_infernexservice_mooncake.yaml` 及本仓库 `config/examples/*_infernexservice_mooncake.yaml` 一致：示例里手写 Hermes 配置）。
- 直连 PD 时，若使用 `filter-by-pd-label` 的 `openfuyao.com/pdRole` / `openfuyao.com/pdGroupID`，需与 reconcile 注入的引擎、proxy Pod 标签一致；详见下方 `engine-pd-*` / `proxy-server` 与示例 YAML。

## 智能路由：托管资源命名与整条链路

以下约定中：`<infsvc-name>` = `InferNexService.metadata.name`，`<infsvc-namespace>` = `InferNexService.metadata.namespace`。仅当 **`spec.intelligentGatewayRouting.router.enabled` 为真** 且 **`spec.sourceRef` 为空**（直连 InferNexService，非 KServe 托管网关场景）时，controller 会 reconcile 本节托管对象；`spec.sourceRef` 指向 LLMInferenceService 时 **不会** 创建或删除这些 Gateway API 资源（由 KServe/外部流程管理）。

### InferencePool 名称与 namespace

| 模式 | `InferencePool` 资源名 | `InferencePool` 所在 namespace | 说明 |
| --- | --- | --- | --- |
| **托管**（未设置 `intelligentGatewayRouting.inferencePool.ref`） | `<infsvc-name>-inference-pool` | 与 `InferNexService` 相同 | 常量后缀 `inference-pool`，见 `managedInferencePoolSuffix`。 |
| **引用**（设置了 `inferencePool.ref.name`） | `ref.name` 的值 | 与 `InferNexService` 相同 | `NamedRef` 仅有 `name` 字段；HTTPRoute 里对 Pool 的 `BackendRef` 也使用 **`<infsvc-namespace>`**，即 **不支持跨 namespace 引用 InferencePool**。切换为引用前会先删除此前托管的 Pool。 |

Hermes（gateway-api-inference-extension EPP）进程内 list/watch 的 namespace 由 **`--pool-namespace`** 决定：须与 **InferencePool 与引擎 Pod 所在 namespace** 一致，且与 **`<infsvc-name>-hermes-router-sa` 上 RoleBinding 所在 namespace** 一致（均为 `<infsvc-namespace>`）。否则会出现 `cannot list ... in the namespace "..."` 与 cache sync 超时。

### 同套智能路由中的其它托管对象命名

| 资源类型 | 名称 | Namespace | 备注 |
| --- | --- | --- | --- |
| `Gateway` | `<infsvc-name>-infernex-gateway` | `<infsvc-namespace>` | 后缀 `infernex-gateway`；默认 `GatewayClassName=envoy`、监听 `http:80`（可被 `gateway.spec` 覆盖）。若使用 `gateway.ref`，则不再创建托管 Gateway，HTTPRoute 的 `parentRefs` 指向该 ref（ref 无独立 namespace 字段，与 InferencePool 相同，按 **`<infsvc-namespace>`** 解析）。 |
| `HTTPRoute` | `<infsvc-name>-infernex-route` | `<infsvc-namespace>` | 后缀 `infernex-route`。若使用 `httpRoute.ref`，则删除托管 HTTPRoute，由外部维护路由。 |
| `InferencePool` | 见上表 | `<infsvc-namespace>` | |
| Hermes `Service` / `Deployment` | `<infsvc-name>-hermes-router` | `<infsvc-namespace>` | 组件键 `hermes-router`。 |
| 引擎 `Service`（HTTPRoute catch-all 规则直连的后端） | PD: `<infsvc-name>-workload-svc`；Aggregate: `<infsvc-name>-engine-aggregate` | `<infsvc-namespace>` | PD 模式对齐 KServe：共享一个 workload Service，selector 覆盖 `prefill/decode/proxy` 同组 Pod；Aggregate 仍按单引擎组件单 Service。 |

托管 `InferencePool`、`Gateway`、`HTTPRoute` 的 labels 均带 `infernex.io/owner=<infsvc-name>`、`infernex.io/managed-gw-routing=true`（`managedGatewayLabels`）。

### 托管 InferencePool 与 Hermes、引擎的关联

- **EndpointPickerRef**：指向 Service **`<infsvc-name>-hermes-router`**（不是集群内写死的 `inference-gateway`）；端口为 Bridge 使用的 **`defaultEndpointPickerPort`（8000）**，与 `Service.spec.ports` 对齐，对应 Pod 内 gRPC 监听端口（常见为容器 `9002`，由 `targetPort` 映射）。
- **Selector（匹配哪些 Pod 进池）**：PD 模式使用共享标签匹配同组 `prefill/decode/proxy` Pod；Aggregate 模式仍为 `infernex.io/owner=<infsvc-name>` 且 `infernex.io/component=<engine-component>`。
- **TargetPorts**：托管 spec 中为引擎工作负载 Service 端口（实现上为 `defaultWorkloadServicePort`，与引擎 Deployment 首容器端口一致，默认 **8000**）。

### 托管 HTTPRoute 路径与后端（默认 spec）

路径前缀 **`infernexHTTPRoutePathBase`** = `/<infsvc-namespace>/<infsvc-name>`。

默认三条规则（可被 `httpRoute.spec` 整体覆盖）：前缀匹配 `.../v1/completions`、`.../v1/chat/completions` 的流量 **BackendRef → 同一 namespace 的 InferencePool**（端口 8000），并带 URLRewrite 到 `/v1/completions` 或 `/v1/chat/completions`；前缀匹配 **`/<infsvc-namespace>/<infsvc-name>`** 的流量 **BackendRef → PD 时 `Service/<infsvc-name>-workload-svc`，Aggregate 时 `Service/<infsvc-name>-engine-aggregate`**（端口 8000），URLRewrite 到 `/`。

## 特殊注入与参数

### `cache-indexer`

当 `spec.components.cacheIndexer.serviceDiscovery` 存在时，注入到容器（优先容器名 `cache-indexer`/`main`，否则第一个容器）：

- `INFERNEX_CACHE_INDEXER_LABEL_SELECTOR=<serviceDiscovery.labelSelector>`
- `INFERNEX_CACHE_INDEXER_REFRESH_INTERVAL_SEC=<serviceDiscovery.refreshInterval>`（仅 >0 时）
- `SERVICE_DISCOVERY_LABEL_SELECTOR=<serviceDiscovery.labelSelector>`（与上同步）

当 **未** 配置 `serviceDiscovery` 时，controller 仍会为默认发现注入（同容器选择逻辑）：

- `SERVICE_DISCOVERY_NAMESPACE=<pd workload namespace>`（`InferNexService` 名或 `sourceRef` 所在 namespace）
- **直连 aggregate**（无 `spec.sourceRef` 且 `spec.engine.aggregate`）：`SERVICE_DISCOVERY_LABEL_SELECTOR=infernex.io/owner=<InferNexService 名>,infernex.io/component=engine-aggregate`（与 Bridge 打的 aggregate 引擎 Pod 标签一致；**不要**再使用仅 `infernex.io/pdEngineGroup`，那是 **直连 PD** 的 prefill/decode Pod 标签）。
- **直连 PD**（无 `spec.sourceRef` 且 `spec.engine.pd`）：`SERVICE_DISCOVERY_LABEL_SELECTOR=infernex.io/pdEngineGroup=<pd workload group>`（仅匹配 PD 引擎 Pod）
- **`spec.sourceRef` 指向 LLMInferenceService**（引擎由 KServe 管理）：`SERVICE_DISCOVERY_LABEL_SELECTOR=kserve.io/component=workload`（与 KServe 工作负载标签对齐）

### `proxy-server`（PD）

#### 额外 labels（pod template）

**直连 PD**（无 `spec.sourceRef`）；下列键若用户已在 template 中给出 **非空** 值则 **保留**，否则由 controller 写入：

- `app.kubernetes.io/part-of=infernex`
- `app.kubernetes.io/component=infernex-pd-proxy-server`
- `proxy-service=true`
- `openfuyao.com/pdRole=leader`
- `openfuyao.com/pdGroupID=<pd workload group>`
- `app.kubernetes.io/name=<InferNexService.name>`

**`spec.sourceRef`（KServe 引擎）**（proxy 仍由 Bridge 起，标签与发现需对齐 KServe 工作负载）：

- `app.kubernetes.io/part-of=llminferenceservice`
- `app.kubernetes.io/component=pd-proxy`
- `kserve.io/component=workload`
- `proxy-service=true`
- `app.kubernetes.io/name=<sourceRef.name>`

> **直连 PD**：proxy 与引擎共用 `openfuyao.com/pdRole` / `pdGroupID`。**`spec.sourceRef`（KServe）**：proxy 仅打 KServe 对齐标签（上表）；**不再**由 Bridge 写入 `openfuyao.com/pdRole|pdGroupID`；`INFERNEX_PROXY_*` 使用 `app.kubernetes.io/component=llminferenceservice-workload(-prefill)` + `llm-d.ai/role` + `app.kubernetes.io/name` 匹配 KServe 引擎 Pod。

#### 发现相关 env

- **直连 PD**：`INFERNEX_PROXY_PREFILLER_LABEL` / `INFERNEX_PROXY_DECODER_LABEL` 为 `openfuyao.com/pdRole=prefill|decode,openfuyao.com/pdGroupID=<workload>`
- **`spec.sourceRef`（KServe）**：上述 env 为 `app.kubernetes.io/component=llminferenceservice-workload-prefill|llminferenceservice-workload,...`（与 KServe 模板一致）
- `INFERNEX_PROXY_WORKLOAD_NAMESPACE=<pd workload namespace>`
- `INFERNEX_PROXY_DISCOVERY_INTERVAL_SEC=10`（当前固定注入 10）
- `INFERNEX_PROXY_ARG_PREFILLER_LABEL=<同 prefill selector>`
- `INFERNEX_PROXY_ARG_DECODER_LABEL=<同 decode selector>`

#### servicePort 默认值

- `proxy-server.servicePort <= 0` 时，controller 会回填为 `8000`，从而确保其 Service 被创建。

### `engine-pd-prefill` / `engine-pd-decode`（InferNexService 直管推理）

reconcile 时合并到 Pod template。下列 **集成类** label 使用「仅补齐」策略：键已存在且值为非空字符串时 **不覆盖**；`infernex.io/owner`、`infernex.io/component` 与 `app.kubernetes.io/name` 仍由 reconcile **按 plan 强制写入**，以与 Deployment `selector` 一致。

- `app.kubernetes.io/part-of=infernex`
- `app.kubernetes.io/component=infernex-pd-prefill` 或 `infernex-pd-decode`
- `infernex.io/pdEngineGroup=<pd workload group>`（两角色均有）
- `openfuyao.com/pdRole=prefill|decode`
- `openfuyao.com/pdGroupID=<pd workload group>`
- `app.kubernetes.io/name=<pd workload name>`

## Proxy RBAC 与清理规则

### 何时创建

仅当满足以下条件才创建（或保留）：

- 组件是 `proxy-server`
- 且目标 PD workload namespace 与 `InferNexService.namespace` 相同

创建资源：

- `ServiceAccount`: `<trim40(infsvc-name)>-infernex-pd-proxy`
- `Role`: `<infsvc-name>-infernex-pd-proxy-pods`
  - `pods`: `get/list/watch`
  - `pods/status`: `get`
- `RoleBinding`: `<infsvc-name>-infernex-pd-proxy-binding`

### 何时清理

以下任一情况触发清理上述三类 RBAC：

- 当前没有 `proxy-server` 期望组件
- `proxy-server` 目标 workload namespace 不在本 namespace（跨 namespace 不保留本地 Role 能力）

## 当前实现的边界（供 review）

- Service 创建规则按 `servicePort` 通用生效，没有组件白名单。
- `servicePort <= 0` 的非 proxy 组件不会暴露 Service（只保留 Deployment）。
- `proxy-server` 发现间隔目前固定注入 `10`，未从 CR 字段读取。
- Service 的 `app.kubernetes.io/name` label 目前固定为 `infernex-component`，不会跟随 proxy 的 workload 名覆盖（selector 仍正确指向 proxy pod）。
