# Copyright (c) 2024 Huawei Technologies Co., Ltd.
# openFuyao is licensed under Mulan PSL v2.
# You can use this software according to the terms and conditions of the Mulan PSL v2.
# You may obtain a copy of Mulan PSL v2 at:
#         http://license.coscl.org.cn/MulanPSL2
# THIS SOFTWARE IS PROVIDED ON AN "AS IS" BASIS, WITHOUT WARRANTIES OF ANY KIND,
# EITHER EXPRESS OR IMPLIED, INCLUDING BUT NOT LIMITED TO NON-INFRINGEMENT,
# MERCHANTABILITY OR FIT FOR A PARTICULAR PURPOSE.
# See the Mulan PSL v2 for more details.

"""Feature engineering for training and runtime prediction."""

from __future__ import annotations

import numpy as np

from domain.models import TrainingSample
from schema import FEATURE_COLUMNS


def feature_row_for_input(prediction_input: dict, columns: list[str] | None = None) -> list[float]:
    engineered = dict(prediction_input)
    prefix = float(engineered.get("prefixCacheScore") or 0.0)
    input_tokens = float(engineered.get("inputTokenLength") or 0.0)
    waiting = int(engineered.get("numRequestWaiting") or 0)
    kv_usage = float(engineered.get("kvCacheUsage") or 0.0)
    engineered["effectiveInputTokens"] = input_tokens * max(0.0, 1.0 - prefix)
    # prefixCacheBucket: 4 buckets with [lo, hi) boundaries per spec — 0: [0,0.25), 1: [0.25,0.5), 2: [0.5,0.75), 3: [0.75,1.0].
    engineered["prefixCacheBucket"] = bucket(prefix, [0.25, 0.5, 0.75])
    # queueBucket: 5 buckets per spec — 0: waiting==0, 1: 1-2, 2: 3-5, 3: 6-10, 4: >=11.
    engineered["queueBucket"] = bucket(float(waiting), [1.0, 3.0, 6.0, 11.0])
    # kvCacheUsageBucket: spec uses min(19, int(kvCacheUsage*20)) — 20 buckets across [0,1].
    engineered["kvCacheUsageBucket"] = float(min(19, max(0, int(kv_usage * 20))))
    return [float(engineered.get(column, 0.0)) for column in (columns or FEATURE_COLUMNS)]


def matrix_for_samples(samples: list[TrainingSample], columns: list[str] | None = None) -> np.ndarray:
    return np.asarray([feature_row_for_input(sample.prediction_input, columns) for sample in samples], dtype=float)


def labels_for_samples(samples: list[TrainingSample]) -> np.ndarray:
    return np.asarray([sample.label for sample in samples], dtype=float)


def bucket(value: float, thresholds: list[float]) -> float:
    """Return the index `i` of the first threshold satisfying `value < thresholds[i]`.

    Encodes spec [lo, hi) bucket semantics: a value equal to `thresholds[i]`
    belongs to bucket `i+1`, not bucket `i`. Returns `len(thresholds)` for
    values past the last threshold.
    """
    for index, threshold in enumerate(thresholds):
        if value < threshold:
            return float(index)
    return float(len(thresholds))
