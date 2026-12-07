FROM golang:1.27.3-alpine AS builder

RUN apk add --no-cache ca-certificates
WORKDIR /src
COPY go.mod go.sum ./
RUN go mod download
COPY . .

RUN CGO_ENABLED=0 GOOS=linux GOARCH=amd64 \
    go build -trimpath -ldflags="-s -w" -o /out/resource .

FROM alpine:3.22
RUN apk add --no-cache ca-certificates tzdata \
    && addgroup -S app \
    && adduser -S -G app -h /home/app app \
    && mkdir -p /app/data \
    && chown -R app:app /app

WORKDIR /app
COPY --from=builder /out/resource /usr/local/bin/resource

ENV RESOURCE_PORT=8081 \
    RESOURCE_REGISTRY_FILE=/app/data/resources.json

VOLUME ["/app/data"]
USER app
EXPOSE 8081
ENTRYPOINT ["/usr/local/bin/resource"]
