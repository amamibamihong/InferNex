# GLM5.1 W4A8 A2 PD values file design

## Goal

Create a standalone Helm values file for `charts/infernex` that deploys `glm5.1-w4a8` on vLLM Ascend for Atlas 800 A2 style nodes using prefill/decode disaggregation.

## Output

Write `charts/infernex/values-glm5.1-w4a8-a2-pd.yaml` as a full copy of the current top-level `charts/infernex/values.yaml`, then make targeted deployment changes only.

## Deployment shape

Use the existing `inference-backend.services[0]` PD service. Configure two prefill replicas and one decode replica. Prefill uses data parallel size 2 and tensor parallel size 8. Decode uses data parallel size 4 and tensor parallel size 8.

## Model and engine

Set the served model name to `glm5.1-w4a8` and leave `global.modelPath` unset so vLLM starts from the model name rather than a fixed local path. Use the vLLM Ascend v0.18.0 inference engine image for A2 compatibility.

## vLLM Ascend parameters

Add GLM5 A2-oriented vLLM arguments through the chart's existing `extraArgs` fields, including Ascend quantization, expert parallel, chunked prefill, async scheduling, prefix caching where appropriate, GLM tool and reasoning parser flags, compilation config, additional Ascend config, and speculative MTP.

## Performance tuning guidance

Prefill should favor larger batched token capacity, prefix caching, and chunked prefill. Decode should favor smaller batch tokens, MLAPO/task queue environment variables, decode-only cudagraph compilation, and enough GPU memory headroom to avoid cache pressure. The generated values file should keep these choices explicit so they are easy to tune after benchmarking.

## Validation

Validate the generated file with Helm rendering for `charts/infernex` and inspect that the rendered prefill and decode deployments contain the intended model, DP/TP sizes, replica counts, image tag, and vLLM flags.
