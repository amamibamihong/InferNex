# Copyright (c) 2024 Huawei Technologies Co., Ltd.
# openFuyao is licensed under Mulan PSL v2.
# You can use this software according to the terms and conditions of the Mulan PSL v2.
# You may obtain a copy of Mulan PSL v2 at:
#         http://license.coscl.org.cn/MulanPSL2
# THIS SOFTWARE IS PROVIDED ON AN "AS IS" BASIS, WITHOUT WARRANTIES OF ANY KIND,
# EITHER EXPRESS OR IMPLIED, INCLUDING BUT NOT LIMITED TO NON-INFRINGEMENT,
# MERCHANTABILITY OR FIT FOR A PARTICULAR PURPOSE.
# See the Mulan PSL v2 for more details.

"""Executable entrypoint for the prediction gRPC sidecar."""

from __future__ import annotations

import argparse
import asyncio
import contextlib
import logging
import signal
from pathlib import Path

import grpc
from grpc_health.v1 import health_pb2, health_pb2_grpc
from grpc_health.v1._async import HealthServicer

from proto import prediction_pb2_grpc as pb_grpc
from runtime.artifact_predictor import ArtifactPredictor
from runtime.mock_predictor import MockPredictor
from runtime.predictor import FailedPreconditionError
from transport.grpc_service import PredictionServiceServicer

DEFAULT_SOCKET_PATH = "/var/run/hermes/prediction.sock"
DEFAULT_MAX_MESSAGE_SIZE = 16 * 1024 * 1024
SERVICE_NAME = "hermes.prediction.v1.PredictionService"
SHUTDOWN_GRACE_SECONDS = 5


class FailedPredictor:
    model_version = ""

    def __init__(self, reason: str) -> None:
        self._reason = reason

    def predict(self, target_model, inputs):  # noqa: ANN001
        del target_model, inputs
        raise FailedPreconditionError(self._reason)


def parse_args() -> argparse.Namespace:
    parser = argparse.ArgumentParser(description="Hermes prediction gRPC sidecar")
    parser.add_argument("--socket-path", default=DEFAULT_SOCKET_PATH)
    parser.add_argument("--max-message-size", type=int, default=DEFAULT_MAX_MESSAGE_SIZE)
    parser.add_argument("--log-level", default="INFO")
    parser.add_argument("--artifact-root", default="")
    parser.add_argument("--target-model", default="")
    parser.add_argument("--model-version", default="")
    parser.add_argument("--mock", action="store_true")
    parser.add_argument("--mock-ttft-ms", type=float, default=10.0)
    parser.add_argument("--mock-tpot-ms", type=float, default=1.0)
    return parser.parse_args()


def build_predictor(args: argparse.Namespace):
    artifact_requested = bool(args.artifact_root or args.target_model or args.model_version) and not args.mock
    if not artifact_requested:
        return MockPredictor(args.mock_ttft_ms, args.mock_tpot_ms), True
    try:
        predictor = ArtifactPredictor(
            artifact_root=Path(args.artifact_root),
            target_model=args.target_model,
            model_version=args.model_version,
        )
        return predictor, True
    except Exception as exc:  # pragma: no cover - exercised through app smoke
        logging.exception("failed to load prediction artifact bundle")
        return FailedPredictor(f"artifact bundle cannot be loaded: {exc}"), False


async def serve(args: argparse.Namespace) -> None:
    socket_path = Path(args.socket_path)
    socket_path.parent.mkdir(parents=True, exist_ok=True)
    with contextlib.suppress(FileNotFoundError):
        socket_path.unlink()

    predictor, serving = build_predictor(args)
    server = grpc.aio.server(
        options=[
            ("grpc.max_send_message_length", args.max_message_size),
            ("grpc.max_receive_message_length", args.max_message_size),
        ]
    )
    pb_grpc.add_PredictionServiceServicer_to_server(PredictionServiceServicer(predictor), server)
    health = HealthServicer()
    health_pb2_grpc.add_HealthServicer_to_server(health, server)
    await health.set(
        SERVICE_NAME,
        health_pb2.HealthCheckResponse.SERVING
        if serving
        else health_pb2.HealthCheckResponse.NOT_SERVING,
    )
    server.add_insecure_port(f"unix:{socket_path}")
    await server.start()

    # Kubernetes sends SIGTERM on pod termination; default asyncio.run only
    # catches SIGINT, so without explicit SIGTERM handling the grace period is
    # wasted in a hard kill. Treat both signals as a request to flip the stop
    # event and let the finally block drive ordered shutdown. We track which
    # signals we successfully installed so we can remove them cleanly even
    # when the test event loop refuses one (Windows / restricted env).
    loop = asyncio.get_running_loop()
    stop_event = asyncio.Event()
    installed_signals: list[signal.Signals] = []

    def _request_shutdown(sig: signal.Signals) -> None:
        logging.info("received %s, initiating prediction sidecar shutdown", sig.name)
        stop_event.set()

    for sig in (signal.SIGINT, signal.SIGTERM):
        try:
            loop.add_signal_handler(sig, _request_shutdown, sig)
            installed_signals.append(sig)
        except (NotImplementedError, RuntimeError):
            # Best-effort: signal handlers may be unsupported on the current
            # platform or already owned by the test harness's event loop.
            pass

    try:
        await stop_event.wait()
    finally:
        for sig in installed_signals:
            with contextlib.suppress(NotImplementedError, RuntimeError, ValueError):
                loop.remove_signal_handler(sig)
        await server.stop(grace=SHUTDOWN_GRACE_SECONDS)
        with contextlib.suppress(FileNotFoundError):
            socket_path.unlink()


def main() -> None:
    args = parse_args()
    logging.basicConfig(level=getattr(logging, args.log_level.upper(), logging.INFO))
    asyncio.run(serve(args))


if __name__ == "__main__":
    main()
