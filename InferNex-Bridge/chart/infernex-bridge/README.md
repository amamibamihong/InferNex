# infernex-bridge Helm Chart

This chart installs:

- InferNex Bridge controller Deployment
- RBAC and ServiceAccount
- Default `InferNexServiceConfig` templates (`infernex-default-aggregate`, `infernex-default-pd`)

## Prerequisite

Install CRDs before installing this chart:

```bash
kubectl apply -k config/crd
```

## Install

```bash
helm install infernex-bridge ./chart/infernex-bridge -n infernex-system --create-namespace
```

## Common values

```bash
--set image.repository=<your-registry>/infernex-bridge
--set image.tag=<tag>
--set webhooks.enabled=false
--set templates.installDefaultConfigs=true
```
