.PHONY: run build test cover fmt vet check proto docs integration up shop receipts down

run:
	go build -o bin/api ./app
	./bin/api

build:
	go build ./...

test:
	go test -count=1 ./...

cover:
	go test -count=1 -coverpkg=./app/... -coverprofile=coverage.out ./...
	go tool cover -func=coverage.out

fmt:
	gofmt -w app init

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

up:
	docker compose up --build -d --wait

shop:
	docker compose --profile shop up --build -d --wait

receipts:
	docker compose -f docker-compose.yml -f compose.receipts.yml --profile shop up -d --wait --build

down:
	docker compose -f docker-compose.yml -f compose.receipts.yml --profile shop --profile test down
