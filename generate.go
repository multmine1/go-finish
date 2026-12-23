package orders

//go:generate go run github.com/swaggo/swag/cmd/swag init -g cmd/api/main.go --exclude cmd/gateway --parseInternal -o docs
//go:generate go run github.com/swaggo/swag/cmd/swag init -g cmd/api/main.go --instanceName gateway --parseInternal -ot go,json -o docs
