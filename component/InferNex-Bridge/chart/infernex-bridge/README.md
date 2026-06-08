# infernex-bridge Helm Chart

组件定位、双部署入口与完整安装说明见上级 [InferNex-Bridge README](../../README.md)。

This chart installs:

- InferNex Bridge controller Deployment
- RBAC and ServiceAccount
- Default `InferNexServiceConfig` templates (`infernex-default-aggregate-template`, `infernex-default-pd-template`)

## Prerequisite

Install CRDs before installing this chart:

```bash
kubectl apply -k config/crd
```

## Install

```bash
helm upgrade --install infernex-bridge ./chart/infernex-bridge \
  -n infernex-bridge-system --create-namespace
```

When the release name equals the chart name (`infernex-bridge`), workload names stay `infernex-bridge`
(not `infernex-bridge-infernex-bridge`). Use a different release name (e.g. `helm install bridge ...`)
to get `bridge-infernex-bridge`, or set `fullnameOverride`.

## Common values

```bash
--set image.repository=<your-registry>/infernex-bridge
--set image.tag=<tag>
--set webhooks.enabled=false
--set templates.installDefaultConfigs=true
```
