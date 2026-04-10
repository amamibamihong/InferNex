
<div align="center">
  <h1 align="center">
      InferNex
  </h1>

  <p><b>提供openFuyao AI推理服务化框架的端到端一键式集成部署</b></p>

[![Docs](https://img.shields.io/badge/docs-live-brightgreen)](https://gitcode.com/openFuyao/sig-ai-inference/blob/main/docs/zh/ai_inference_infernex/user_guide/ai_inference_infernex.md)
[![License](https://img.shields.io/badge/License-Mulan_PSL_v2-blue.svg)](./LICENSE)
[![Helm](https://img.shields.io/badge/Helm-chart-00a1d6.svg)](https://gitcode.com/openFuyao/sig-ai-inference/blob/main/docs/zh/ai_inference_infernex/user_guide/ai_inference_infernex.md#%E5%BC%80%E5%A7%8B%E5%AE%89%E8%A3%85)
[![GIE](https://img.shields.io/badge/Gateway_API_Inference_Extension-v1.1.0-orange.svg)](https://github.com/kubernetes-sigs/gateway-api-inference-extension)

</div>

<hr>

## Updates

 - [26-03] 新增PD-Orchestrator组件，支持动态PD组扩缩容；智能路由新增容灾能力，包含自动切流、故障感知以及请求重试；推理后端组件重构更新，支持配置不同版本vLLM推理引擎、非huggingface模型。
 - [25-12] 新增推理可观测子组件；智能路由基于GIE基础框架实现网关插件。
 - [25-09] 发布AI推理集成部署alpha版本！支持KVCache aware等策略的智能路由Hermes-router、xPyD分离模式推理引擎、全局KVCache元数据管理、Mooncake分布式KVCache管理体系集成等特性。

## Overview
本项目基于主流LLM推理技术栈及K8s官方项目GIE（Gateway API Inference Extension）构建，集成了以下K8s原生的高性能、可扩展子特性，旨在提升推理吞吐量并降低时延，为AI服务部署提供高效、可靠的技术支撑。

**智能路由系统（Hermes-router）**：基于GIE基础框架实现的网关插件，具备动态请求分发与负载均衡能力；支持多样化算力负载感知、KV命中感知、请求压力感知、请求长度感知、语义感知等多维度感知能力，用户可利用内置的策略扩展（KVCache aware策略、PD长短请求分桶策略）实现推理请求的最佳节点路由。

**xPyD分离推理引擎**：基于vLLM高性能推理引擎构建的AI推理后端，支持xPyD架构、推理节点自动发现（Proxy Server）、Mooncake KVCache存储及多实例灵活部署。

**PD-Orchestrator**：面向PD分离场景的弹性编排组件，集成潮汐算法、扩缩容决策框架与动态PD组扩缩容能力，支持指标与事件驱动的资源伸缩、成组及组内按比例或自定义策略伸缩，并开放用户自定义决策与资源管理逻辑扩展。

**分布式KVCache管理**：利用Mooncake Hccl Transfer Engine实现PD节点间KVCache的高速传输。

**全局KVCache索引（cache-indexer）**：基于vLLM的KV Event机制并提供RESTful接口，构建分布式全局KVCache元数据前缀树，赋能路由KV-aware感知能力，实现全局KVCache资源的高效利用。

**推理可观测体系（eagle-eye）**：基于Prometheus标准数据采集和上报格式，提供推理场景的关键观测指标，覆盖业务运行时指标、系统运行时指标和资源健康度指标；通过NATS异步消息队列发布订阅模式，提供关键业务运行态指标的实时（毫秒级）可观测能力，支撑关键加速模块的近实时决策能力。

## 组件版本

本集成部署方案包含以下子组件及其版本信息：

| 组件名称 | 版本 | 可选 | 说明 |
|---------|------|------|------|
| inference-backend | latest | 必选 | 基于vllm/vllm-ascend的推理引擎后端 |
| pd-orchestrator | latest | 必选 | PD动态扩缩容组件 |
| Hermes-router | latest | 可选 | 智能路由系统 |
| cache-indexer | latest | 可选 |分布式全局KVCache元数据管理组件 |
| eagle-eye | latest | 可选 |可观测体系 |
| vLLM-Ascend |0.13.0 | 可选 | 推理引擎框架。用户可配置其他版本vLLM-Ascend镜像。 |
| Mooncake |0.3.7.post2 | 可选 | 分布式KVCache管理。随vLLM-Ascend镜像版本变动。 |

> 注：部分组件为可选组件，需通过配置启用。详细配置请参考[详细配置](#详细配置)章节。

## Quick Start

### Helm部署

1. 拉取项目安装包。
   ```bash
   helm pull oci://cr.openfuyao.cn/charts/infernex --version xxx
   ```
   其中`xxx`需替换为具体项目安装包版本，如`0.20.0`。拉取得到的安装包为压缩包形式。

2. 解压安装包。
   ```bash
   tar -xzvf infernex-xxx.tgz
   ```
   其中`xxx`需替换为具体项目安装包版本，如`0.20.0`。

3. 安装部署。

   以release名称`infernex`为例，helm安装时由于集成开源网关istio，需要指定命名空间`istio-system`，其他组件的命名空间设定可在`values.yaml`中的`global.namespace`进行配置。在`infernex`同级目录下执行如下命令：
   ```bash
   helm install -n istio-system infernex ./infernex
   ```

### 源码部署：

1. 从仓库拉取项目。

   ```bash
   git clone https://gitcode.com/openFuyao/InferNex.git
   ```

2. 安装部署。

   以release名称`infernex`为例, helm安装时由于集成开源网关istio，需要指定命名空间`istio-system`，其他组件的命名空间设定可在`values.yaml`中的`global.namespace`进行配置。在`InferNex`同级目录下执行如下命令：
   ```bash
   cd InferNex/charts/infernex
   helm dependency build
   helm install -n istio-system infernex .
   ```

### 详细配置
详细配置说明请参考InferNex用户手册的[配置AI推理集成部署](https://gitcode.com/openFuyao/sig-ai-inference/blob/main/docs/zh/ai_inference_infernex/user_guide/ai_inference_infernex.md#%E9%85%8D%E7%BD%AEai%E6%8E%A8%E7%90%86%E9%9B%86%E6%88%90%E9%83%A8%E7%BD%B2)章节。


## Performance

### KVCache aware路由策略
> 以下场景性能基线均为random路由策略
- **多用户多轮对话场景**：20个用户各自在对话中发送10轮请求，每个用户请求的结构为[prefix=4096 token][suffix=0/128/256 token]，其中单用户对话过程中prefix不变，suffix为随机生成的个性化问题。实验表明在多用户多轮对话场景下，平均TTFT降低39.9%，TPS提升28.9%，性能显著提升。
- **部分请求重复场景**：该场景中30%请求的prefix相同，suffix为个性化问题，结构为[preifx=4096 token][suffix=256 token]；剩余是长度为4352 token的随机请求。实验表明在30%请求重复场景下，平均TTFT降低4.7%，TPS提升4.1%，性能提升幅度较小。
- **完全随机请求场景**：该场景中使用长度为 4224 token的随机请求，实验表明在无kv cache可复用的极端场景下，平均TTFT增加3.6%，TPS提升0.8%，性能无明显差异。

> 详细可见[AI推理优化性能测试报告](https://gitcode.com/openFuyao/sig-ai-inference/blob/main/reports/performance/AI%E6%8E%A8%E7%90%86%E4%BC%98%E5%8C%96%E6%80%A7%E8%83%BD%E6%B5%8B%E8%AF%95%E6%8A%A5%E5%91%8Av25.12/AI%E6%8E%A8%E7%90%86%E4%BC%98%E5%8C%96%E6%80%A7%E8%83%BD%E6%B5%8B%E8%AF%95%E6%8A%A5%E5%91%8Av25.12.md)。

### PD长短请求分桶策略
- **长短文本请求场景**：在覆盖博客文章、报告撰写等场景等4种数据集测试中，保持总NPU卡数一致的情况下，以使用同构配置（4组1P1D）的Random策略为性能基线，采用异构配置（2个PD组，资源配比差异化）的PD Bucket策略TPS提升幅度为16%~28%，性能显著提升。

> 详细可见[AI推理优化性能测试报告](https://gitcode.com/openFuyao/sig-ai-inference/blob/main/reports/performance/AI%E6%8E%A8%E7%90%86%E4%BC%98%E5%8C%96%E6%80%A7%E8%83%BD%E6%B5%8B%E8%AF%95%E6%8A%A5%E5%91%8Av25.12/AI%E6%8E%A8%E7%90%86%E4%BC%98%E5%8C%96%E6%80%A7%E8%83%BD%E6%B5%8B%E8%AF%95%E6%8A%A5%E5%91%8Av25.12.md)。

### 推理可观测体系

- Pod资源占用CPU <20m，MEM 3000~3500M。
- 秒级上报功能发布方平均**采集时长<10ms**，订阅方平均日志**接收时延<1ms**。

> 详细可见[AI推理可观测性能测试报告](https://gitcode.com/openFuyao/sig-ai-inference/blob/main/reports/performance/AI%E6%8E%A8%E7%90%86%E5%8F%AF%E8%A7%82%E6%B5%8B%E6%80%A7%E8%83%BD%E6%B5%8B%E8%AF%95%E6%8A%A5%E5%91%8Av25.12/AI%E6%8E%A8%E7%90%86%E5%8F%AF%E8%A7%82%E6%B5%8B%E6%80%A7%E8%83%BD%E6%B5%8B%E8%AF%95%E6%8A%A5%E5%91%8Av25.12.md)。

## Roadmap
 - [26-06] Hermes-router 智能路由支持基于实例资源饱和状态的感知与调度、PD 分离架构下的实例间二级调度。
 - [26-06] InferNex-Deployer 完善持续集成链路，增加强大模型 PD 分离与多实例部署的生产级验证。
 - [26-06] Elastic-scaler 侧重作业分发加速（权重、镜像、进程启动），支撑高性能弹性场景，同时补齐事件信号驱动的伸缩与算力感知策略。
 - [26-X] Eagle-Eye 近实时可观测将扩展动态网络资源指标，延伸硬件健康与亚健康感知，适配 A5 代际规格并推进错误码标准化。
 - [26-X] KVCacheX 覆盖 Cache-indexer / conductor 与灵衢使能等相关方向；规划纳入 DSA 与 Hybrid Attention KV offloading 等能力的迭代增强。
 - [26-X] 规划 KServe 对接适配，便于统一管理 predictive、LLM 等不同类型推理 Serving 及 InferNex、llm-d 等算力栈流量；并与 vLLM-ascend 社区协同发布基于 InferNex 的推荐部署案例。