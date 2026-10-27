# syntax=docker/dockerfile:1

# Build stage: CGO is required by the SQLite driver.
FROM golang:1.26.1-bookworm AS build

WORKDIR /src

COPY go.mod go.sum ./
RUN go mod download

COPY . .
RUN CGO_ENABLED=1 go build -trimpath -ldflags="-s -w" -o /out/goledger ./cmd/server

# Runtime stage: only the binary and a writable data directory.
FROM debian:bookworm-slim

RUN useradd --system --uid 10001 --create-home ledger \
    && mkdir -p /data \
    && chown ledger:ledger /data

COPY --from=build /out/goledger /usr/local/bin/goledger

USER ledger
WORKDIR /home/ledger

ENV SERVER_PORT=8080 \
    DB_PATH=/data/goledger.db \
    GIN_MODE=release

EXPOSE 8080
VOLUME ["/data"]

ENTRYPOINT ["/usr/local/bin/goledger"]
