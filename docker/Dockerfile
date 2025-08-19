# Multi-stage build for hermes-router

# ---- Build stage ----
FROM golang:1.24.5 AS builder

ARG TARGETOS=linux
ARG TARGETARCH=amd64

WORKDIR /src

# Cache modules first
COPY go.mod go.sum ./
RUN --mount=type=cache,target=/go/pkg/mod \
    go mod download

# Copy the rest of the source
COPY . .

# Build static binary
RUN --mount=type=cache,target=/go/build-cache \
    CGO_ENABLED=0 GOOS=$TARGETOS GOARCH=$TARGETARCH \
    go build -trimpath -ldflags "-s -w" -o /out/hermes-router ./cmd


# ---- Runtime stage ----
# Use distroless base with CA certificates for TLS
FROM gcr.io/distroless/base-debian12:nonroot

WORKDIR /app

# Copy binary
COPY --from=builder /out/hermes-router /app/hermes-router

# Default config (can be overridden by ConfigMap mount at /app/config)
COPY config/ /app/config/

# Environment
ENV GIN_MODE=release

# Service port
EXPOSE 8099

# Run as nonroot user provided by the base image
USER nonroot:nonroot

ENTRYPOINT ["/app/hermes-router"]

