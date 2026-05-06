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
| `proxy-server` | `shouldLaunchProxyServer=true` 且 `spec.engine.pd.proxyServer.enabled != false` | 是 | 是（若未配端口默认 `8000`） | 条件性创建（见下） |

## 通用 Deployment/Service 规则

### Deployment（全部组件通用）

- Deployment 名称：`<infsvc-name>-<component>`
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

## 特殊注入与参数

### `cache-indexer`

当 `spec.components.cacheIndexer.serviceDiscovery` 存在时，注入到容器（优先容器名 `cache-indexer`/`main`，否则第一个容器）：

- `INFERNEX_CACHE_INDEXER_LABEL_SELECTOR=<serviceDiscovery.labelSelector>`
- `INFERNEX_CACHE_INDEXER_REFRESH_INTERVAL_SEC=<serviceDiscovery.refreshInterval>`（仅 >0 时）

### `proxy-server`（PD）

#### 额外 labels（pod template）

- `app.kubernetes.io/part-of=llminferenceservice`
- `app.kubernetes.io/component=pd-proxy`
- `kserve.io/component=workload`
- `llm-d.ai/role=leader`
- `proxy-service=true`
- `app.kubernetes.io/name=<pd workload name>`
  - 若 `sourceRef` 存在：取 `sourceRef.name`
  - 否则：取 `InferNexService.name`

> 注意：Deployment selector 同步使用该 `app.kubernetes.io/name`，用于和 KServe workload 名字对齐。

#### 发现相关 env

- `INFERNEX_PROXY_PREFILLER_LABEL=app.kubernetes.io/component=llminferenceservice-workload-prefill,app.kubernetes.io/name=<workload>,llm-d.ai/role=prefill`
- `INFERNEX_PROXY_DECODER_LABEL=app.kubernetes.io/component=llminferenceservice-workload,app.kubernetes.io/name=<workload>,llm-d.ai/role=decode`
- `INFERNEX_PROXY_WORKLOAD_NAMESPACE=<pd workload namespace>`
- `INFERNEX_PROXY_DISCOVERY_INTERVAL_SEC=10`（当前固定注入 10）
- `INFERNEX_PROXY_ARG_PREFILLER_LABEL=<同 prefill selector>`
- `INFERNEX_PROXY_ARG_DECODER_LABEL=<同 decode selector>`

#### servicePort 默认值

- `proxy-server.servicePort <= 0` 时，controller 会回填为 `8000`，从而确保其 Service 被创建。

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
