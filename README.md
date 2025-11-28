# hermes-router

提供AI推理场景下的路由方案，包含基础路由模块，用户配置以及基于kv-aware的带资源与负载感知的路由策略，支撑AI推理优化。

## EPP配置示例

EPP配置在`/charts/inferencepool/values.yaml`中指定，配置所在的层级为:
```yaml
inferenceExtension:
  # ... other config
  pluginsCustomConfig:
    # epp config here
```

### 聚合架构下的kv cache aware路由策略
```yaml
epp-aggregate-kv-cache-aware.yaml: |
  apiVersion: inference.networking.x-k8s.io/v1alpha1
  kind: EndpointPickerConfig
  plugins:
  - type: scorer-aggregate-kv-cache-aware
    parameters:
      kvCacheHitNotRateWeight: 1.0
      xpuCacheUsageWeight: 1.0
      waitingRequestWeight: 1.0
      kvCacheManagerIP: cache-indexer-service
      kvCacheManagerPort: 8080
      kvCacheManagerPath: /match_sort
      kvCacheManagerTimeout: 5000000000
  - type: picker-min-random
  schedulingProfiles:
  - name: default
    plugins:
    - pluginRef: scorer-aggregate-kv-cache-aware
    - pluginRef: picker-min-random
```
### PD架构下的kv cache aware路由策略
```yaml
epp-pd-kv-cache-aware.yaml: |
  apiVersion: inference.networking.x-k8s.io/v1alpha1
  kind: EndpointPickerConfig
  plugins:
  - type: filter-by-pd-label
    parameters:
      pdLabelName: openfuyao.com/pdRole
      pdGroupLabelName: openfuyao.com/pdGroupID
      prefillValue: prefill
      decodeValue: decode
      leaderValue: leader
  - type: scorer-pd-kv-cache-aware
    parameters:
      kvCacheHitNotRateWeight: 1.0
      xpuCacheUsageWeight: 1.0
      prefillWaitingRequestWeight: 1.0
      decodeWaitingRequestWeight: 1.0
      prefillPodScoreWeight: 1.0
      decodePodScoreWeight: 1.0
      kvCacheManagerIP: cache-indexer-service
      kvCacheManagerPort: 8080
      kvCacheManagerPath: /match_sort
      kvCacheManagerTimeout: 5000000000
  - type: picker-pd-kv-cache-aware
  - type: pd-header-handler
  schedulingProfiles:
  - name: default
    plugins:
    - pluginRef: filter-by-pd-label
    - pluginRef: scorer-pd-kv-cache-aware
    - pluginRef: picker-pd-kv-cache-aware
    - pluginRef: pd-header-handler
```

### PD架构下的bucket路由策略
```yaml
  epp-pd-bucket.yaml: |
    apiVersion: inference.networking.x-k8s.io/v1alpha1
    kind: EndpointPickerConfig
    plugins:
    - type: filter-by-pd-label
      parameters:
        pdLabelName: openfuyao.com/pdRole
        pdGroupLabelName: openfuyao.com/pdGroupID
        prefillValue: prefill
        decodeValue: decode
        leaderValue: leader
    - type: scorer-pd-bucket
      parameters:
        alpha: 0.5
        beta: 0.5
        decayFactor: 0.5
        bucketSeperateLength: 200
    - type: pd-header-handler
    schedulingProfiles:
    - name: default
      plugins:
      - pluginRef: filter-by-pd-label
      - pluginRef: scorer-pd-bucket
        weight: 1
      - pluginRef: pd-header-handler
```

## 本地构建

### 镜像构建

#### 构建参数

- `COMMIT`：当前git commit的哈希值
- `VERSION`：组件版本
- `SOURCE_DATE_EPOCH`：镜像rootfs的时间戳

#### 构建命令

- 构建并推送到指定OCI仓库

  <details open>
  <summary>使用<code>docker</code></summary>

  ```bash
  docker buildx build . -f <path/to/dockerfile> \
      -o type=image,name=<oci/repository>:<tag>,oci-mediatypes=true,rewrite-timestamp=true,push=true \
      --platform=linux/amd64,linux/arm64 \
      --provenance=false \
      --build-arg=COMMIT=$(git rev-parse HEAD) \
      --build-arg=VERSION=0.0.0-latest \
      --build-arg=SOURCE_DATE_EPOCH=$(git log -1 --pretty=%ct)
  ```

  </details>
  <details>
  <summary>使用<code>nerdctl</code></summary>

  ```bash
  nerdctl build . -f <path/to/dockerfile> \
      -o type=image,name=<oci/repository>:<tag>,oci-mediatypes=true,rewrite-timestamp=true,push=true \
      --platform=linux/amd64,linux/arm64 \
      --provenance=false \
      --build-arg=COMMIT=$(git rev-parse HEAD) \
      --build-arg=VERSION=0.0.0-latest \
      --build-arg=SOURCE_DATE_EPOCH=$(git log -1 --pretty=%ct)
  ```

  </details>

  其中，`<path/to/dockerfile>`为Dockerfile路径，`<oci/repository>`为镜像地址，`<tag>`为镜像tag

- 构建并导出OCI Layout到本地tarball

  <details open>
  <summary>使用<code>docker</code></summary>

  ```bash
  docker buildx build . -f <path/to/dockerfile> \
      -o type=oci,name=<oci/repository>:<tag>,dest=<path/to/oci-layout.tar>,rewrite-timestamp=true \
      --platform=linux/amd64,linux/arm64 \
      --provenance=false \
      --build-arg=COMMIT=$(git rev-parse HEAD) \
      --build-arg=VERSION=0.0.0-latest \
      --build-arg=SOURCE_DATE_EPOCH=$(git log -1 --pretty=%ct)
  ```

  </details>
  <details>
  <summary>使用<code>nerdctl</code></summary>

  ```bash
  nerdctl build . -f <path/to/dockerfile> \
      -o type=oci,name=<oci/repository>:<tag>,dest=<path/to/oci-layout.tar>,rewrite-timestamp=true \
      --platform=linux/amd64,linux/arm64 \
      --provenance=false \
      --build-arg=COMMIT=$(git rev-parse HEAD) \
      --build-arg=VERSION=0.0.0-latest \
      --build-arg=SOURCE_DATE_EPOCH=$(git log -1 --pretty=%ct)
  ```

  </details>

  其中，`<path/to/dockerfile>`为Dockerfile路径，`<oci/repository>`为镜像地址，`<tag>`为镜像tag，`path/to/oci-layout.tar`为tar包路径

- 构建并导出镜像rootfs到本地目录

  <details open>
  <summary>使用<code>docker</code></summary>

  ```bash
  docker buildx build . -f <path/to/dockerfile> \
      -o type=local,dest=<path/to/output>,platform-split=true \
      --platform=linux/amd64,linux/arm64 \
      --provenance=false \
      --build-arg=COMMIT=$(git rev-parse HEAD) \
      --build-arg=VERSION=0.0.0-latest
  ```

  </details>
  <details>
  <summary>使用<code>nerdctl</code></summary>

  ```bash
  nerdctl build . -f <path/to/dockerfile> \
      -o type=local,dest=<path/to/output>,platform-split=true \
      --platform=linux/amd64,linux/arm64 \
      --provenance=false \
      --build-arg=COMMIT=$(git rev-parse HEAD) \
      --build-arg=VERSION=0.0.0-latest
  ```

  </details>

  其中，`<path/to/dockerfile>`为Dockerfile路径，`path/to/output`为本地目录路径

### Helm Chart构建

- 打包Helm Chart

  ```bash
  helm package <path/to/chart> -u \
      --version=0.0.0-latest \
      --app-version=openFuyao-v25.09
  ```

  其中，`<path/to/chart>`为Chart文件夹路径

- 推送Chart包到指定OCI仓库

  ```bash
  helm push <path/to/chart.tgz> oci://<oci/repository>:<tag>
  ```

  其中，`<path/to/chart.tgz>`为Chart包路径，`<oci/repository>`为Chart包推送地址，`<tag>`为Chart包tag