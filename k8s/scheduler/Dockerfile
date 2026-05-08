# Multi-stage build：
#   stage 1 用 golang 镜像编译静态二进制
#   stage 2 用 distroless 跑——体积小、攻击面小
FROM golang:1.23 AS builder

WORKDIR /workspace
COPY go.mod go.sum* ./
RUN go mod download

COPY *.go ./
# 静态编译：CGO_ENABLED=0 + -ldflags 去掉调试符号缩小体积
RUN CGO_ENABLED=0 GOOS=linux go build \
    -ldflags="-s -w" \
    -o /workload-scheduler .

FROM gcr.io/distroless/static:nonroot
COPY --from=builder /workload-scheduler /workload-scheduler
USER 65532:65532
ENTRYPOINT ["/workload-scheduler"]
