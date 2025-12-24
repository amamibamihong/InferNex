# Istio RBAC 资源检查报告

## 检查时间
$(date)

## 发现的 Istio 相关 RBAC 资源

### 1. ClusterRole (3个)

以下 ClusterRole 都带有 `app.kubernetes.io/part-of=istio` 标签：

- **istio-reader-clusterrole-istio-system**
  - 用途: 为 istio-reader 服务账户提供读取权限
  - 权限: 读取 Istio CRD、endpoints、pods、services 等资源
  - 标签: `app.kubernetes.io/part-of=istio`, `app=istio-reader`

- **istiod-clusterrole-istio-system**
  - 用途: 为 istiod 控制平面提供完整权限
  - 权限: 管理 Istio CRD、webhook 配置、Gateway API 资源等
  - 标签: `app.kubernetes.io/part-of=istio`, `app=istiod`

- **istiod-gateway-controller-istio-system**
  - 用途: 为 istiod 的 Gateway 控制器提供权限
  - 权限: 管理 deployments、services、serviceaccounts、HPA、PDB 等
  - 标签: `app.kubernetes.io/part-of=istio`, `app=istiod`

### 2. ClusterRoleBinding (3个)

与上述 ClusterRole 对应的绑定：

- **istio-reader-clusterrole-istio-system**
  - 绑定到: `istio-reader-service-account` (istio-system 命名空间)

- **istiod-clusterrole-istio-system**
  - 绑定到: `istiod` ServiceAccount (istio-system 命名空间)

- **istiod-gateway-controller-istio-system**
  - 绑定到: `istiod` ServiceAccount (istio-system 命名空间)

### 3. ServiceAccount

**istio-system 命名空间**: 当前为空（可能已被清理）

**其他命名空间中的相关 ServiceAccount**:
- `inference-gateway-istio` (dev 命名空间)
  - 说明: 由 Gateway 资源自动创建，用于 Gateway 控制器
  - 标签: `gateway.istio.io/managed=istio.io-gateway-controller`
  - 注意: 这是由 Gateway API 资源自动管理的，不是直接由 Istio 安装创建的

## 清理建议

如果需要完全清理 Istio 相关的 RBAC 资源，可以执行以下命令：

```bash
# 删除 ClusterRole
kubectl delete clusterrole \
  istio-reader-clusterrole-istio-system \
  istiod-clusterrole-istio-system \
  istiod-gateway-controller-istio-system

# 删除 ClusterRoleBinding
kubectl delete clusterrolebinding \
  istio-reader-clusterrole-istio-system \
  istiod-clusterrole-istio-system \
  istiod-gateway-controller-istio-system

# 或者使用标签选择器批量删除
kubectl delete clusterrole,clusterrolebinding -l app.kubernetes.io/part-of=istio
```

## 注意事项

1. **inference-gateway-istio** ServiceAccount 是由 Gateway 资源自动创建的，如果删除 Gateway 资源，这个 ServiceAccount 也会被自动清理。

2. 这些 RBAC 资源是在 Istio 安装时创建的，如果后续要重新安装 Istio，这些资源会被重新创建。

3. 在删除这些资源之前，请确保：
   - 没有正在运行的 Istio 工作负载依赖这些权限
   - 没有 Gateway 资源正在使用 istio 作为网关类

# 1) 删掉验证 Webhook
kubectl delete validatingwebhookconfiguration istio-validator-istio-system istiod-default-validator --ignore-not-found

# 2) 删掉残留的 ClusterRole/ClusterRoleBinding
kubectl delete clusterrole istio-reader-clusterrole-istio-system istiod-clusterrole-istio-system istiod-gateway-controller-istio-system --ignore-not-found
kubectl delete clusterrolebinding istio-reader-clusterrole-istio-system istiod-clusterrole-istio-system istiod-gateway-controller-istio-system --ignore-not-found

# 3) 如需彻底清理 CRD（可选，确认无依赖后再删）
kubectl get crd | grep istio
kubectl delete crd $(kubectl get crd | grep istio | awk '{print $1}')