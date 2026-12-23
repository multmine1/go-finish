package routers

import (
	"fmt"
	"net/http"
	"strconv"

	"github.com/go-chi/chi/v5"

	"example.com/order-service/internal/models"
)

func readID(w http.ResponseWriter, r *http.Request) (int64, bool) {
	n, err := strconv.ParseInt(chi.URLParam(r, "id"), 10, 64)
	if err != nil || n <= 0 {
		Fail(w, 400, "expected a positive order ID", "INVALID_ID")
		return 0, false
	}
	return n, true
}

// @Summary Создать заказ с ценами в копейках
// @Accept json
// @Produce json
// @Param body body models.CreateOrderInput true "Позиции заказа"
// @Success 201 {object} models.Order
// @Header 201 {string} Location "Путь к заказу"
// @Failure 400,408,500,504 {object} ErrorResponse
// @Security BearerAuth
// @Failure 401 {object} ErrorResponse
// @Router /api/v1/orders [post]
func (h *Handler) create(w http.ResponseWriter, r *http.Request) {
	var in models.CreateOrderInput
	if !decode(w, r, &in) {
		return
	}
	created, err := h.service.Create(r.Context(), in)
	if err == nil {
		w.Header().Set("Location", fmt.Sprintf("/api/v1/orders/%d", created.ID))
	}
	h.reply(w, r, 201, created, err)
}

// @Summary Заказы в порядке ID
// @Produce json
// @Success 200 {array} models.Order
// @Failure 408,500,504 {object} ErrorResponse
// @Security BearerAuth
// @Failure 401 {object} ErrorResponse
// @Router /api/v1/orders [get]
func (h *Handler) list(w http.ResponseWriter, r *http.Request) {
	orders, err := h.service.List(r.Context())
	h.reply(w, r, 200, orders, err)
}

// @Summary Прочитать заказ
// @Produce json
// @Param id path int true "ID" minimum(1)
// @Success 200 {object} models.Order
// @Failure 400,404,408,500,504 {object} ErrorResponse
// @Security BearerAuth
// @Failure 401 {object} ErrorResponse
// @Router /api/v1/orders/{id} [get]
func (h *Handler) get(w http.ResponseWriter, r *http.Request) {
	id, ok := readID(w, r)
	if !ok {
		return
	}
	found, err := h.service.GetByID(r.Context(), id)
	h.reply(w, r, 200, found, err)
}

// @Summary История от создания до последнего перехода
// @Produce json
// @Param id path int true "ID" minimum(1)
// @Success 200 {array} models.StatusChange
// @Failure 400,404,408,500,504 {object} ErrorResponse
// @Security BearerAuth
// @Failure 401 {object} ErrorResponse
// @Router /api/v1/orders/{id}/history [get]
func (h *Handler) history(w http.ResponseWriter, r *http.Request) {
	id, ok := readID(w, r)
	if !ok {
		return
	}
	changes, err := h.service.History(r.Context(), id)
	h.reply(w, r, 200, changes, err)
}

// @Summary Сменить статус
// @Description new → processing или cancelled. processing → completed или cancelled.
// @Accept json
// @Produce json
// @Param id path int true "ID" minimum(1)
// @Param body body models.UpdateStatusInput true "Целевой статус"
// @Success 200 {object} models.Order
// @Failure 400,404,408,409,500,504 {object} ErrorResponse
// @Security BearerAuth
// @Failure 401 {object} ErrorResponse
// @Router /api/v1/orders/{id}/status [patch]
func (h *Handler) update(w http.ResponseWriter, r *http.Request) {
	id, ok := readID(w, r)
	if !ok {
		return
	}
	var in models.UpdateStatusInput
	if !decode(w, r, &in) {
		return
	}
	updated, err := h.service.UpdateStatus(r.Context(), id, in.Status)
	h.reply(w, r, 200, updated, err)
}
