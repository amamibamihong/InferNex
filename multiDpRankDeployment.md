# 多 DP Rank 场景：InferNex 部署适配（简述）

**问题**：vLLM 数据并行下，不同 rank 的 `vllm serve` 参数不同（如 `--data-parallel-rank`、address / rpc-port）。master 里一个推理服务对应一个 Deployment、**一套**启动命令，扩缩容也无法 per-Pod 区分多组命令，故多机单模型、单容器多 DP 进程等场景不能直接套。

**做法**：在 `inference-backend.services` 里配置**多条**服务、共用同一 **`pdGroupID`**，语义上仍是一个 PD 大模型；每条独立 **`name`**，对应一类命令（例如某 rank 的 Prefill / Decode）。用 **`extraArgs`** 区分 rank；rank 0 侧 `dataParallelAddress` 常用 `${POD_IP}`，其它 rank 指向 master 的 **Service DNS**。

**本分支要点**：

- **`dpMaster: true`**（Prefill / Decode / Aggregated）：Chart 生成 **`{name}-prefill-master` / `{name}-decode-master` / `{name}-aggregated-master`** 等 Service，暴露 **`dataParallelRpcPort`**，供跨 Pod DP RPC；`publishNotReadyAddresses: true`。`dpMaster` 为 true 时需同时配 **`dataParallelAddress`** 与 **`dataParallelRpcPort`**。
- **`cardCount`**：显式申请本 Pod **卡数**，覆盖默认 **`tensorParallelSize * dataParallelSize`**（多机单模型下该乘积常不对）；**`0`** 表示不申请扩展资源。
- **多机 vLLM-Ascend**：**`HCCL_IF_IP`** 用 **`status.podIP`**（`fieldRef`），不用宿主机物理 IP。

示例见 **`charts/infernex/values.yaml`** 中 **`dsv32-a2-svc-1` / `dsv32-a2-svc-2`**。具体字段以当前分支 Chart 为准。
