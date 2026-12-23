package main

import (
	"encoding/json"
	"io"
	"net/http"

	"github.com/go-chi/chi/v5"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
	"google.golang.org/protobuf/types/known/emptypb"

	pb "example.com/order-service/gen/shop/v1"
	"example.com/order-service/internal/grpcapi"
)

type shopRoutes struct {
	catalog pb.CatalogClient
	cart    pb.CartClient
}

func respond(w http.ResponseWriter, n int, v any, err error) {
	if err != nil {
		n = map[codes.Code]int{codes.InvalidArgument: 400, codes.Unauthenticated: 401, codes.NotFound: 404, codes.Aborted: 409, codes.DeadlineExceeded: 504}[status.Code(err)]
		if n == 0 {
			n = 502
		}
		v = map[string]string{"code": "SHOP_ERROR", "error": http.StatusText(n)}
	}
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(n)
	_ = json.NewEncoder(w).Encode(v)
}
func (s shopRoutes) routes(r chi.Router) {
	r.Get("/api/v1/catalog", s.products)
	r.Get("/api/v1/cart", s.get)
	r.Put("/api/v1/cart", s.put)
	r.Post("/api/v1/cart/checkout", s.checkout)
}

// @Summary Позиции каталога
// @Tags shop
// @Produce json
// @Success 200 {array} pb.Product
// @Failure 401,502,504 {object} handler.ErrorResponse
// @Security BearerAuth
// @Router /api/v1/catalog [get]
func (s shopRoutes) products(w http.ResponseWriter, r *http.Request) {
	res, err := s.catalog.Products(r.Context(), &emptypb.Empty{})
	respond(w, 200, res.GetProducts(), err)
}

// @Summary Содержимое корзины
// @Tags shop
// @Produce json
// @Success 200 {array} pb.Line
// @Failure 401,502,504 {object} handler.ErrorResponse
// @Security BearerAuth
// @Router /api/v1/cart [get]
func (s shopRoutes) get(w http.ResponseWriter, r *http.Request) {
	res, err := s.cart.Get(r.Context(), &emptypb.Empty{})
	respond(w, 200, append([]*pb.Line{}, res.GetLines()...), err)
}

type lineInput struct {
	SKU      string `json:"sku" example:"keyboard" validate:"required"`
	Quantity *int64 `json:"quantity" example:"2" minimum:"0" maximum:"1000" validate:"required"`
}

// @Summary Установить количество товара. Ноль удаляет позицию
// @Tags shop
// @Accept json
// @Produce json
// @Param body body lineInput true "Код товара и новое количество"
// @Success 200 {array} pb.Line
// @Failure 400,401,404,409,502,504 {object} handler.ErrorResponse
// @Security BearerAuth
// @Router /api/v1/cart [put]
func (s shopRoutes) put(w http.ResponseWriter, r *http.Request) {
	var in lineInput
	d := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1024))
	d.DisallowUnknownFields()
	if d.Decode(&in) != nil || d.Decode(new(any)) != io.EOF || in.Quantity == nil {
		respond(w, 400, nil, status.Error(codes.InvalidArgument, "invalid line"))
		return
	}
	res, err := s.cart.Put(r.Context(), &pb.Line{Sku: in.SKU, Quantity: *in.Quantity})
	respond(w, 200, append([]*pb.Line{}, res.GetLines()...), err)
}

// @Summary Оформить заказ по ценам каталога и очистить корзину
// @Tags shop
// @Produce json
// @Success 201 {object} order.Order
// @Failure 400,401,404,409,502,504 {object} handler.ErrorResponse
// @Security BearerAuth
// @Router /api/v1/cart/checkout [post]
func (s shopRoutes) checkout(w http.ResponseWriter, r *http.Request) {
	v, err := s.cart.Checkout(r.Context(), &emptypb.Empty{})
	if err != nil {
		respond(w, 502, nil, err)
		return
	}
	out, err := grpcapi.Decode(v, nil)
	respond(w, 201, out, err)
}
