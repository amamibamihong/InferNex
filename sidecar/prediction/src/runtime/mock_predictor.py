# Copyright (c) 2024 Huawei Technologies Co., Ltd.
# openFuyao is licensed under Mulan PSL v2.
# You can use this software according to the terms and conditions of the Mulan PSL v2.
# You may obtain a copy of Mulan PSL v2 at:
#         http://license.coscl.org.cn/MulanPSL2
# THIS SOFTWARE IS PROVIDED ON AN "AS IS" BASIS, WITHOUT WARRANTIES OF ANY KIND,
# EITHER EXPRESS OR IMPLIED, INCLUDING BUT NOT LIMITED TO NON-INFRINGEMENT,
# MERCHANTABILITY OR FIT FOR A PARTICULAR PURPOSE.
# See the Mulan PSL v2 for more details.

"""Constant-value mock predictor."""

from __future__ import annotations

from domain.models import PredictInput, PredictOutput


class MockPredictor:
    def __init__(self, ttft_millis: float, tpot_millis: float, model_version: str = "mock") -> None:
        self._ttft_millis = ttft_millis
        self._tpot_millis = tpot_millis
        self.model_version = model_version

    def predict(self, target_model: str, inputs: list[PredictInput]) -> list[PredictOutput]:
        del target_model
        return [
            PredictOutput(
                input_id=item.input_id,
                server_ip=item.server_ip,
                predicted_ttft_millis=self._ttft_millis,
                predicted_tpot_millis=self._tpot_millis,
            )
            for item in inputs
        ]
