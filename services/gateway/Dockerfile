FROM golang:1.27-alpine AS build
WORKDIR /src
COPY go.mod go.sum ./
RUN go mod download
COPY docs/*.go ./docs/
COPY gen/orders ./gen/orders
COPY gen/shop ./gen/shop
COPY internal/auth ./internal/auth
COPY internal/config ./internal/config
COPY internal/models ./internal/models
COPY internal/orderpb ./internal/orderpb
COPY internal/routers ./internal/routers
COPY services/gateway ./services/gateway
RUN --mount=type=cache,target=/root/.cache/go-build CGO_ENABLED=0 go build -trimpath -ldflags="-s -w" -o /out/gateway ./services/gateway

FROM alpine:3.23
COPY --from=build /out/gateway /app/gateway
USER 10001:10001
EXPOSE 8080
HEALTHCHECK --interval=3s --timeout=2s --retries=12 CMD ["wget", "-qO-", "http://127.0.0.1:8080/health"]
CMD ["/app/gateway"]
