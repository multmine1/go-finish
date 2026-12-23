package routers

import (
	"encoding/json"
	"io"
	"net/http"

	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
	"google.golang.org/protobuf/types/known/emptypb"

	pb "example.com/order-service/gen/shop/v1"
	"example.com/order-service/internal/orderpb"
)

// @Summary Содержимое корзины
// @Tags shop
// @Produce json
// @Success 200 {array} pb.Line
// @Failure 401,502,504 {object} routers.ErrorResponse
// @Security BearerAuth
// @Router /api/v1/cart [get]
func (s Shop) getCart(w http.ResponseWriter, r *http.Request) {
	res, err := s.Cart.Get(r.Context(), &emptypb.Empty{})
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
// @Failure 400,401,404,409,502,504 {object} routers.ErrorResponse
// @Security BearerAuth
// @Router /api/v1/cart [put]
func (s Shop) updateCart(w http.ResponseWriter, r *http.Request) {
	var in lineInput
	d := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1024))
	d.DisallowUnknownFields()
	if d.Decode(&in) != nil || d.Decode(new(any)) != io.EOF || in.Quantity == nil {
		respond(w, 400, nil, status.Error(codes.InvalidArgument, "invalid line"))
		return
	}
	res, err := s.Cart.Put(r.Context(), &pb.Line{Sku: in.SKU, Quantity: *in.Quantity})
	respond(w, 200, append([]*pb.Line{}, res.GetLines()...), err)
}

// @Summary Оформить заказ по ценам каталога и очистить корзину
// @Tags shop
// @Produce json
// @Success 201 {object} models.Order
// @Failure 400,401,404,409,502,504 {object} routers.ErrorResponse
// @Security BearerAuth
// @Router /api/v1/cart/checkout [post]
func (s Shop) checkout(w http.ResponseWriter, r *http.Request) {
	v, err := s.Cart.Checkout(r.Context(), &emptypb.Empty{})
	if err != nil {
		respond(w, 502, nil, err)
		return
	}
	out, err := orderpb.Decode(v, nil)
	respond(w, 201, out, err)
}
