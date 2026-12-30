# syntax=docker/dockerfile:1

# ================= Stage 1: Build static Go binary =================
FROM --platform=$BUILDPLATFORM golang:alpine AS builder

ARG GOPROXY=https://proxy.golang.org,direct
ENV CGO_ENABLED=0 \
    GOTOOLCHAIN=auto \
    GOPROXY=${GOPROXY}

WORKDIR /src

COPY go.mod go.sum ./
RUN go mod download

COPY . .
ARG TARGETOS
ARG TARGETARCH
ARG VERSION=dev
RUN CGO_ENABLED=0 GOOS=${TARGETOS:-linux} GOARCH=${TARGETARCH:-amd64} go build -trimpath -ldflags="-s -w" -o /out/drop-relay .

# ================= Stage 2: Minimal hardened runtime =================
FROM alpine:3.21

RUN apk add --no-cache ca-certificates tzdata su-exec && \
    addgroup -g 10001 -S droprelay && \
    adduser -u 10001 -S -G droprelay -h /app droprelay && \
    mkdir -p /data && chown -R droprelay:droprelay /app /data

ARG VERSION=dev
LABEL org.opencontainers.image.title="DropRelay" \
      org.opencontainers.image.description="Self-hosted temporary file relay, image/text sharing, LAN P2P transfer & MCP server" \
      org.opencontainers.image.version="${VERSION}"

WORKDIR /app
COPY --from=builder /out/drop-relay /app/drop-relay
RUN ln -sf /app/drop-relay /app/vitoolbox
COPY docker-entrypoint.sh /usr/local/bin/docker-entrypoint.sh
RUN chmod +x /usr/local/bin/docker-entrypoint.sh

ENV TZ=Asia/Shanghai \
    VITOOLBOX_ADDR=:8090 \
    VITOOLBOX_DATA_DIR=/data \
    VITOOLBOX_MAX_FILE_MB=100

VOLUME ["/data"]
EXPOSE 8090

HEALTHCHECK --interval=30s --timeout=3s --start-period=5s --retries=3 \
  CMD ["/app/drop-relay", "-healthcheck"]

ENTRYPOINT ["docker-entrypoint.sh"]
CMD ["/app/drop-relay"]
