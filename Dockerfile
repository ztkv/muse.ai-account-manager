# muse.ai 账号管理器 —— 多阶段构建（纯 Go 标准库，产物为静态二进制）
#
# 构建（默认 linux/amd64）：
#   docker build -t ztkv/muse-manager:latest .
# ARM64（如树莓派）：
#   docker buildx build --platform linux/arm64 -t ztkv/muse-manager:latest .
# 运行：
#   docker run -d --name muse-manager -p 8787:8787 \
#     -e MUSE_ACCESS_TOKEN=你的长随机串 \
#     -v "$(pwd)/data:/app/data" ztkv/muse-manager:latest
# 或直接用仓库里的 docker-compose.yml（配 .env）。

# ---------- 构建阶段 ----------
FROM golang:1.25-alpine AS build
WORKDIR /src
COPY go.mod ./
RUN go mod download
COPY . .
RUN CGO_ENABLED=0 GOOS=linux GOARCH=amd64 go build -trimpath -ldflags '-s -w' -o /out/muse-manager .

# ---------- 运行阶段 ----------
FROM alpine:3.20
# HTTPS 请求 muse.ai 需要 CA 证书；非 root 运行
RUN apk add --no-cache ca-certificates && \
    addgroup -S app && adduser -S app -G app
WORKDIR /app
COPY --from=build /out/muse-manager /app/muse-manager
RUN mkdir -p /app/data && chown -R app:app /app
USER app
# 容器内绑定 0.0.0.0，必须设置访问令牌（未设置时服务拒绝启动，fail-fast）
ENV MUSE_ACCESS_TOKEN=""
EXPOSE 8787
HEALTHCHECK --interval=30s --timeout=5s --start-period=10s --retries=3 \
  CMD wget -q -O /dev/null http://127.0.0.1:8787/api/health || exit 1
ENTRYPOINT ["/app/muse-manager", "serve", "-addr", "0.0.0.0:8787", "-data", "/app/data"]
