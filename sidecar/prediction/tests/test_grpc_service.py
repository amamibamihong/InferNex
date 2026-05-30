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

import os
import shutil
import sys
import tempfile
from pathlib import Path

import grpc
import pytest

ROOT = Path(__file__).resolve().parents[1]
sys.path.insert(0, str(ROOT / "src"))
sys.path.insert(0, str(ROOT / "src" / "proto"))

from proto import prediction_pb2 as pb
from proto import prediction_pb2_grpc as pb_grpc
from runtime.mock_predictor import MockPredictor
from transport.grpc_service import PredictionServiceServicer


@pytest.mark.asyncio
async def test_mock_predictor_outputs_and_omits_invalid_rows() -> None:
    socket_path, server = await start_server(MockPredictor(12.0, 0.8))
    try:
        async with grpc.aio.insecure_channel(f"unix:{socket_path}") as channel:
            stub = pb_grpc.PredictionServiceStub(channel)
            response = await stub.Predict(
                pb.PredictRequest(
                    target_model="test-model",
                    inputs=[
                        pb.PredictInput(input_id=0, pod_type="aggregate", server_ip="10.0.0.1"),
                        pb.PredictInput(input_id=1, pod_type="bogus", server_ip="10.0.0.2"),
                    ],
                )
            )
    finally:
        await stop_server(server, socket_path)

    assert len(response.outputs) == 1
    assert response.outputs[0].input_id == 0
    assert response.outputs[0].predicted_ttft_millis == 12.0
    assert response.outputs[0].predicted_tpot_millis == 0.8
    assert response.metadata.omitted_inputs == 1


@pytest.mark.asyncio
async def test_empty_target_model_is_invalid_argument() -> None:
    socket_path, server = await start_server(MockPredictor(12.0, 0.8))
    try:
        async with grpc.aio.insecure_channel(f"unix:{socket_path}") as channel:
            stub = pb_grpc.PredictionServiceStub(channel)
            with pytest.raises(grpc.aio.AioRpcError) as exc_info:
                await stub.Predict(pb.PredictRequest(inputs=[pb.PredictInput(input_id=0, pod_type="aggregate")]))
    finally:
        await stop_server(server, socket_path)

    assert exc_info.value.code() == grpc.StatusCode.INVALID_ARGUMENT


async def start_server(predictor):
    temp_dir = tempfile.mkdtemp(prefix="hp-", dir="/tmp")
    socket_path = os.path.join(temp_dir, "p.sock")
    server = grpc.aio.server()
    pb_grpc.add_PredictionServiceServicer_to_server(PredictionServiceServicer(predictor), server)
    server.add_insecure_port(f"unix:{socket_path}")
    await server.start()
    return socket_path, server


async def stop_server(server, socket_path: str) -> None:
    await server.stop(grace=None)
    shutil.rmtree(os.path.dirname(socket_path), ignore_errors=True)
