FROM golang:1.27-alpine AS deps
WORKDIR /src
COPY go.mod go.sum ./
RUN go mod download

FROM deps AS build-init
COPY cmd/initkeys ./cmd/initkeys
RUN --mount=type=cache,target=/root/.cache/go-build CGO_ENABLED=0 go build -trimpath -ldflags="-s -w" -o /out/initkeys ./cmd/initkeys

FROM alpine:3.23 AS initkeys
RUN mkdir /keys /db-key && chown 10001:10001 /keys /db-key
COPY --from=build-init /out/initkeys /app/initkeys
USER 10001:10001
CMD ["/app/initkeys"]

FROM deps AS build-migrate
COPY internal/config ./internal/config
COPY internal/models ./internal/models
COPY services/orders/app/database/postgres ./services/orders/app/database/postgres
COPY init ./init
COPY cmd/migrate ./cmd/migrate
RUN --mount=type=cache,target=/root/.cache/go-build CGO_ENABLED=0 go build -trimpath -ldflags="-s -w" -o /out/migrate ./cmd/migrate

FROM alpine:3.23 AS migrate
COPY --from=build-migrate /out/migrate /app/migrate
USER 10001:10001
ENTRYPOINT ["/app/migrate"]
CMD ["up"]

FROM deps AS build-api
COPY docs/*.go ./docs/
COPY gen/orders ./gen/orders
COPY gen/receipt ./gen/receipt
COPY internal ./internal
COPY services/orders ./services/orders
RUN --mount=type=cache,target=/root/.cache/go-build CGO_ENABLED=0 go build -trimpath -ldflags="-s -w" -o /out/orders ./services/orders

FROM alpine:3.23 AS orders
COPY --from=build-api /out/orders /app/orders
USER 10001:10001
EXPOSE 8080 9090
HEALTHCHECK --interval=3s --timeout=2s --retries=12 CMD ["wget", "-qO-", "http://127.0.0.1:8080/health"]
CMD ["/app/orders"]
