# Stage 1: Build Vue 3 web UI
FROM node:24-bookworm-slim AS web-builder
WORKDIR /src/web
COPY web/package.json web/package-lock.json ./
RUN npm ci
COPY web/ ./
RUN npm run build

# Stage 2: Build Go + SQLite single binary with embedded Vue UI & offline readers
FROM golang:1.24-bookworm AS go-builder
WORKDIR /src/server
COPY server/go.mod server/go.sum ./
RUN go mod download
COPY server/ ./
COPY --from=web-builder /src/server/webdist/ ./webdist/
RUN CGO_ENABLED=0 GOOS=linux GOARCH=amd64 go build -trimpath -ldflags="-s -w" -o /voiletbook-server .

# Stage 3: Minimal runtime image
FROM debian:trixie-slim
RUN apt-get update && apt-get install -y --no-install-recommends ca-certificates tzdata poppler-utils poppler-data fonts-wqy-microhei \
    && rm -rf /var/lib/apt/lists/*
WORKDIR /app
COPY --from=go-builder /voiletbook-server /app/voiletbook-server
RUN mkdir -p /app/db

ENV PORT=8080 \
    DB_DIR=/app/db \
    ADMIN_USERNAME=admin \
    ADMIN_PASSWORD=admin123 \
    ADMIN_EMAIL=admin@voiletbook.local

VOLUME ["/app/db"]
EXPOSE 8080
ENTRYPOINT ["/app/voiletbook-server"]
