FROM golang:1.24.5 AS builder
ARG TARGETOS=linux
ARG TARGETARCH=arm64
WORKDIR /src

# 缓存依赖（仅当go.mod/go.sum变更时重新下载）
COPY go.mod go.sum ./
RUN go mod download

# 复制源码并编译（静态二进制，无外部依赖）
COPY . .
RUN CGO_ENABLED=0 GOOS=$TARGETOS GOARCH=$TARGETARCH \
    go build -trimpath -ldflags "-s -w" -o /out/hermes-router ./cmd


# 运行阶段：用轻量基础镜像，适配鲲鹏环境
FROM openeuler/openeuler:22.03-lts-sp3
WORKDIR /app

# 仅复制编译好的二进制（减少镜像体积）
COPY --from=builder /out/hermes-router .

# 复制配置文件
COPY config/ /app/config/

# 环境变量与端口（必需配置）
ENV GIN_MODE=release
EXPOSE 8099

# 安全运行：创建非root用户（欧拉镜像默认无nonroot，手动创建）
RUN useradd -m appuser
USER appuser

# 启动命令
ENTRYPOINT ["./hermes-router"]