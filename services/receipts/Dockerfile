FROM golang:1.27-alpine AS build
WORKDIR /src
COPY go.mod go.sum ./
RUN go mod download
COPY internal/config ./internal/config
COPY internal/grpcserver ./internal/grpcserver
COPY gen/receipt ./gen/receipt
COPY internal/receipt ./internal/receipt
COPY services/receipts ./services/receipts
RUN --mount=type=cache,target=/root/.cache/go-build CGO_ENABLED=0 go build -trimpath -ldflags="-s -w" -o /out/receipts ./services/receipts

FROM alpine:3.23
COPY --from=build /out/receipts /app/receipts
USER 10001:10001
EXPOSE 9090
HEALTHCHECK --interval=3s --timeout=2s --retries=12 CMD ["nc", "-z", "127.0.0.1", "9090"]
CMD ["/app/receipts"]
