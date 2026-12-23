package orders

//go:generate go run github.com/swaggo/swag/cmd/swag init -g services/orders/main.go --tags !shop --parseInternal -o docs
//go:generate go run github.com/swaggo/swag/cmd/swag init -g services/orders/main.go --instanceName gateway --parseInternal -ot go,json -o docs
