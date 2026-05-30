# Copyright (c) 2024 Huawei Technologies Co., Ltd.
# openFuyao is licensed under Mulan PSL v2.
# You can use this software according to the terms and conditions of the Mulan PSL v2.
# You may obtain a copy of Mulan PSL v2 at:
#         http://license.coscl.org.cn/MulanPSL2
# THIS SOFTWARE IS PROVIDED ON AN "AS IS" BASIS, WITHOUT WARRANTIES OF ANY KIND,
# EITHER EXPRESS OR IMPLIED, INCLUDING BUT NOT LIMITED TO NON-INFRINGEMENT,
# MERCHANTABILITY OR FIT FOR A PARTICULAR PURPOSE.
# See the Mulan PSL v2 for more details.

"""Artifact-backed prediction runtime."""

from __future__ import annotations

import json
from pathlib import Path
from typing import Any

import numpy as np

from domain.models import PredictInput, PredictOutput
from runtime.predictor import FailedPreconditionError
from schema import (
    FEATURE_COLUMNS,
    MODE_AGGREGATE,
    MODE_DISAGG,
    POD_TYPE_AGGREGATE,
    POD_TYPE_DECODE,
    POD_TYPE_PREFILL,
    TARGET_TPOT,
    TARGET_TTFT,
    slot_name,
)
from training.features import feature_row_for_input


class ArtifactPredictor:
    def __init__(self, artifact_root: Path, target_model: str, model_version: str) -> None:
        if not artifact_root:
            raise ValueError("artifact_root is required")
        if not target_model:
            raise ValueError("target_model is required")
        if not model_version:
            raise ValueError("model_version is required")
        self.bundle_dir = artifact_root / target_model / model_version
        self.manifest = read_json(self.bundle_dir / "manifest.json")
        self.metadata = read_json(self.bundle_dir / "metadata.json")
        self.target_model = str(self.manifest.get("targetModel") or "")
        self.model_version = str(self.manifest.get("modelVersion") or "")
        if self.target_model != target_model:
            raise ValueError(f"manifest targetModel {self.target_model!r} does not match {target_model!r}")
        if self.model_version != model_version:
            raise ValueError(f"manifest modelVersion {self.model_version!r} does not match {model_version!r}")
        # Distinguish "field missing" from "fields disagree" so the load failure
        # log line tells the operator exactly which file is broken.
        manifest_backend = self.manifest.get("backend")
        metadata_backend = self.metadata.get("backend")
        if not manifest_backend:
            raise ValueError("manifest.json is missing the 'backend' field")
        if not metadata_backend:
            raise ValueError("metadata.json is missing the 'backend' field")
        if manifest_backend != metadata_backend:
            raise ValueError(
                f"manifest backend {manifest_backend!r} does not match metadata backend {metadata_backend!r}"
            )
        self.backend = str(manifest_backend)
        if self.backend not in {"xgboost", "lightgbm"}:
            raise ValueError(f"unsupported backend {self.backend!r}")
        self.feature_columns = list(self.metadata.get("featureColumns") or FEATURE_COLUMNS)
        self.models = self._load_models()

    def predict(self, target_model: str, inputs: list[PredictInput]) -> list[PredictOutput]:
        if target_model != self.target_model:
            raise FailedPreconditionError(
                f"request targetModel {target_model!r} does not match loaded artifact targetModel {self.target_model!r}"
            )
        outputs: list[PredictOutput] = []
        for item in inputs:
            output = self._predict_one(item)
            if output is not None:
                outputs.append(output)
        return outputs

    def _load_models(self) -> dict[str, Any]:
        promoted = self.manifest.get("promotedSlots") or []
        slot_files = self.manifest.get("slotFiles") or {}
        models: dict[str, Any] = {}
        for slot in promoted:
            relative_path = slot_files.get(slot)
            if not relative_path:
                raise ValueError(f"promoted slot {slot!r} is missing a slot file entry in manifest.json")
            model_path = self.bundle_dir / relative_path
            # Pre-check the file before handing it to the backend so the
            # "file missing" failure carries the slot name and full path in
            # the load log rather than the backend's generic IOError.
            if not model_path.is_file():
                raise ValueError(
                    f"promoted slot {slot!r} backend file does not exist on disk: {model_path}"
                )
            if self.backend == "xgboost":
                import xgboost as xgb

                booster = xgb.Booster()
                booster.load_model(str(model_path))
                models[slot] = booster
            else:
                import lightgbm as lgb

                models[slot] = lgb.Booster(model_file=str(model_path))
        return models

    def _predict_one(self, item: PredictInput) -> PredictOutput | None:
        feature_row = feature_row_for_input(input_to_dict(item), self.feature_columns)
        if item.pod_type == POD_TYPE_AGGREGATE:
            ttft_slot = slot_name(MODE_AGGREGATE, TARGET_TTFT, item.num_request_waiting)
            tpot_slot = slot_name(MODE_AGGREGATE, TARGET_TPOT, item.num_request_waiting)
            if ttft_slot not in self.models or tpot_slot not in self.models:
                return None
            ttft = self._predict_slot(ttft_slot, feature_row)
            tpot = self._predict_slot(tpot_slot, feature_row)
        elif item.pod_type == POD_TYPE_PREFILL:
            ttft_slot = slot_name(MODE_DISAGG, TARGET_TTFT, item.num_request_waiting)
            if ttft_slot not in self.models:
                return None
            ttft = self._predict_slot(ttft_slot, feature_row)
            tpot = 0.0
        elif item.pod_type == POD_TYPE_DECODE:
            tpot_slot = slot_name(MODE_DISAGG, TARGET_TPOT, item.num_request_waiting)
            if tpot_slot not in self.models:
                return None
            ttft = 0.0
            tpot = self._predict_slot(tpot_slot, feature_row)
        else:
            return None
        return PredictOutput(
            input_id=item.input_id,
            server_ip=item.server_ip,
            predicted_ttft_millis=max(float(ttft), 0.0),
            predicted_tpot_millis=max(float(tpot), 0.0),
        )

    def _predict_slot(self, slot: str, feature_row: list[float]) -> float:
        matrix = np.asarray([feature_row], dtype=float)
        if self.backend == "xgboost":
            import xgboost as xgb

            return float(self.models[slot].predict(xgb.DMatrix(matrix))[0])
        return float(self.models[slot].predict(matrix)[0])


def input_to_dict(item: PredictInput) -> dict[str, Any]:
    return {
        "inputId": item.input_id,
        "podType": item.pod_type,
        "inputTokenLength": item.input_token_length,
        "prefixCacheScore": item.prefix_cache_score,
        "numRequestWaiting": item.num_request_waiting,
        "numRequestRunning": item.num_request_running,
        "kvCacheUsage": item.kv_cache_usage,
        "inflightTokens": item.inflight_tokens,
        "hbmUtilization": item.hbm_utilization,
        "aiCoreUtilization": item.ai_core_utilization,
        "bandwidthUtilization": item.bandwidth_utilization,
        "serverIP": item.server_ip,
    }


def read_json(path: Path) -> dict[str, Any]:
    with path.open("r", encoding="utf-8") as handle:
        return json.load(handle)
