package routers

import (
	"net/http"

	"github.com/go-chi/chi/v5"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	pb "example.com/order-service/gen/shop/v1"
	api "example.com/order-service/internal/routers"
)

type Shop struct {
	Catalog pb.CatalogClient
	Cart    pb.CartClient
}

func respond(w http.ResponseWriter, code int, data any, err error) {
	if err == nil {
		api.WriteJSON(w, code, data)
		return
	}
	switch status.Code(err) {
	case codes.InvalidArgument:
		code = http.StatusBadRequest
	case codes.Unauthenticated:
		code = http.StatusUnauthorized
	case codes.NotFound:
		code = http.StatusNotFound
	case codes.Aborted:
		code = http.StatusConflict
	case codes.DeadlineExceeded:
		code = http.StatusGatewayTimeout
	default:
		code = http.StatusBadGateway
	}
	api.Fail(w, code, http.StatusText(code), "SHOP_ERROR")
}

func (s Shop) Register(r chi.Router) {
	r.Get("/api/v1/catalog", s.products)
	r.Get("/api/v1/cart", s.getCart)
	r.Put("/api/v1/cart", s.updateCart)
	r.Post("/api/v1/cart/checkout", s.checkout)
}
