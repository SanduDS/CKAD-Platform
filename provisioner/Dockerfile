# Build stage
FROM golang:1.21-alpine AS builder

WORKDIR /app

# Install dependencies
RUN apk add --no-cache git

# Copy go mod file
COPY go.mod ./

# Download dependencies
RUN go mod download || true
RUN go mod tidy || true

# Copy source code
COPY . .

# Tidy modules with all source
RUN go mod tidy

# Build the binary
RUN CGO_ENABLED=0 GOOS=linux go build -o /provisioner ./cmd/provisioner

# Runtime stage
FROM alpine:3.19

WORKDIR /app

# Install ca-certificates
RUN apk add --no-cache ca-certificates

# Copy binary from builder
COPY --from=builder /provisioner /app/provisioner

# Expose port
EXPOSE 8081

# Run the provisioner
CMD ["/app/provisioner"]
