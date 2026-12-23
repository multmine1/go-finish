package routers

import (
	"net/http"

	"google.golang.org/protobuf/types/known/emptypb"
)

// @Summary Позиции каталога
// @Tags shop
// @Produce json
// @Success 200 {array} shopv1.Product
// @Failure 401,502,504 {object} routers.ErrorResponse
// @Security BearerAuth
// @Router /api/v1/catalog [get]
func (s Shop) products(w http.ResponseWriter, r *http.Request) {
	res, err := s.Catalog.Products(r.Context(), &emptypb.Empty{})
	respond(w, 200, res.GetProducts(), err)
}
