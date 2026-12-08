
# Build context: repository root

# Build Gateway
FROM golang:1.27.3-alpine AS builder

RUN apk add --no-cache ca-certificates git

WORKDIR /src
COPY . .

WORKDIR /src/gateway

RUN go mod download

RUN CGO_ENABLED=0 GOOS=linux GOARCH=amd64 \
    go build -trimpath -ldflags="-s -w" -o /out/gateway .

# Runtime
FROM debian:bookworm-slim

RUN apt-get update \
    && apt-get install -y --no-install-recommends \
        ca-certificates \
        tzdata \
    && rm -rf /var/lib/apt/lists/*

# Create application user
RUN useradd --system --create-home --home-dir /home/app app \
    && mkdir -p /home/app/.zerotrust \
    && chown -R app:app /home/app

WORKDIR /app

# Copy Gateway binary
COPY --from=builder --chown=app:app \
    /out/gateway /usr/local/bin/gateway

# Copy Cosmos CLI binary
COPY --chmod=755 bin/zerotrustd /usr/local/bin/zerotrustd

ENV GATEWAY_PORT=8080 \
    HOME=/home/app \
    ZEROTRUSTD_BIN=/usr/local/bin/zerotrustd

USER app

EXPOSE 8080

ENTRYPOINT ["/usr/local/bin/gateway"]
