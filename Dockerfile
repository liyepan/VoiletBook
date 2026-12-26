# Stage 1: Build JetBrains Compose Multiplatform Web UI
FROM eclipse-temurin:21-jdk-jammy AS web-builder
WORKDIR /src
COPY gradlew gradlew.bat settings.gradle.kts build.gradle.kts gradle.properties ./
COPY gradle ./gradle
COPY composeApp ./composeApp
RUN chmod +x ./gradlew && ./gradlew :composeApp:jsBrowserDistribution --no-daemon

# Stage 2: Build Go + SQLite single binary with embedded Web UI & offline readers
FROM golang:1.24-bookworm AS go-builder
WORKDIR /src/server
COPY server/go.mod server/go.sum ./
RUN go mod download
COPY server ./
COPY --from=web-builder /src/composeApp/build/dist/js/productionExecutable/ ./webdist/
RUN rm -f ./webdist/*.map
RUN CGO_ENABLED=0 GOOS=linux GOARCH=amd64 go build -ldflags="-s -w" -o /voiletbook-server .

# Stage 3: Minimal runtime image (matching voiletmirrors style)
FROM debian:bookworm-slim
RUN apt-get update && apt-get install -y --no-install-recommends ca-certificates tzdata \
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
