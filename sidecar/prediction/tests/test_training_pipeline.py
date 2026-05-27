# Copyright (c) 2024 Huawei Technologies Co., Ltd.
# openFuyao is licensed under Mulan PSL v2.
# You can use this software according to the terms and conditions of the Mulan PSL v2.
# You may obtain a copy of Mulan PSL v2 at:
#         http://license.coscl.org.cn/MulanPSL2
# THIS SOFTWARE IS PROVIDED ON AN "AS IS" BASIS, WITHOUT WARRANTIES OF ANY KIND,
# EITHER EXPRESS OR IMPLIED, INCLUDING BUT NOT LIMITED TO NON-INFRINGEMENT,
# MERCHANTABILITY OR FIT FOR A PARTICULAR PURPOSE.
# See the Mulan PSL v2 for more details.

from __future__ import annotations

import json
import sys
from collections import Counter
from pathlib import Path

ROOT = Path(__file__).resolve().parents[1]
sys.path.insert(0, str(ROOT / "src"))

from domain.models import PredictInput
from runtime.artifact_predictor import ArtifactPredictor
from training.artifacts import TrainOptions, write_artifacts
from training.features import matrix_for_samples
from training.jsonl_loader import load_completed_jsonl
from training.samples import generate_samples
from training.split import temporal_holdout


def load_fixture_samples():
    records, load_drops = load_completed_jsonl(ROOT / "tests" / "fixtures" / "completed_requests.jsonl")
    samples, sample_drops = generate_samples(records)
    drops = Counter()
    drops.update(load_drops)
    drops.update(sample_drops)
    return samples, drops


def test_feature_engineering_and_temporal_split_are_deterministic() -> None:
    samples, _ = load_fixture_samples()
    slot_samples = [sample for sample in samples if sample.slot == "aggregate_ttft_no_queue"]

    train, holdout = temporal_holdout(slot_samples, 0.2)
    matrix = matrix_for_samples(train)

    assert len(train) == 2
    assert len(holdout) == 1
    assert matrix.shape[0] == 2
    assert holdout[0].append_order > train[-1].append_order


def test_xgboost_artifact_round_trip(tmp_path: Path) -> None:
    bundle = train_bundle(tmp_path, "xgboost", "xgb-v1")
    manifest = json.loads((bundle / "manifest.json").read_text(encoding="utf-8"))
    assert manifest["backend"] == "xgboost"
    assert len(manifest["promotedSlots"]) == 8

    predictor = ArtifactPredictor(tmp_path, "test-model", "xgb-v1")
    outputs = predictor.predict(
        "test-model",
        [
            PredictInput(0, "aggregate", 120, 0.2, 0, 2, 0.3, 12, 0.4, 0.5, 0.6, "10.0.9.1"),
            PredictInput(1, "prefill", 100, 0.4, 1, 2, 0.3, 12, 0.4, 0.5, 0.6, "10.0.9.2"),
            PredictInput(2, "decode", 100, 0.0, 1, 2, 0.3, 12, 0.4, 0.5, 0.6, "10.0.9.3"),
        ],
    )

    assert [output.input_id for output in outputs] == [0, 1, 2]
    assert outputs[0].predicted_ttft_millis >= 0
    assert outputs[0].predicted_tpot_millis >= 0


def test_lightgbm_artifact_round_trip(tmp_path: Path) -> None:
    bundle = train_bundle(tmp_path, "lightgbm", "lgbm-v1")
    manifest = json.loads((bundle / "manifest.json").read_text(encoding="utf-8"))
    assert manifest["backend"] == "lightgbm"
    assert len(manifest["promotedSlots"]) == 8

    predictor = ArtifactPredictor(tmp_path, "test-model", "lgbm-v1")
    outputs = predictor.predict(
        "test-model",
        [PredictInput(0, "aggregate", 120, 0.2, 2, 2, 0.3, 12, 0.4, 0.5, 0.6, "10.0.9.1")],
    )

    assert len(outputs) == 1
    assert outputs[0].predicted_ttft_millis >= 0


def train_bundle(tmp_path: Path, backend: str, version: str) -> Path:
    samples, drops = load_fixture_samples()
    # Fixture data has 2-3 samples per slot; override the spec-baseline
    # regularization so trees can still fit. Production defaults remain in the
    # backend modules — these overrides exist only to keep the test fast.
    if backend == "xgboost":
        hyperparams = {"n_estimators": 25, "max_depth": 3, "min_child_weight": 1, "gamma": 0.0}
    else:
        hyperparams = {"n_estimators": 25, "max_depth": 3, "min_child_samples": 1}
    return write_artifacts(
        samples,
        drops,
        TrainOptions(
            artifact_root=tmp_path,
            target_model="test-model",
            model_version=version,
            model_backend=backend,
            quantile=0.9,
            min_samples_per_slot=2,
            min_holdout_samples_per_slot=1,
            holdout_ratio=0.2,
            bucket_cap=0,
            hyperparams=hyperparams,
        ),
    )
