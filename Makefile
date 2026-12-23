.PHONY: run build test cover fmt vet check proto docs integration up shop receipts down

run:
	go build -o bin/api ./services/orders
	./bin/api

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
	docker compose up --build -d --wait

down:
	docker compose --profile test down
