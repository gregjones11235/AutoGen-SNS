# ── Stage 1: Build ────────────────────────────────────────────────────────────
FROM golang:1.21-alpine AS builder

RUN apk add --no-cache gcc musl-dev

WORKDIR /app
COPY go.mod go.sum ./
RUN go mod download

COPY . .
# ← 修复：用 go build . 而不是 go build ./main.go
# go build ./main.go 只编译单个文件，types.go 和 postcleanup_controller.go 会被忽略
RUN CGO_ENABLED=0 GOOS=linux go build -o postcleanup-controller .

# ── Stage 2: Runtime ──────────────────────────────────────────────────────────
FROM alpine:3.19

RUN apk add --no-cache ca-certificates tzdata

WORKDIR /app
COPY --from=builder /app/postcleanup-controller .

EXPOSE 8082 8083

RUN addgroup -S appgroup && adduser -S appuser -G appgroup
USER appuser

ENTRYPOINT ["./postcleanup-controller"]
