.PHONY: run build test cover fmt vet check proto docs integration up shop demo lifecycle down

run:
	./scripts/local.sh

build:
	go build ./...

test:
	go test -count=1 ./...

cover:
	./scripts/test-db.sh go test -count=1 -coverpkg=./internal/... -coverprofile=coverage.out ./...
	go tool cover -func=coverage.out

fmt:
	gofmt -w cmd internal migrations

vet:
	go vet ./...

check: vet test build integration

proto:
	protoc -I proto --go_out=. --go_opt=module=example.com/order-service --go-grpc_out=. --go-grpc_opt=module=example.com/order-service proto/*/v1/*.proto

docs:
	go generate .

integration:
	./scripts/test-db.sh

up:
	docker compose up --build -d --wait

shop:
	docker compose --profile shop up --build -d --wait

demo:
	python3 scripts/demo.py --restart --grpc

lifecycle:
	./scripts/test-db.sh python3 scripts/lifecycle.py

down:
	docker compose -f docker-compose.yml -f compose.receipts.yml --profile shop down

.PHONY: receipts
receipts:
	docker compose -f docker-compose.yml -f compose.receipts.yml --profile shop up -d --wait --build
