
<div align="center">
  <h1 align="center">
      InferNex
  </h1>

  <p><b>提供openFuyao AI推理服务化框架的端到端一键式集成部署</b></p>

[![Docs](https://img.shields.io/badge/docs-live-brightgreen)](https://gitcode.com/openFuyao/sig-ai-inference/blob/main/docs/zh/integrated_ai_inference_deployment/integrated_ai_inference_deployment.md)
[![License](https://img.shields.io/badge/License-Mulan_PSL_v2-blue.svg)](./LICENSE)
[![Helm](https://img.shields.io/badge/Helm-chart-00a1d6.svg)](https://gitcode.com/openFuyao/sig-ai-inference/blob/main/docs/zh/integrated_ai_inference_deployment/integrated_ai_inference_deployment.md#%E7%8B%AC%E7%AB%8B%E9%83%A8%E7%BD%B2)
[![GIE](https://img.shields.io/badge/Gateway_API_Inference_Extension-v1.1.0-orange.svg)](https://github.com/kubernetes-sigs/gateway-api-inference-extension)

</div>

<hr>

## Updates

 - [25-12] 新增推理可观测子组件；智能路由基于GIE基础框架实现网关插件。
 - [25-09] 发布AI推理集成部署alpha版本！支持KV-aware策略智能路由、xPyD分离模式推理引擎、全局KVCache元数据管理、Mooncake分布式KVCache管理体系集成等特性。

## Overview
本项目基于主流LLM推理技术栈及K8s官方项目GIE（Gateway API Inference Extension）构建，集成了以下K8s原生的高性能、可扩展子特性，旨在提升推理吞吐量并降低时延，为AI服务部署提供高效、可靠的技术支撑。

**智能路由系统（Hermes Router）**：基于GIE基础框架实现的网关插件，具备动态请求分发与负载均衡能力；支持多样化算力负载感知、KV命中感知、请求压力感知、请求长度感知、语义感知等多维度感知能力，用户可利用内置的策略扩展（KV-aware策略、长短请求分桶策略）实现推理请求的最佳节点路由。

**xPyD分离推理引擎**：基于vLLM高性能推理引擎构建的AI推理后端，支持xPyD架构、推理节点自动发现（Proxy Server）、Mooncake KV Cache存储及多实例灵活部署。

**分布式KVCache管理**：利用Mooncake Hccl Transfer Engine实现PD节点间KVCache的高速传输。

**全局KVCache索引（Cache Indexer）**：基于vLLM的KV Event机制并提供RESTful接口，构建分布式全局KVCache元数据前缀树，赋能路由KV-aware感知能力，实现全局KVCache资源的高效利用。

**推理可观测体系（Eagle Eye）**：基于Prometheus标准数据采集和上报格式，提供推理场景的关键观测指标，覆盖业务运行时指标、系统运行时指标和资源健康度指标；通过NATS异步消息队列发布订阅模式，提供关键业务运行态指标的实时（毫秒级）可观测能力，支撑关键加速模块的近实时决策能力。

## 组件版本

本集成部署方案包含以下子组件及其版本信息：

| 组件名称 | 版本 | 说明 |
|---------|------|------|
| Hermes Router | 0.20.1 | 智能路由系统 |
| Cache Indexer | 0.20.1 | 分布式全局KVCache元数据管理组件 |
| vLLM Ascend |0.11.0-rc3.of.1 | 推理引擎后端 |
| Eagle Eye | 0.20.0 | 可观测体系（可选） |
| Mooncake |0.3.7.post2 | 分布式KVCache管理 |

> 注：部分组件为可选组件，需通过配置启用。详细配置请参考[详细配置](#详细配置)章节。

## Quick Start

### Helm部署

1. 拉取项目安装包。
   ```bash
   helm pull oci://cr.openfuyao.cn/charts/infernex --version xxx
   ```
   其中`xxx`需替换为具体项目安装包版本，如`0.20.0`。拉取后得到压缩包格式的安装包。

2. 解压安装包。
   ```bash
   tar -xzvf infernex-xxx.tgz
   ```
   其中`xxx`需替换为具体项目安装包版本，如`0.20.0`。

3. 安装部署。

   以release名称`infernex`和命名空间`ai-inference`为例，在`infernex`同级目录下执行如下命令：
   ```bash
   helm install -n ai-inference infernex ./infernex
   ```

### 源码部署：

1. 从仓库拉取项目。

   ```bash
   git clone https://gitcode.com/openFuyao/InferNex.git
   ```

2. 安装部署。

   以release名称`infernex`和命名空间`ai-inference`为例，在`InferNex`同级目录下执行如下命令：
   ```bash
   cd InferNex/charts/infernex
   helm dependency build
   helm install -n ai-inference infernex .
   ```

### 详细配置
详细配置说明请参考InferNex用户手册的[配置AI推理集成部署](https://gitcode.com/openFuyao/sig-ai-inference/blob/main/docs/zh/integrated_ai_inference_deployment/integrated_ai_inference_deployment.md#%E9%85%8D%E7%BD%AEai%E6%8E%A8%E7%90%86%E9%9B%86%E6%88%90%E9%83%A8%E7%BD%B2)章节。

## Roadmap
- [26-03] Mooncake Store分布式高可用多级KVCache缓存池集成
- [26-03] Cache Indexer重构优化，实现高可用能力
- [26-X] 基于RBG基础资源抽象和开放决策框架的xPyD弹性调度框架子组件，实现兼容K8s生态的P/D实例精细化资源配比与自动伸缩