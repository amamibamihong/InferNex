# Prediction Model 示例 Bundle

这个目录存放的是 prediction artifact bundle 示例，它们已经满足 Hermes prediction sidecar 运行时所需的目录布局。

## 这个示例是什么

`Qwen/Qwen3-8B/baseline-conversation-data/` 这个 bundle 是为 `Qwen/Qwen3-8B` 训练出来的 artifact bundle。

- `targetModel`: `Qwen/Qwen3-8B`
- `modelVersion`: `baseline-conversation-data`
- `backend`: `xgboost`

这个目录不是原始训练数据集，也不是训练源码目录。它就是 sidecar 从 `artifactRoot/targetModel/modelVersion` 直接加载的磁盘 bundle。

## 目录与文件布局

```text
examples/prediction-model/Qwen/Qwen3-8B/baseline-conversation-data/
  manifest.json
  metadata.json
  report.json
  slots/
    aggregate_tpot_no_queue.xgboost.json
    aggregate_ttft_no_queue.xgboost.json
```

当前这个示例 bundle 使用 `xgboost` backend，并且只提升了两个 aggregate no-queue slot。

- `manifest.json` 是加载时最关键的 runtime manifest。它声明 bundle 标识、backend、promoted slots，以及 slot 到文件的映射。
- `metadata.json` 是运行时元数据文件。它记录 feature 列、threshold、holdout 配置，以及每个 slot 的状态，包括仍然低于 threshold 的 slot。
- `report.json` 是训练报告。它记录 promoted slot 的指标，以及加载和样本生成阶段合并后的 `dropReasons`。
- `slots/` 保存 `manifest.json` 所引用的具体模型文件。

## Sidecar 在什么条件下能加载这个 Bundle

只有满足以下条件，bundle 才是可加载的：

- bundle 位于 `artifactRoot/targetModel/modelVersion`
- sidecar 的 `--target-model` 和 `--model-version` 与 manifest 中的值完全一致
- `manifest.json` 和 `metadata.json` 都存在，且是合法 JSON
- 两个文件声明的 `backend` 完全一致
- `promotedSlots` 中的每个 slot 也都存在于 `slotFiles` 里
- 每个 promoted slot 对应的文件都真实存在于磁盘上
- bundle 的 backend 被当前 sidecar 支持

“可加载”只表示 predictor 可以成功启动，不代表 Hermes Router 会对每个请求都使用 prediction。

## Hermes Router 在什么条件下会实际使用预测结果

只有在以下条件同时满足时，Hermes Router 才会真正使用 prediction 输出：

- 请求里带有非空的 `target_model`
- 请求中的目标模型与已加载 bundle 的目标模型一致
- prediction feature extractor 能构造出完整的 endpoint 输入
- sidecar 对当前 pod type 和 queue family 拥有运行时所需的完整 promoted slot 组合：aggregate 需要同时具备对应 queue family 的 TTFT 和 TPOT slot；prefill 需要对应的 disagg TTFT slot；decode 需要对应的 disagg TPOT slot
- sidecar 返回的输出是 schema-valid 的，并且能映射回已收集的 endpoint

当前示例 bundle 只提升了 `aggregate_ttft_no_queue` 和 `aggregate_tpot_no_queue`。这意味着它可以影响 aggregate 且无排队场景下的流量，但并不提供 queued 或 disaggregated 场景下的 promoted slot。

如果 feature 缺失、输出无效，或者相关 prediction 不可用，prediction scorer 会 fail open，回退到 snapshot-based scoring，而不是直接让路由失败。

## 最小接入方式

至少需要让 sidecar 用与 bundle 一致的标识启动：

```yaml
inferenceExtension:
  prediction:
    enabled: true
    artifactRoot: /models/prediction
    targetModel: Qwen/Qwen3-8B
    modelVersion: baseline-conversation-data
```

同时要保证 Unix socket 的接线保持一致：

- 共享 chart helper 在配置这些值时会传入 `--artifact-root`、`--target-model` 和 `--model-version`
- sidecar socket 默认是 `/var/run/hermes/prediction.sock`
- scorer 的 `predictorAddress` 必须使用 `unix://` 地址，例如 `unix:///var/run/hermes/prediction.sock`

## 去哪里看训练说明

如果你想看完整训练命令、输入要求、promotion threshold、backend 选择以及 artifact 发布行为，请参考 [../../sidecar/prediction/README.md](../../sidecar/prediction/README.md)。