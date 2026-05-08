# ─────────────────────────────────────────
# Stage 1: Builder
# 只用来编译，不会进入最终镜像
# ─────────────────────────────────────────
FROM golang:1.25-alpine AS builder

# 安装 gcc（部分 go 依赖需要 cgo）
RUN apk add --no-cache gcc musl-dev

WORKDIR /app

# 先只复制依赖文件，利用 Docker 层缓存
# 只要 go.mod/go.sum 没变，这一层不会重新执行
COPY go.mod go.sum ./
RUN go mod download

# 再复制源码并编译
COPY . .
RUN CGO_ENABLED=0 GOOS=linux go build -o socialai-server ./main.go

# ─────────────────────────────────────────
# Stage 2: Runtime
# 只有编译产物 + 最小系统，镜像约 10MB
# ─────────────────────────────────────────
FROM alpine:3.19

# 添加 CA 证书（访问 GCS/ES 的 HTTPS 需要）
RUN apk add --no-cache ca-certificates tzdata

WORKDIR /app

# 从 builder 拷贝编译好的二进制
COPY --from=builder /app/socialai-server .

# 声明端口（文档用途，不强制映射）
EXPOSE 8080

# 用非 root 用户运行，提升安全性
RUN addgroup -S appgroup && adduser -S appuser -G appgroup
USER appuser

ENTRYPOINT ["./socialai-server"]
