# Prediction Sidecar 训练指南

本文档说明如何为 Hermes Router 的 prediction sidecar 训练、发布和校验 prediction artifact bundle。

如果你想先看仓库里已经提供的运行时示例 bundle，请参考 [../../examples/prediction-model/README.md](../../examples/prediction-model/README.md)。

## 训练流程概览

prediction sidecar 暴露了两个入口命令：

- `prediction-sidecar`：从已经发布好的 artifact bundle 提供 gRPC 预测服务。
- `prediction-train`：根据已完成请求记录构建新的 artifact bundle。

训练流程如下：

1. 从 `--input` 加载 completed JSONL records。
2. 将这些记录转换成 training samples。
3. 仅保留 `target_model` 与 `--target-model` 匹配的样本。
4. 按配置好的 holdout ratio 将每个 slot 切分为训练集和验证集。
5. 对达到样本阈值的每个 slot 分别训练模型。
6. 将 `manifest.json`、`metadata.json`、`report.json` 和 `slots/*` 写入 staging bundle。
7. 先写 staging 目录，再将其重命名到 `artifact_root/target_model/model_version`，避免 sidecar 读到半写入的 bundle。

## 训练输入要求

`prediction-train` 期望输入的是 completed JSONL records，并且这些记录需要能被当前 loader 解析成 completed request records 和 training samples。

输入数据质量会直接影响最终 bundle：

- 无法解析的记录会在加载阶段被丢弃。
- 在 sample generation 阶段，如果缺少所需 label 或角色相关 prediction input，也会额外记录 `dropReasons`。
- `report.json` 汇总的是加载阶段和 sample generation 阶段合并后的 `dropReasons`，而不是严格意义上的“丢弃记录总数”。
- 可用样本越少，能达到 promotion 阈值的 slot 就越少。

## 完整训练命令

为了使用项目脚本入口，建议在 sidecar 目录下运行训练命令：

```bash
cd sidecar/prediction
uv run prediction-train \
  --input /tmp/hermes-completed-records.jsonl \
  --artifact-root /tmp/hermes-prediction-artifacts \
  --target-model 'Qwen/Qwen3-8B' \
  --model-version baseline-conversation-data \
  --model-backend xgboost \
  --quantile 0.9 \
  --min-samples-per-slot 1000 \
  --min-holdout-samples-per-slot 200 \
  --holdout-ratio 0.2 \
  --bucket-cap 500
```

`--hyperparams` 必须以 JSON object string 的形式传入，例如 `'{"learning_rate": 0.05}'`。

最重要的参数可以分成三类：

- bundle 标识
  - `--artifact-root`
  - `--target-model`
  - `--model-version`
- backend 行为
  - `--model-backend`
  - `--quantile`
  - `--hyperparams`
- slot 可晋升性
  - `--min-samples-per-slot`
  - `--min-holdout-samples-per-slot`
  - `--holdout-ratio`
  - `--bucket-cap`

## 工件格式与发布方式

发布后的 bundle 位于 `artifact_root/target_model/model_version`。

以上面的示例命令为例，最终目录结构如下：

```text
/tmp/hermes-prediction-artifacts/
└── Qwen/
    └── Qwen3-8B/
        └── baseline-conversation-data/
            ├── manifest.json
            ├── metadata.json
            ├── report.json
            └── slots/
```

这些文件分别承担如下职责：

- `manifest.json`：运行时标识、backend、promoted slot 名称以及 slot 文件映射。
- `metadata.json`：feature 列表、promotion 阈值、holdout 配置以及每个 slot 的状态。
- `report.json`：promoted slot 的指标，以及加载阶段和 sample generation 阶段合并后的 `dropReasons`。
- `slots/`：具体的 backend 模型文件，例如 `*.xgboost.json` 或 `*.lightgbm.txt`。

发布过程刻意采用两阶段：trainer 先写 staging 目录。替换已有 bundle 时，会先把旧 bundle 挪到旁边，再把 staging 重命名到目标位置，最后删除 backup。这样做是为了避免 sidecar 在更新过程中读到半写入的 live bundle，而不是声称旧版本到新版本是单次原子切换。

## Slot 晋升规则

trainer 不会把每一个概念上的 slot 都导出成 live model。

只有同时满足以下两个条件的 slot，才会被 promoted：

- 该 slot 的总样本数至少达到 `minSamplesPerSlot`。
- 该 slot 的 holdout 样本数至少达到 `minHoldoutSamplesPerSlot`。

未达到任一阈值的 slot 仍然会保留在 `metadata.json` 中，并带有 `status: "below_threshold"` 和 `failingThreshold`，但不会被加入 `manifest.json` 的 `promotedSlots`。

## 运行时加载契约

在 sidecar 启动时，只有同时满足以下条件，bundle 才是可加载的：

- sidecar 启动时传入了 `--artifact-root`、`--target-model` 和 `--model-version`。
- bundle 位于 `artifactRoot/targetModel/modelVersion`。
- `manifest.json` 和 `metadata.json` 都存在，并且是有效 JSON。
- `manifest.json` 里的 `targetModel` 与 `--target-model` 参数一致。
- `manifest.json` 里的 `modelVersion` 与 `--model-version` 参数一致。
- `manifest.json` 和 `metadata.json` 都声明了 `backend`。
- 两边的 backend 值完全一致。
- `backend` 只能是 `xgboost` 或 `lightgbm`。
- `promotedSlots` 中列出的每个 slot 都在 `slotFiles` 中有对应项。
- 每个映射出的 slot 文件都真实存在于磁盘上。

如果任一检查失败，sidecar 会以 prediction not-ready 的状态启动，并返回 failed-precondition errors，而不是提供 artifact-backed predictions。

## 与 Hermes Router 的边界

一个可加载的 bundle 是 prediction-guided routing 的必要条件，但不是充分条件。

只有在以下条件同时成立时，Hermes Router 才会真正使用 prediction output：

- 请求里带有非空的 `target_model`。
- 请求中的 `target_model` 与当前已加载 bundle 的目标模型一致。
- prediction feature extractor 能够构建完整的 endpoint input。
- 当前 pod type 和 queue family 所需的完整 slot 组合确实存在：aggregate 需要同时具备对应 queue family 的 TTFT 和 TPOT slot；prefill 需要对应的 disagg TTFT slot；decode 需要对应的 disagg TPOT slot。
- scorer 收到的是 schema-valid 的输出，并且这些输出能映射回已收集的输入。

如果这些条件中有任意一项不成立，prediction scorer 会 fail open 到本地 snapshot scoring，而不是直接中止 request routing。