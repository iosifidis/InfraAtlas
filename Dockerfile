# Stage 1: Build the static Go binary
FROM golang:1.25-alpine AS builder

WORKDIR /build

# Copy dependency files
COPY go.mod go.sum ./
RUN go mod download

# Copy the rest of the application source code
COPY . .

# Compile a static binary without CGO dependency
RUN CGO_ENABLED=0 GOOS=linux go build -ldflags="-s -w" -o /infraatlas ./cmd/infraatlas

# Stage 2: Create a minimal production image
FROM alpine:3.21

# Install certificates, timezone data, su-exec for privilege drop, and wget for healthcheck
RUN apk --no-cache add ca-certificates tzdata su-exec wget

WORKDIR /app

# Copy the static binary and entrypoint script
COPY --from=builder /infraatlas /usr/local/bin/infraatlas
COPY entrypoint.sh /usr/local/bin/entrypoint.sh

RUN chmod +x /usr/local/bin/entrypoint.sh && mkdir -p /app/data /app/data/backups

# Expose default port
EXPOSE 8080

HEALTHCHECK --interval=30s --timeout=5s --start-period=10s --retries=3 \
    CMD wget -qO- "http://127.0.0.1:${PORT:-8080}/health" >/dev/null || exit 1

ENTRYPOINT ["/usr/local/bin/entrypoint.sh"]
