# ai-inference-integration

提供AI推理场景下的端到端加速解决方案。该方案包含智能路由模块、推理后端模块、全局 KV Cache 管理模块，实现推理吞吐量提升和时延降低，为 AI 服务部署提供高效、可靠的技术支撑。

智能路由：基于 KV-Aware 与负载均衡策略的智能调度系统，通过感知 KV Cache 前缀命中、资源利用率和负载状态，实现请求的最优转发。

推理后端：基于 VLLM 高性能推理引擎的AI推理后端，支持 xPyD 架构、Mooncake KV Cache 管理以及多实例灵活部署。

Cache Indexer: 分布式全局 KV Cache 元数据管理组件，为智能路由提供 kv-aware 感知能力，实现全局 KV Cache 资源的高效利用。

## 本地构建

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