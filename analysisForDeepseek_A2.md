# DeepSeek-V3.2-Exp-w8a8 在 A2(8卡) 机器上的“完全展开”命令

> 说明：下面不使用 `$model_path`、`$2`、`$3` 这类变量占位，全部是每个进程最终执行的完整命令。  
> 参考：<https://docs.vllm.ai/projects/ascend/en/v0.13.0/tutorials/DeepSeek-V3.2.html>

## 1) A2 推荐拓扑（8卡/节点）

- Prefill：2 节点、2 个进程（每节点 1 个）
  - `dp-size=2`，`tp-size=8`
- Decode：2 节点、4 个进程（每节点 2 个）
  - `dp-size=4`，`tp-size=4`

## 2) Prefill 完全展开命令（2 个进程）

### prefill-rank0（节点 141.61.39.105，端口 9100）

```bash
export HCCL_OP_EXPANSION_MODE="AIV"
export HCCL_IF_IP="141.61.39.105"
export GLOO_SOCKET_IFNAME="enp48s3u1u1"
export TP_SOCKET_IFNAME="enp48s3u1u1"
export HCCL_SOCKET_IFNAME="enp48s3u1u1"
export OMP_PROC_BIND=false
export OMP_NUM_THREADS=10
export PYTORCH_NPU_ALLOC_CONF=expandable_segments:True
export VLLM_USE_V1=1
export HCCL_BUFFSIZE=256
export VLLM_TORCH_PROFILER_DIR="./vllm_profile"
export VLLM_TORCH_PROFILER_WITH_STACK=0
export ASCEND_AGGREGATE_ENABLE=1
export ASCEND_TRANSPORT_PRINT=1
export ACL_OP_INIT_MODE=1
export VLLM_NIXL_ABORT_REQUEST_TIMEOUT=300000
export ASCEND_RT_VISIBLE_DEVICES="0,1,2,3,4,5,6,7"
export VLLM_ASCEND_ENABLE_FLASHCOMM1=1

vllm serve /root/.cache/Eco-Tech/DeepSeek-V3.2-Exp-w8a8 \
  --host 0.0.0.0 \
  --port 9100 \
  --data-parallel-size 2 \
  --data-parallel-rank 0 \
  --data-parallel-address 141.61.39.105 \
  --data-parallel-rpc-port 12890 \
  --tensor-parallel-size 8 \
  --enable-expert-parallel \
  --additional-config '{"layer_sharding":["q_b_proj","o_proj"]}' \
  --speculative-config '{"num_speculative_tokens":2,"method":"deepseek_mtp"}' \
  --seed 1024 \
  --served-model-name dsv3.2 \
  --max-model-len 68000 \
  --max-num-batched-tokens 32550 \
  --trust-remote-code \
  --max-num-seqs 64 \
  --gpu-memory-utilization 0.82 \
  --quantization ascend \
  --enforce-eager \
  --no-enable-prefix-caching \
  --kv-transfer-config '{"kv_connector":"MooncakeConnectorV1","kv_role":"kv_producer","kv_port":"30000","engine_id":"0","kv_connector_module_path":"vllm_ascend.distributed.mooncake_connector","kv_connector_extra_config":{"use_ascend_direct":true,"prefill":{"dp_size":2,"tp_size":8},"decode":{"dp_size":4,"tp_size":4}}}'
```

### prefill-rank1（节点 141.61.39.113，端口 9100）

```bash
export HCCL_OP_EXPANSION_MODE="AIV"
export HCCL_IF_IP="141.61.39.113"
export GLOO_SOCKET_IFNAME="enp48s3u1u1"
export TP_SOCKET_IFNAME="enp48s3u1u1"
export HCCL_SOCKET_IFNAME="enp48s3u1u1"
export OMP_PROC_BIND=false
export OMP_NUM_THREADS=10
export PYTORCH_NPU_ALLOC_CONF=expandable_segments:True
export VLLM_USE_V1=1
export HCCL_BUFFSIZE=256
export VLLM_TORCH_PROFILER_DIR="./vllm_profile"
export VLLM_TORCH_PROFILER_WITH_STACK=0
export ASCEND_AGGREGATE_ENABLE=1
export ASCEND_TRANSPORT_PRINT=1
export ACL_OP_INIT_MODE=1
export VLLM_NIXL_ABORT_REQUEST_TIMEOUT=300000
export ASCEND_RT_VISIBLE_DEVICES="0,1,2,3,4,5,6,7"
export VLLM_ASCEND_ENABLE_FLASHCOMM1=1

vllm serve /root/.cache/Eco-Tech/DeepSeek-V3.2-Exp-w8a8 \
  --host 0.0.0.0 \
  --port 9100 \
  --data-parallel-size 2 \
  --data-parallel-rank 1 \
  --data-parallel-address 141.61.39.105 \
  --data-parallel-rpc-port 12890 \
  --tensor-parallel-size 8 \
  --enable-expert-parallel \
  --additional-config '{"layer_sharding":["q_b_proj","o_proj"]}' \
  --speculative-config '{"num_speculative_tokens":2,"method":"deepseek_mtp"}' \
  --seed 1024 \
  --served-model-name dsv3.2 \
  --max-model-len 68000 \
  --max-num-batched-tokens 32550 \
  --trust-remote-code \
  --max-num-seqs 64 \
  --gpu-memory-utilization 0.82 \
  --quantization ascend \
  --enforce-eager \
  --no-enable-prefix-caching \
  --kv-transfer-config '{"kv_connector":"MooncakeConnectorV1","kv_role":"kv_producer","kv_port":"30000","engine_id":"0","kv_connector_module_path":"vllm_ascend.distributed.mooncake_connector","kv_connector_extra_config":{"use_ascend_direct":true,"prefill":{"dp_size":2,"tp_size":8},"decode":{"dp_size":4,"tp_size":4}}}'
```

## 3) Decode 完全展开命令（4 个进程）

### decode-rank0（节点 141.61.39.117，端口 9100，卡 0-3）

```bash
export HCCL_OP_EXPANSION_MODE="AIV"
export HCCL_IF_IP="141.61.39.117"
export GLOO_SOCKET_IFNAME="enp48s3u1u1"
export TP_SOCKET_IFNAME="enp48s3u1u1"
export HCCL_SOCKET_IFNAME="enp48s3u1u1"
export OMP_PROC_BIND=false
export OMP_NUM_THREADS=10
export PYTORCH_NPU_ALLOC_CONF=expandable_segments:True
export VLLM_USE_V1=1
export HCCL_BUFFSIZE=256
export VLLM_TORCH_PROFILER_DIR="./vllm_profile"
export VLLM_TORCH_PROFILER_WITH_STACK=0
export ASCEND_AGGREGATE_ENABLE=1
export ASCEND_TRANSPORT_PRINT=1
export ACL_OP_INIT_MODE=1
export VLLM_NIXL_ABORT_REQUEST_TIMEOUT=300000
export TASK_QUEUE_ENABLE=1
export ASCEND_RT_VISIBLE_DEVICES="0,1,2,3"
export VLLM_ASCEND_ENABLE_MLAPO=1

vllm serve /root/.cache/Eco-Tech/DeepSeek-V3.2-Exp-w8a8 \
  --host 0.0.0.0 \
  --port 9100 \
  --data-parallel-size 4 \
  --data-parallel-rank 0 \
  --data-parallel-address 141.61.39.117 \
  --data-parallel-rpc-port 12777 \
  --tensor-parallel-size 4 \
  --enable-expert-parallel \
  --speculative-config '{"num_speculative_tokens":2,"method":"deepseek_mtp"}' \
  --seed 1024 \
  --served-model-name dsv3.2 \
  --max-model-len 68000 \
  --max-num-batched-tokens 12 \
  --compilation-config '{"cudagraph_mode":"FULL_DECODE_ONLY","cudagraph_capture_sizes":[3,6,9,12]}' \
  --trust-remote-code \
  --max-num-seqs 4 \
  --gpu-memory-utilization 0.95 \
  --no-enable-prefix-caching \
  --async-scheduling \
  --quantization ascend \
  --kv-transfer-config '{"kv_connector":"MooncakeConnectorV1","kv_role":"kv_consumer","kv_port":"30100","engine_id":"1","kv_connector_module_path":"vllm_ascend.distributed.mooncake_connector","kv_connector_extra_config":{"use_ascend_direct":true,"prefill":{"dp_size":2,"tp_size":8},"decode":{"dp_size":4,"tp_size":4}}}' \
  --additional-config '{"recompute_scheduler_enable":true}'
```

### decode-rank1（节点 141.61.39.117，端口 9101，卡 4-7）

```bash
export HCCL_OP_EXPANSION_MODE="AIV"
export HCCL_IF_IP="141.61.39.117"
export GLOO_SOCKET_IFNAME="enp48s3u1u1"
export TP_SOCKET_IFNAME="enp48s3u1u1"
export HCCL_SOCKET_IFNAME="enp48s3u1u1"
export OMP_PROC_BIND=false
export OMP_NUM_THREADS=10
export PYTORCH_NPU_ALLOC_CONF=expandable_segments:True
export VLLM_USE_V1=1
export HCCL_BUFFSIZE=256
export VLLM_TORCH_PROFILER_DIR="./vllm_profile"
export VLLM_TORCH_PROFILER_WITH_STACK=0
export ASCEND_AGGREGATE_ENABLE=1
export ASCEND_TRANSPORT_PRINT=1
export ACL_OP_INIT_MODE=1
export VLLM_NIXL_ABORT_REQUEST_TIMEOUT=300000
export TASK_QUEUE_ENABLE=1
export ASCEND_RT_VISIBLE_DEVICES="4,5,6,7"
export VLLM_ASCEND_ENABLE_MLAPO=1

vllm serve /root/.cache/Eco-Tech/DeepSeek-V3.2-Exp-w8a8 \
  --host 0.0.0.0 \
  --port 9101 \
  --data-parallel-size 4 \
  --data-parallel-rank 1 \
  --data-parallel-address 141.61.39.117 \
  --data-parallel-rpc-port 12777 \
  --tensor-parallel-size 4 \
  --enable-expert-parallel \
  --speculative-config '{"num_speculative_tokens":2,"method":"deepseek_mtp"}' \
  --seed 1024 \
  --served-model-name dsv3.2 \
  --max-model-len 68000 \
  --max-num-batched-tokens 12 \
  --compilation-config '{"cudagraph_mode":"FULL_DECODE_ONLY","cudagraph_capture_sizes":[3,6,9,12]}' \
  --trust-remote-code \
  --max-num-seqs 4 \
  --gpu-memory-utilization 0.95 \
  --no-enable-prefix-caching \
  --async-scheduling \
  --quantization ascend \
  --kv-transfer-config '{"kv_connector":"MooncakeConnectorV1","kv_role":"kv_consumer","kv_port":"30100","engine_id":"1","kv_connector_module_path":"vllm_ascend.distributed.mooncake_connector","kv_connector_extra_config":{"use_ascend_direct":true,"prefill":{"dp_size":2,"tp_size":8},"decode":{"dp_size":4,"tp_size":4}}}' \
  --additional-config '{"recompute_scheduler_enable":true}'
```

### decode-rank2（节点 141.61.39.181，端口 9100，卡 0-3）

```bash
export HCCL_OP_EXPANSION_MODE="AIV"
export HCCL_IF_IP="141.61.39.181"
export GLOO_SOCKET_IFNAME="enp48s3u1u1"
export TP_SOCKET_IFNAME="enp48s3u1u1"
export HCCL_SOCKET_IFNAME="enp48s3u1u1"
export OMP_PROC_BIND=false
export OMP_NUM_THREADS=10
export PYTORCH_NPU_ALLOC_CONF=expandable_segments:True
export VLLM_USE_V1=1
export HCCL_BUFFSIZE=256
export VLLM_TORCH_PROFILER_DIR="./vllm_profile"
export VLLM_TORCH_PROFILER_WITH_STACK=0
export ASCEND_AGGREGATE_ENABLE=1
export ASCEND_TRANSPORT_PRINT=1
export ACL_OP_INIT_MODE=1
export VLLM_NIXL_ABORT_REQUEST_TIMEOUT=300000
export TASK_QUEUE_ENABLE=1
export ASCEND_RT_VISIBLE_DEVICES="0,1,2,3"
export VLLM_ASCEND_ENABLE_MLAPO=1

vllm serve /root/.cache/Eco-Tech/DeepSeek-V3.2-Exp-w8a8 \
  --host 0.0.0.0 \
  --port 9100 \
  --data-parallel-size 4 \
  --data-parallel-rank 2 \
  --data-parallel-address 141.61.39.117 \
  --data-parallel-rpc-port 12777 \
  --tensor-parallel-size 4 \
  --enable-expert-parallel \
  --speculative-config '{"num_speculative_tokens":2,"method":"deepseek_mtp"}' \
  --seed 1024 \
  --served-model-name dsv3.2 \
  --max-model-len 68000 \
  --max-num-batched-tokens 12 \
  --compilation-config '{"cudagraph_mode":"FULL_DECODE_ONLY","cudagraph_capture_sizes":[3,6,9,12]}' \
  --trust-remote-code \
  --max-num-seqs 4 \
  --gpu-memory-utilization 0.95 \
  --no-enable-prefix-caching \
  --async-scheduling \
  --quantization ascend \
  --kv-transfer-config '{"kv_connector":"MooncakeConnectorV1","kv_role":"kv_consumer","kv_port":"30100","engine_id":"1","kv_connector_module_path":"vllm_ascend.distributed.mooncake_connector","kv_connector_extra_config":{"use_ascend_direct":true,"prefill":{"dp_size":2,"tp_size":8},"decode":{"dp_size":4,"tp_size":4}}}' \
  --additional-config '{"recompute_scheduler_enable":true}'
```

### decode-rank3（节点 141.61.39.181，端口 9101，卡 4-7）

```bash
export HCCL_OP_EXPANSION_MODE="AIV"
export HCCL_IF_IP="141.61.39.181"
export GLOO_SOCKET_IFNAME="enp48s3u1u1"
export TP_SOCKET_IFNAME="enp48s3u1u1"
export HCCL_SOCKET_IFNAME="enp48s3u1u1"
export OMP_PROC_BIND=false
export OMP_NUM_THREADS=10
export PYTORCH_NPU_ALLOC_CONF=expandable_segments:True
export VLLM_USE_V1=1
export HCCL_BUFFSIZE=256
export VLLM_TORCH_PROFILER_DIR="./vllm_profile"
export VLLM_TORCH_PROFILER_WITH_STACK=0
export ASCEND_AGGREGATE_ENABLE=1
export ASCEND_TRANSPORT_PRINT=1
export ACL_OP_INIT_MODE=1
export VLLM_NIXL_ABORT_REQUEST_TIMEOUT=300000
export TASK_QUEUE_ENABLE=1
export ASCEND_RT_VISIBLE_DEVICES="4,5,6,7"
export VLLM_ASCEND_ENABLE_MLAPO=1

vllm serve /root/.cache/Eco-Tech/DeepSeek-V3.2-Exp-w8a8 \
  --host 0.0.0.0 \
  --port 9101 \
  --data-parallel-size 4 \
  --data-parallel-rank 3 \
  --data-parallel-address 141.61.39.117 \
  --data-parallel-rpc-port 12777 \
  --tensor-parallel-size 4 \
  --enable-expert-parallel \
  --speculative-config '{"num_speculative_tokens":2,"method":"deepseek_mtp"}' \
  --seed 1024 \
  --served-model-name dsv3.2 \
  --max-model-len 68000 \
  --max-num-batched-tokens 12 \
  --compilation-config '{"cudagraph_mode":"FULL_DECODE_ONLY","cudagraph_capture_sizes":[3,6,9,12]}' \
  --trust-remote-code \
  --max-num-seqs 4 \
  --gpu-memory-utilization 0.95 \
  --no-enable-prefix-caching \
  --async-scheduling \
  --quantization ascend \
  --kv-transfer-config '{"kv_connector":"MooncakeConnectorV1","kv_role":"kv_consumer","kv_port":"30100","engine_id":"1","kv_connector_module_path":"vllm_ascend.distributed.mooncake_connector","kv_connector_extra_config":{"use_ascend_direct":true,"prefill":{"dp_size":2,"tp_size":8},"decode":{"dp_size":4,"tp_size":4}}}' \
  --additional-config '{"recompute_scheduler_enable":true}'
```

## 4) proxy server（官方示例）A2 版本

```bash
unset http_proxy
unset https_proxy

python load_balance_proxy_server_example.py \
  --host 0.0.0.0 \
  --port 8000 \
  --prefiller-hosts 141.61.39.105 141.61.39.113 \
  --prefiller-ports 9100 9100 \
  --decoder-hosts 141.61.39.117 141.61.39.117 141.61.39.181 141.61.39.181 \
  --decoder-ports 9100 9101 9100 9101
```

