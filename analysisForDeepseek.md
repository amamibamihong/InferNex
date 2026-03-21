# InferNex 部署 DeepSeek-V3.2-Exp-w8a8：按官方教程展开的 vLLM 进程清单

基于 vllm-ascend 官方教程「DeepSeek-V3.2」中的 `launch_online_dp.py` + `run_dp_template.sh` 方式（`dp-size-local` 决定每个节点起多少个 `vllm serve` 进程），下面把 **所有实际会启动的 vLLM 进程**按节点展开列出来，便于用 InferNex 的 prefill/decode Pod 去对齐/复现。

参考文档：`https://docs.vllm.ai/projects/ascend/en/v0.13.0/tutorials/DeepSeek-V3.2.html`

## 约定与推导规则

- 每个 `launch_online_dp.py` 进程最终会执行：
  - `ASCEND_RT_VISIBLE_DEVICES=<visible_devices>`（由脚本计算）
  - `vllm serve <model_path> --port <vllm_engine_port> --data-parallel-size <dp_size> --data-parallel-rank <dp_rank> --data-parallel-address <dp_address> --data-parallel-rpc-port <dp_rpc_port> --tensor-parallel-size <tp_size> ...`
- `dp-size-local=N` 时：每个节点会起 **N 个** vLLM 进程，端口从 `--vllm-start-port` 开始递增（`start_port + i`）。
- 每个进程的 `ASCEND_RT_VISIBLE_DEVICES` 由脚本按 `tp-size` 切片：
  - `visible_devices = i*tp_size ... (i+1)*tp_size-1`，逗号连接。

## 模型路径（本地已存在）

- 模型：`DeepSeek-V3.2-Exp-w8a8`
- 本地路径（以官方示例为准）：`/root/.cache/Eco-Tech/DeepSeek-V3.2-w8a8-mtp-QuaRot`

> 备注：InferNex 中建议通过 `global.modelPath` 指向该本地目录。

## Prefill 节点进程清单（DP2 + TP16）

### Prefill 节点 0（IP: 141.61.39.105）

启动命令（脚本）：

```bash
python launch_online_dp.py --dp-size 2 --tp-size 16 --dp-size-local 1 --dp-rank-start 0 --dp-address 141.61.39.105 --dp-rpc-port 12890 --vllm-start-port 9100
```

实际会启动的 vLLM 进程（共 1 个）：

- **prefill-0 / rank=0**
  - **节点**：141.61.39.105
  - **ASCEND_RT_VISIBLE_DEVICES**：`0,1,2,3,4,5,6,7,8,9,10,11,12,13,14,15`
  - **端口**：`9100`
  - **关键并行参数**：`--data-parallel-size 2 --data-parallel-rank 0 --tensor-parallel-size 16`
  - **vllm serve 启动命令（参数展开）**：

```bash
vllm serve /root/.cache/Eco-Tech/DeepSeek-V3.2-w8a8-mtp-QuaRot \
  --host 0.0.0.0 \
  --port 9100 \
  --data-parallel-size 2 \
  --data-parallel-rank 0 \
  --data-parallel-address 141.61.39.105 \
  --data-parallel-rpc-port 12890 \
  --tensor-parallel-size 16 \
  --enable-expert-parallel \
  --additional-config '{"layer_sharding": ["q_b_proj", "o_proj"]}' \
  --speculative-config '{"num_speculative_tokens": 2, "method":"deepseek_mtp"}' \
  --seed 1024 \
  --served-model-name dsv3 \
  --max-model-len 68000 \
  --max-num-batched-tokens 32550 \
  --trust-remote-code \
  --max-num-seqs 64 \
  --gpu-memory-utilization 0.82 \
  --quantization ascend \
  --enforce-eager \
  --no-enable-prefix-caching \
  --kv-transfer-config '{"kv_connector":"MooncakeConnectorV1","kv_role":"kv_producer","kv_port":"30000","engine_id":"0","kv_connector_module_path":"vllm_ascend.distributed.mooncake_connector","kv_connector_extra_config":{"use_ascend_direct":true,"prefill":{"dp_size":2,"tp_size":16},"decode":{"dp_size":8,"tp_size":4}}}'
```

### Prefill 节点 1（IP: 141.61.39.113）

启动命令（脚本）：

```bash
python launch_online_dp.py --dp-size 2 --tp-size 16 --dp-size-local 1 --dp-rank-start 1 --dp-address 141.61.39.105 --dp-rpc-port 12890 --vllm-start-port 9100
```

实际会启动的 vLLM 进程（共 1 个）：

- **prefill-1 / rank=1**
  - **节点**：141.61.39.113
  - **ASCEND_RT_VISIBLE_DEVICES**：`0,1,2,3,4,5,6,7,8,9,10,11,12,13,14,15`
  - **端口**：`9100`
  - **关键并行参数**：`--data-parallel-size 2 --data-parallel-rank 1 --tensor-parallel-size 16`
  - **vllm serve 启动命令（参数展开）**：

```bash
vllm serve /root/.cache/Eco-Tech/DeepSeek-V3.2-w8a8-mtp-QuaRot \
  --host 0.0.0.0 \
  --port 9100 \
  --data-parallel-size 2 \
  --data-parallel-rank 1 \
  --data-parallel-address 141.61.39.105 \
  --data-parallel-rpc-port 12890 \
  --tensor-parallel-size 16 \
  --enable-expert-parallel \
  --additional-config '{"layer_sharding": ["q_b_proj", "o_proj"]}' \
  --speculative-config '{"num_speculative_tokens": 2, "method":"deepseek_mtp"}' \
  --seed 1024 \
  --served-model-name dsv3 \
  --max-model-len 68000 \
  --max-num-batched-tokens 32550 \
  --trust-remote-code \
  --max-num-seqs 64 \
  --gpu-memory-utilization 0.82 \
  --quantization ascend \
  --enforce-eager \
  --no-enable-prefix-caching \
  --kv-transfer-config '{"kv_connector":"MooncakeConnectorV1","kv_role":"kv_producer","kv_port":"30000","engine_id":"0","kv_connector_module_path":"vllm_ascend.distributed.mooncake_connector","kv_connector_extra_config":{"use_ascend_direct":true,"prefill":{"dp_size":2,"tp_size":16},"decode":{"dp_size":8,"tp_size":4}}}'
```

## Decode 节点进程清单（DP8 + TP4，每节点 4 进程）

> decode 节点使用 `--dp-size-local 4`，因此每个物理节点会起 4 个 vLLM 进程，对应 4 组 `ASCEND_RT_VISIBLE_DEVICES` 和 4 个端口（9100~9103）。

### Decode 节点 0（IP: 141.61.39.117）

启动命令（脚本）：

```bash
python launch_online_dp.py --dp-size 8 --tp-size 4 --dp-size-local 4 --dp-rank-start 0 --dp-address 141.61.39.117 --dp-rpc-port 12777 --vllm-start-port 9100
```

实际会启动的 vLLM 进程（共 4 个）：

- **decode-0 / rank=0**
  - **节点**：141.61.39.117
  - **ASCEND_RT_VISIBLE_DEVICES**：`0,1,2,3`
  - **端口**：`9100`

- **decode-1 / rank=1**
  - **节点**：141.61.39.117
  - **ASCEND_RT_VISIBLE_DEVICES**：`4,5,6,7`
  - **端口**：`9101`

- **decode-2 / rank=2**
  - **节点**：141.61.39.117
  - **ASCEND_RT_VISIBLE_DEVICES**：`8,9,10,11`
  - **端口**：`9102`

- **decode-3 / rank=3**
  - **节点**：141.61.39.117
  - **ASCEND_RT_VISIBLE_DEVICES**：`12,13,14,15`
  - **端口**：`9103`

所有 decode 进程共享的关键参数（官方示例）：

- `--data-parallel-size 8`
- `--data-parallel-address 141.61.39.117`
- `--data-parallel-rpc-port 12777`
- `--tensor-parallel-size 4`
- `--enable-expert-parallel`
- `--speculative-config '{"num_speculative_tokens": 2, "method":"deepseek_mtp"}'`
- `--served-model-name dsv3`
- `--max-model-len 68000`
- `--max-num-batched-tokens 12`
- `--compilation-config '{"cudagraph_mode":"FULL_DECODE_ONLY","cudagraph_capture_sizes":[3,6,9,12]}'`
- `--gpu-memory-utilization 0.95`
- `--no-enable-prefix-caching`
- `--async-scheduling`
- `--quantization ascend`
- `--additional-config '{"recompute_scheduler_enable": true}'`
- `--kv-transfer-config ... kv_role=kv_consumer kv_port=30100 engine_id=1 ...`

vllm serve 命令模板（把下方 `<PORT>`、`<RANK>` 替换成每个进程对应的端口与 rank 即可）：

```bash
vllm serve /root/.cache/Eco-Tech/DeepSeek-V3.2-w8a8-mtp-QuaRot \
  --host 0.0.0.0 \
  --port <PORT> \
  --data-parallel-size 8 \
  --data-parallel-rank <RANK> \
  --data-parallel-address 141.61.39.117 \
  --data-parallel-rpc-port 12777 \
  --tensor-parallel-size 4 \
  --enable-expert-parallel \
  --speculative-config '{"num_speculative_tokens": 2, "method":"deepseek_mtp"}' \
  --seed 1024 \
  --served-model-name dsv3 \
  --max-model-len 68000 \
  --max-num-batched-tokens 12 \
  --compilation-config '{"cudagraph_mode":"FULL_DECODE_ONLY","cudagraph_capture_sizes":[3,6,9,12]}' \
  --trust-remote-code \
  --max-num-seqs 4 \
  --gpu-memory-utilization 0.95 \
  --no-enable-prefix-caching \
  --async-scheduling \
  --quantization ascend \
  --kv-transfer-config '{"kv_connector":"MooncakeConnectorV1","kv_role":"kv_consumer","kv_port":"30100","engine_id":"1","kv_connector_module_path":"vllm_ascend.distributed.mooncake_connector","kv_connector_extra_config":{"use_ascend_direct":true,"prefill":{"dp_size":2,"tp_size":16},"decode":{"dp_size":8,"tp_size":4}}}' \
  --additional-config '{"recompute_scheduler_enable": true}'
```

### Decode 节点 1（IP: 141.61.39.181）

启动命令（脚本）：

```bash
python launch_online_dp.py --dp-size 8 --tp-size 4 --dp-size-local 4 --dp-rank-start 4 --dp-address 141.61.39.117 --dp-rpc-port 12777 --vllm-start-port 9100
```

实际会启动的 vLLM 进程（共 4 个）：

- **decode-4 / rank=4**
  - **节点**：141.61.39.181
  - **ASCEND_RT_VISIBLE_DEVICES**：`0,1,2,3`
  - **端口**：`9100`

- **decode-5 / rank=5**
  - **节点**：141.61.39.181
  - **ASCEND_RT_VISIBLE_DEVICES**：`4,5,6,7`
  - **端口**：`9101`

- **decode-6 / rank=6**
  - **节点**：141.61.39.181
  - **ASCEND_RT_VISIBLE_DEVICES**：`8,9,10,11`
  - **端口**：`9102`

- **decode-7 / rank=7**
  - **节点**：141.61.39.181
  - **ASCEND_RT_VISIBLE_DEVICES**：`12,13,14,15`
  - **端口**：`9103`

vllm serve 命令模板（把下方 `<PORT>`、`<RANK>` 替换成每个进程对应的端口与 rank 即可）：

```bash
vllm serve /root/.cache/Eco-Tech/DeepSeek-V3.2-w8a8-mtp-QuaRot \
  --host 0.0.0.0 \
  --port <PORT> \
  --data-parallel-size 8 \
  --data-parallel-rank <RANK> \
  --data-parallel-address 141.61.39.117 \
  --data-parallel-rpc-port 12777 \
  --tensor-parallel-size 4 \
  --enable-expert-parallel \
  --speculative-config '{"num_speculative_tokens": 2, "method":"deepseek_mtp"}' \
  --seed 1024 \
  --served-model-name dsv3 \
  --max-model-len 68000 \
  --max-num-batched-tokens 12 \
  --compilation-config '{"cudagraph_mode":"FULL_DECODE_ONLY","cudagraph_capture_sizes":[3,6,9,12]}' \
  --trust-remote-code \
  --async-scheduling \
  --max-num-seqs 4 \
  --gpu-memory-utilization 0.95 \
  --no-enable-prefix-caching \
  --quantization ascend \
  --kv-transfer-config '{"kv_connector":"MooncakeConnectorV1","kv_role":"kv_consumer","kv_port":"30100","engine_id":"1","kv_connector_module_path":"vllm_ascend.distributed.mooncake_connector","kv_connector_extra_config":{"use_ascend_direct":true,"prefill":{"dp_size":2,"tp_size":16},"decode":{"dp_size":8,"tp_size":4}}}' \
  --additional-config '{"recompute_scheduler_enable": true}'
```

## 总计启动进程数

- Prefill：2 个（每节点 1 个）
- Decode：8 个（每节点 4 个）
- **总计：10 个 `vllm serve` 进程**
