# Copyright (c) 2024 Huawei Technologies Co., Ltd.
# openFuyao is licensed under Mulan PSL v2.
# You can use this software according to the terms and conditions of the Mulan PSL v2.
# You may obtain a copy of Mulan PSL v2 at:
#         http://license.coscl.org.cn/MulanPSL2
# THIS SOFTWARE IS PROVIDED ON AN "AS IS" BASIS, WITHOUT WARRANTIES OF ANY KIND,
# EITHER EXPRESS OR IMPLIED, INCLUDING BUT NOT LIMITED TO NON-INFRINGEMENT,
# MERCHANTABILITY OR FIT FOR A PARTICULAR PURPOSE.
# See the Mulan PSL v2 for more details.

"""Training evaluation metrics."""

from __future__ import annotations

import numpy as np


def regression_metrics(labels: np.ndarray, predictions: np.ndarray, quantile: float) -> dict[str, float]:
    if len(labels) == 0:
        return {"pinballLoss": 0.0, "coverage": 0.0, "violationRate": 0.0, "mae": 0.0, "rmse": 0.0}
    errors = labels - predictions
    pinball = np.maximum(quantile * errors, (quantile - 1.0) * errors)
    coverage = float(np.mean(labels <= predictions))
    mae = float(np.mean(np.abs(errors)))
    rmse = float(np.sqrt(np.mean(np.square(errors))))
    return {
        "pinballLoss": float(np.mean(pinball)),
        "coverage": coverage,
        "violationRate": 1.0 - coverage,
        "mae": mae,
        "rmse": rmse,
    }
