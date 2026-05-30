# syntax=docker/dockerfile:latest

#######################################################################
# Copyright (c) 2024 Huawei Technologies Co., Ltd.
# openFuyao is licensed under Mulan PSL v2.
# You can use this software according to the terms and conditions of the Mulan PSL v2.
# You may obtain a copy of Mulan PSL v2 at:
#          http://license.coscl.org.cn/MulanPSL2
# THIS SOFTWARE IS PROVIDED ON AN "AS IS" BASIS, WITHOUT WARRANTIES OF ANY KIND,
# EITHER EXPRESS OR IMPLIED, INCLUDING BUT NOT LIMITED TO NON-INFRINGEMENT,
# MERCHANTABILITY OR FIT FOR A PARTICULAR PURPOSE.
# See the Mulan PSL v2 for more details.
#######################################################################

FROM --platform=$BUILDPLATFORM quay.io/projectquay/golang:1.25 AS builder
ARG TARGETOS=linux
ARG TARGETARCH=arm64
ARG COMMIT_SHA
ARG COMMIT=unknown
ARG BUILD_REF=unknown

WORKDIR /workspace

COPY go.mod go.sum ./
RUN --mount=type=cache,target=/go/pkg/mod \
    go mod download

# Copy the build inputs needed by ./cmd/epp.
COPY api/ ./api/
COPY cmd/ ./cmd/
COPY pkg/ ./pkg/

ENV CGO_ENABLED=0

RUN --mount=type=cache,target=/go/pkg/mod \
    --mount=type=cache,target=/root/.cache/go-build \
    mkdir -p /out && \
    GOOS=${TARGETOS} \
    GOARCH=${TARGETARCH} \
    go build \
        -trimpath \
        -buildvcs=false \
        -o /out/epp \
        -ldflags="-s -w \
        -X sigs.k8s.io/gateway-api-inference-extension/version.CommitSHA=${COMMIT_SHA} \
        -X sigs.k8s.io/gateway-api-inference-extension/version.BuildRef=${BUILD_REF}" \
        ./cmd/epp


FROM registry.access.redhat.com/ubi9/ubi-minimal:latest
WORKDIR /app

COPY --from=builder /out/epp /app/epp

USER 65532:65532

# expose gRPC, health and metrics ports
EXPOSE 9002 9003 9090

ENTRYPOINT ["/app/epp"]