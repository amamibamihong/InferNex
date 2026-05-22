# GLM5.1 W4A8 A2 PD Values Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** Create a standalone Helm values file for `charts/infernex` that deploys `glm5.1-w4a8` with 2 prefill replicas and 1 decode replica on vLLM Ascend for A2 nodes.

**Architecture:** Keep the existing chart and templates unchanged. Copy the current top-level values file, then change only model, engine image, PD replica/parallelism, vLLM Ascend flags, and tuning-related values in the new file.

**Tech Stack:** Helm, YAML, vLLM Ascend v0.18.0, Kubernetes Deployments, OpenFuyao inference-backend chart.

---

## File Structure

- Create: `charts/infernex/values-glm5.1-w4a8-a2-pd.yaml`
  - Full values file copied from `charts/infernex/values.yaml`.
  - Owns all deployment settings for GLM5.1 W4A8 A2 prefill/decode disaggregation.
- No chart template changes.
- No modification to `charts/infernex/values.yaml`; existing uncommitted edits in that file must be left untouched.

## Task 1: Create the GLM5.1 A2 PD values file

**Files:**
- Create: `charts/infernex/values-glm5.1-w4a8-a2-pd.yaml`
- Read-only source: `charts/infernex/values.yaml`

- [ ] **Step 1: Copy the existing values file**

Run:

```bash
cp charts/infernex/values.yaml charts/infernex/values-glm5.1-w4a8-a2-pd.yaml
```

Expected: `charts/infernex/values-glm5.1-w4a8-a2-pd.yaml` exists and initially matches the current working-tree version of `charts/infernex/values.yaml`.

- [ ] **Step 2: Update global model settings**

Modify `charts/infernex/values-glm5.1-w4a8-a2-pd.yaml` so the `global` section contains:

```yaml
global:
  image:
    pullPolicy: IfNotPresent
  imagePullSecrets: [] # 私有镜像仓库的 Secret，例如: [{"name": "registry-secret"}]

  env:
    - name: HF_HUB_OFFLINE # HuggingFace Hub 离线开关（1=离线；0=在线）
      value: "1"

  modelName: "glm5.1-w4a8" # 推理模型名称（用于 served-model-name 和标签）
  autoDownloadModel: false # 本地已有模型时建议关闭自动下载
```

Expected: no active `modelPath` key exists, so the chart renders `vllm serve glm5.1-w4a8`.

- [ ] **Step 3: Update inference engine image**

Modify `charts/infernex/values-glm5.1-w4a8-a2-pd.yaml` so the inference engine image is:

```yaml
inference-backend:
  images:
    inferenceEngine:
      repository: "quay.io/ascend/vllm-ascend"
      tag: "v0.18.0"
```

Keep the existing `proxyServer` image unchanged.

- [ ] **Step 4: Update service identity**

Modify the first `inference-backend.services` item to use GLM5.1-specific names:

```yaml
  services:
  # service-1: 2P + 1D for GLM5.1 W4A8 on A2
  - name: glm51-w4a8-a2-pd
    enabled: true
    mode: pd
    service:
      port: 8000
    pdGroupID: "glm51-w4a8-a2-pd"
```

Expected: the rendered Deployment names are based on `glm51-w4a8-a2-pd`.

- [ ] **Step 5: Configure prefill replicas and parallelism**

Modify `inference-backend.services[0].pd.prefill` to:

```yaml
      prefill:
        replicas: 2
        cardCount: 8
        enablePrefixCaching: true
        tensorParallelSize: 8
        dataParallelSize: 2
        maxModelLen: 131072
        maxNumBatchedTokens: 4096
        gpuMemoryUtilization: 0.95
        blockSize: 128
```

Keep the existing prefill `env`, `nodeSelector`, `tolerations`, `volumeMounts`, and `volumes` blocks.

- [ ] **Step 6: Add prefill vLLM Ascend extra arguments**

Replace the prefill `extraArgs: []` with:

```yaml
        extraArgs:
          - "--enable-expert-parallel"
          - "--quantization ascend"
          - "--enable-chunked-prefill"
          - "--async-scheduling"
          - "--max-num-seqs 2"
          - "--seed 1024"
          - "--compilation-config '{\"cudagraph_mode\":\"FULL_DECODE_ONLY\"}'"
          - "--additional-config '{\"fuse_muls_add\": true, \"multistream_overlap_shared_expert\": true, \"ascend_compilation_config\": {\"enable_npugraph_ex\": true}}'"
          - "--speculative-config '{\"num_speculative_tokens\": 3, \"method\": \"deepseek_mtp\"}'"
          - "--enable-auto-tool-choice"
          - "--tool-call-parser glm47"
          - "--reasoning-parser glm45"
```

Expected: the rendered prefill `vllm serve` command contains these flags after the chart-generated base arguments.

- [ ] **Step 7: Configure decode replicas and parallelism**

Modify `inference-backend.services[0].pd.decode` to:

```yaml
      decode:
        replicas: 1
        cardCount: 8
        enablePrefixCaching: true
        tensorParallelSize: 8
        dataParallelSize: 4
        maxModelLen: 131072
        maxNumBatchedTokens: 32
        gpuMemoryUtilization: 0.92
```

Keep the existing decode `env`, `nodeSelector`, `volumeMounts`, and `volumes` blocks.

- [ ] **Step 8: Add decode tuning environment variable**

Ensure `inference-backend.services[0].pd.decode.env` contains this item in addition to the existing `HCCL_IF_IP`, `TASK_QUEUE_ENABLE`, and `VLLM_ASCEND_ENABLE_MLAPO` entries:

```yaml
          - name: VLLM_ASCEND_ENABLE_FUSED_MC2
            value: "1"
```

Expected: decode pods get task queue, MLAPO, and fused MC2 enabled.

- [ ] **Step 9: Add decode vLLM Ascend extra arguments**

Replace the decode `extraArgs: []` with:

```yaml
        extraArgs:
          - "--enable-expert-parallel"
          - "--quantization ascend"
          - "--async-scheduling"
          - "--max-num-seqs 8"
          - "--seed 1024"
          - "--compilation-config '{\"cudagraph_mode\":\"FULL_DECODE_ONLY\", \"cudagraph_capture_sizes\":[4,8,12,16,20,24,28,32]}'"
          - "--additional-config '{\"fuse_muls_add\": true, \"multistream_overlap_shared_expert\": true, \"ascend_compilation_config\": {\"enable_npugraph_ex\": true}}'"
          - "--speculative-config '{\"num_speculative_tokens\": 3, \"method\": \"deepseek_mtp\"}'"
          - "--enable-auto-tool-choice"
          - "--tool-call-parser glm47"
          - "--reasoning-parser glm45"
```

Expected: the rendered decode `vllm serve` command contains these flags after the chart-generated base arguments.

- [ ] **Step 10: Validate YAML syntax**

Run:

```bash
ruby -e 'require "yaml"; YAML.load_file("charts/infernex/values-glm5.1-w4a8-a2-pd.yaml"); puts "yaml ok"'
```

Expected:

```text
yaml ok
```

- [ ] **Step 11: Render Helm templates**

Run:

```bash
helm template glm51-a2 charts/infernex -f charts/infernex/values-glm5.1-w4a8-a2-pd.yaml >/tmp/glm51-a2-rendered.yaml
```

Expected: command exits 0 and writes `/tmp/glm51-a2-rendered.yaml`.

- [ ] **Step 12: Check rendered prefill and decode settings**

Run:

```bash
grep -E 'name: glm51-w4a8-a2-pd-(prefill|decode)|replicas:|image: "quay.io/ascend/vllm-ascend:v0.18.0"|--served-model-name glm5.1-w4a8|--tensor-parallel-size 8|--data-parallel-size (2|4)|--quantization ascend|--enable-chunked-prefill|--async-scheduling' /tmp/glm51-a2-rendered.yaml
```

Expected output includes:

```text
  name: glm51-w4a8-a2-pd-prefill
  replicas: 2
        image: "quay.io/ascend/vllm-ascend:v0.18.0"
            --served-model-name glm5.1-w4a8 \
            --tensor-parallel-size 8 \
            --data-parallel-size 2 \
            --quantization ascend
            --enable-chunked-prefill
            --async-scheduling
  name: glm51-w4a8-a2-pd-decode
  replicas: 1
        image: "quay.io/ascend/vllm-ascend:v0.18.0"
            --served-model-name glm5.1-w4a8 \
            --tensor-parallel-size 8 \
            --data-parallel-size 4 \
            --quantization ascend
            --async-scheduling
```

- [ ] **Step 13: Commit values file**

Run:

```bash
git add charts/infernex/values-glm5.1-w4a8-a2-pd.yaml
git commit -m "Add GLM5.1 A2 PD values" -m "Co-authored-by: Copilot <223556219+Copilot@users.noreply.github.com>"
```

Expected: commit succeeds and includes only `charts/infernex/values-glm5.1-w4a8-a2-pd.yaml`.

## Self-Review

- Spec coverage: Task 1 creates the requested new values file, copies current values, sets model to `glm5.1-w4a8`, configures 2 prefill and 1 decode deployment, uses prefill DP2 TP8 and decode DP4 TP8, applies vLLM Ascend GLM5 A2 parameters, and includes validation plus performance-oriented settings.
- Placeholder scan: no unresolved placeholders are present.
- Type consistency: YAML keys match the existing chart schema (`global.modelName`, `inference-backend.images.inferenceEngine`, `services[].pd.prefill`, `services[].pd.decode`, `extraArgs`, `env`).
