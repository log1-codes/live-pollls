# Build stage: compile a static Go binary.
FROM golang:1.23-alpine AS builder

WORKDIR /app

# Install git/ca-certificates for module fetching and TLS roots if needed.
RUN apk add --no-cache ca-certificates git

# Download dependencies first for better layer caching.
COPY go.mod go.sum ./
RUN go mod download

# Copy the rest of the source and build.
COPY . .

# CGO disabled produces a static binary suitable for a minimal alpine image.
# GOTOOLCHAIN=auto allows the builder to fetch the toolchain declared by go.mod.
ENV CGO_ENABLED=0 \
    GOOS=linux \
    GOTOOLCHAIN=auto

RUN go build -trimpath -ldflags="-s -w" -o /app/server ./cmd/server

# Runtime stage: small image with only the binary and CA certificates.
FROM alpine:3.20

WORKDIR /app

RUN apk add --no-cache ca-certificates tzdata \
    && adduser -D -H -u 10001 appuser

COPY --from=builder /app/server /app/server

# The server reads PORT from the environment (default: 8080).
ENV PORT=8080
EXPOSE 8080

USER appuser

CMD ["/app/server"]
