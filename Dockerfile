# syntax=docker/dockerfile:1

# ================= Stage 1: Build static Go binary =================
FROM golang:alpine AS builder

ARG GOPROXY=https://proxy.golang.org,direct
ENV CGO_ENABLED=0 \
    GOTOOLCHAIN=auto \
    GOPROXY=${GOPROXY}

WORKDIR /src

COPY go.mod go.sum ./
RUN go mod download

COPY . .
RUN go build -trimpath -ldflags="-s -w" -o /out/vitoolbox .

# ================= Stage 2: Minimal hardened runtime =================
FROM alpine:3.21

RUN apk add --no-cache ca-certificates tzdata su-exec && \
    addgroup -g 10001 -S vitoolbox && \
    adduser -u 10001 -S -G vitoolbox -h /app vitoolbox && \
    mkdir -p /data && chown -R vitoolbox:vitoolbox /app /data

WORKDIR /app
COPY --from=builder /out/vitoolbox /app/vitoolbox
COPY docker-entrypoint.sh /usr/local/bin/docker-entrypoint.sh
RUN chmod +x /usr/local/bin/docker-entrypoint.sh

ENV TZ=Asia/Shanghai \
    VITOOLBOX_ADDR=:8090 \
    VITOOLBOX_DATA_DIR=/data \
    VITOOLBOX_MAX_FILE_MB=100

VOLUME ["/data"]
EXPOSE 8090

HEALTHCHECK --interval=30s --timeout=3s --start-period=5s --retries=3 \
  CMD ["/app/vitoolbox", "-healthcheck"]

ENTRYPOINT ["docker-entrypoint.sh"]
CMD ["/app/vitoolbox"]
