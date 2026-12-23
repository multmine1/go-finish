-include .env
-include .env.local

ifdef DOCKER_CONTEXT
export DOCKER_CONTEXT
endif

API = http://$(APP_HOST):$(HTTP_PORT)
GATEWAY = http://$(APP_HOST):$(GATEWAY_PORT)
ifneq ($(wildcard .env),)
export AUTH_LOGIN JWT_TTL WORKERS QUEUE_SIZE DB_TIMEOUT SHUTDOWN_TIMEOUT
export RECEIPT_RPC_TIMEOUT RECEIPT_DELAY HTTP_READ_HEADER_TIMEOUT
export HTTP_READ_TIMEOUT HTTP_WRITE_TIMEOUT HTTP_IDLE_TIMEOUT
export GRPC_ENDPOINT = $(APP_HOST):$(GRPC_PORT)
endif

.PHONY: run build test cover fmt vet check proto docs integration up shop receipts down health login token orders catalog demo

run: export HTTP_ADDR = $(APP_HOST):$(HTTP_PORT)
run: export GRPC_ADDR = $(APP_HOST):$(GRPC_PORT)
run token: export AUTH_PASSWORD := $(AUTH_PASSWORD)
run:
	go build -o bin/api ./services/orders
	@hash=$$(printf '%s' "$$AUTH_PASSWORD" | go run ./cmd/hash) && \
	unset AUTH_PASSWORD && AUTH_PASSWORD_HASH="$$hash" ./bin/api

build:
	go build ./...

test:
	go test -count=1 ./...

cover:
	go test -count=1 -coverpkg=./services/...,./internal/... -coverprofile=coverage.out ./...
	go tool cover -func=coverage.out

fmt:
	gofmt -w cmd init internal services generate.go tools.go

vet:
	go vet ./...

check: vet test build integration

proto:
	protoc -I proto --go_out=. --go_opt=module=example.com/order-service --go-grpc_out=. --go-grpc_opt=module=example.com/order-service proto/*/v1/*.proto

docs:
	go generate .

integration:
ifndef TEST_DATABASE_URL
	$(error Set TEST_DATABASE_URL as shown in README.md)
endif
	go test -race -count=1 -v ./...

up shop receipts:
	@if [ ! -f .env ]; then \
		umask 077; password=$$(openssl rand -hex 16) && \
		sed "s/^AUTH_PASSWORD=$$/AUTH_PASSWORD=$$password/" .env.example > .env; \
	fi
	docker compose up --build -d --wait

health:
	@curl -fsS "$(API)/health"
	@curl -fsS "$(GATEWAY)/health"

token:
	@response=$$(jq -cn '{login:env.AUTH_LOGIN,password:env.AUTH_PASSWORD}' | \
	curl -fsS "$(GATEWAY)/api/v1/auth/login" -H 'Content-Type: application/json' --data-binary @-) && \
	printf '%s' "$$response" | jq -er '.access_token | select(length > 0)'

login:
	@token=$$($(MAKE) --no-print-directory -s token) && echo "Bearer $$token"

orders catalog:
	@auth=$$($(MAKE) --no-print-directory -s login) && curl -fsS "$(GATEWAY)/api/v1/$@" -H "Authorization: $$auth"

demo:
	@token=$$($(MAKE) --no-print-directory -s token) && TOKEN="$$token" go run ./cmd/grpc-client -demo

down:
	docker compose --profile test down
