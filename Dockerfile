# Build stage. Set GO_IMAGE to match the "go" line in your go.mod (for example golang:1.27-alpine).
ARG GO_IMAGE=golang:alpine
FROM ${GO_IMAGE} AS build
WORKDIR /src
COPY go.mod go.sum ./
RUN go mod download
COPY . .
RUN CGO_ENABLED=0 go build -trimpath -o /out/server ./cmd/server

# Run stage: small image, non-root user.
FROM alpine:3.20
RUN apk add --no-cache ca-certificates tzdata && adduser -D -u 10001 app
WORKDIR /app
COPY --from=build /out/server /app/server
# templates, static files and migrations are read from disk at runtime
COPY internal/web /app/internal/web
COPY internal/database/migrations /app/internal/database/migrations
RUN mkdir -p /app/uploads && chown -R app:app /app/uploads
USER app
EXPOSE 8080
HEALTHCHECK --interval=30s --timeout=3s --start-period=20s CMD wget -qO- http://127.0.0.1:8080/healthz || exit 1
CMD ["/app/server"]
