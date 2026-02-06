# Build stage
FROM golang:1.21-alpine AS builder

# Security: Install ca-certificates and git for HTTPS
RUN apk --no-cache add ca-certificates git

WORKDIR /app

# Copy go mod files first for layer caching
COPY go.mod go.sum* ./
RUN go mod download

# Copy source code
COPY . .

# Build binaries with security flags
# - CGO_ENABLED=0: Static binary
# - -trimpath: Remove file system paths from binary
# - -ldflags: Strip debug info and disable DWARF
RUN CGO_ENABLED=0 GOOS=linux go build -trimpath -ldflags="-s -w" -o /healer ./cmd/healer
RUN CGO_ENABLED=0 GOOS=linux go build -trimpath -ldflags="-s -w" -o /chaos ./cmd/chaos

# Final stage - healer (using distroless for minimal attack surface)
FROM gcr.io/distroless/static:nonroot AS healer

WORKDIR /app

# Copy binary from builder
COPY --from=builder /healer /app/healer

# Use non-root user (distroless already runs as nonroot)
USER nonroot:nonroot

# Expose dashboard port
EXPOSE 8080

ENTRYPOINT ["/app/healer"]
CMD ["--mode=inference"]

# Final stage - chaos (using distroless)
FROM gcr.io/distroless/static:nonroot AS chaos

WORKDIR /app

COPY --from=builder /chaos /app/chaos

USER nonroot:nonroot

ENTRYPOINT ["/app/chaos"]
CMD ["--type=kill-random"]

# Alternative: Alpine-based image (if distroless doesn't work)
# Uncomment below if you need shell access for debugging
# FROM alpine:3.19 AS healer-alpine
# 
# RUN apk --no-cache add ca-certificates && \
#     adduser -D -u 10000 -g "" healer && \
#     mkdir -p /app /data && \
#     chown -R healer:healer /app /data
# 
# WORKDIR /app
# COPY --from=builder --chown=healer:healer /healer /app/healer
# 
# USER healer
# 
# ENTRYPOINT ["/app/healer"]
# CMD ["--mode=inference"]
