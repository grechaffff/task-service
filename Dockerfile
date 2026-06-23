# --- build stage ---
FROM golang:1.25-alpine AS builder

WORKDIR /app

COPY go.mod go.sum ./
RUN go mod download

COPY . .
RUN CGO_ENABLED=0 GOOS=linux go build -o /bin/api ./cmd/api

# --- run stage ---
FROM alpine:3.20

RUN adduser -D -u 10001 appuser
WORKDIR /app

COPY --from=builder /bin/api /app/api
COPY config.yaml /app/config.yaml
COPY migrations /app/migrations

USER appuser
EXPOSE 8080

ENTRYPOINT ["/app/api"]
