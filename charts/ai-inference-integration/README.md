# ai-inference-integration

提供AI推理场景下的端到端加速解决方案。该方案包含智能路由模块、推理后端模块、全局KV Cache管理模块，实现推理吞吐量提升和时延降低，为AI服务部署提供高效、可靠的技术支撑。

## 架构
- `hermes-router`：支持kv-aware路由策略，综合考虑KV Cache 前缀命中、资源利用率和负载状态，实现请求的最优转发。

- `openFuyao/vllm-ascend`：基于vLLM高性能推理引擎的AI推理后端，支持xPyD架构、Mooncake KV Cache管理以及多实例灵活部署。

- `cache-indexer`: 分布式全局kv cache元数据管理组件，为路由提供kv-aware感知能力，实现全局kv cache资源的高效利用。

## 性能表现
### hermes-router：kv-aware路由策略
为验证kv-aware路由策略有效性，我们在包含4个vLLM实例（4 × Ascend910B4）的聚合架构的推理后端集群中开展测试。为模拟真实场景中的请求分布，我们构建了包含1000条请求的数据集，其中30%的请求带有长度为4096 tokens的相同前缀，请求内容长度为256 tokens，这些请求的发起频率为70个/秒。

> 完整的测试设计与结果请参阅[AI推理优化性能测试报告](https://gitcode.com/openFuyao/sig-ai-inference/pull/25)

验证使用两种路由策略：
- `round robin`：采用轮询方式将请求均匀分发到4个vLLM实例，考虑到真实场景中推理请求难以分配到有可用kv cache的vLLM实例，我们关闭了`prefix-cache-enable`。
- `kv-aware`：根据推理请求与每个vLLM实例的kv cache匹配度与实时负载情况进行打分，选择得分最低的vLLM实例转发请求，得分相同时通过随机算法选取。

下表展示了两种路由策略在关键指标上的性能表现。

| Method| prefix-cache-enable | Test time cost/s | Throughput(req/s) | TTFT(Avg.)/s | TTFT(p99)/s |
| --- | --- | --- | --- | --- | --- |
| round robin|false| 770.95 | 331.03 | 51.2 | 95.73 |
| kv-aware |true| 329.36 | 771.24 | 22.08 | 47.57 |

与round-robin相比，kv-aware显著优化了推理性能：
- 平均首token延迟降低**56.9%**。
- 输出吞吐率提升**133.0%**。

我们进一步分析了kv-aware对请求的分配合理性，结果如下图所示：

![请求分布](./images/kv-aware_backend_request_num.png)

从图中可以看到kv-aware路由策略下，某个vllm实例会在负载允许的前提下尽可能处理更多的相同前缀请求（占全部相同前缀请求的33.7%），同时4个vllm实例处理的总请求数较为均匀（总体标准差为13.9），说明kv-aware路由策略能够动态权衡kv cache匹配与vllm实例负载情况。
