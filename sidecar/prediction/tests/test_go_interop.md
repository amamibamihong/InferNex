# Go/Python Prediction Interop Smoke

The Go client and Python sidecar share `api/prediction/v1/prediction.proto`.

```bash
cd sidecar/prediction
uv sync --extra test
uv run prediction-sidecar --mock --socket-path /tmp/hermes-prediction-test.sock
```

In another shell:

```bash
go test ./pkg/epp/framework/plugins/requestcontrol/dataproducer/prediction -run TestGRPCPredictorClientPredictsOverUDS
```

The checked-in automated coverage is split between:

- `pkg/epp/framework/plugins/requestcontrol/dataproducer/prediction/grpc_client_test.go` for the Go UDS gRPC client contract.
- `sidecar/prediction/tests/test_app_smoke.py` for the Python UDS gRPC sidecar contract.
