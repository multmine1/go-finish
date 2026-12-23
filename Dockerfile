FROM golang:1.27-alpine AS build
WORKDIR /src
COPY go.mod go.sum ./
RUN go mod download
COPY . .
RUN CGO_ENABLED=0 go build -trimpath -ldflags="-s -w" -o /out/api ./app \
 && CGO_ENABLED=0 go build -trimpath -ldflags="-s -w" -o /out/ ./app/cmd/...

FROM alpine:3.23
WORKDIR /app
COPY --from=build /out/ /app/
COPY scripts/entrypoint.sh /app/
USER 10001:10001
EXPOSE 8080 9090
HEALTHCHECK --interval=3s --timeout=2s --retries=12 CMD wget -qO- http://127.0.0.1:8080/health || exit 1
ENTRYPOINT ["/app/entrypoint.sh"]
CMD ["/app/api"]
