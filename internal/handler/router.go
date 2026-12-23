package handler

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"strconv"

	"github.com/go-chi/chi/v5"
	"github.com/go-chi/chi/v5/middleware"
	httpSwagger "github.com/swaggo/http-swagger"

	_ "example.com/order-service/docs"
	"example.com/order-service/internal/auth"
	"example.com/order-service/internal/order"
)

type OrderService = order.Service
type Handler struct {
	auth    *auth.Manager
	service OrderService
	log     *slog.Logger
}

func NewRouter(service OrderService, log *slog.Logger, tokens *auth.Manager) http.Handler {
	return router(service, log, tokens, "swagger", nil)
}

func NewGatewayRouter(service OrderService, log *slog.Logger, tokens *auth.Manager, shop func(chi.Router)) http.Handler {
	return router(service, log, tokens, "gateway", shop)
}

func router(service OrderService, log *slog.Logger, tokens *auth.Manager, spec string, register func(chi.Router)) http.Handler {
	h := &Handler{tokens, service, log}
	r := chi.NewRouter()
	r.Use(middleware.RequestID, observe(log))
	r.Get("/health", h.health)
	r.Get("/swagger/*", httpSwagger.Handler(httpSwagger.InstanceName(spec), httpSwagger.URL("/swagger/doc.json")))
	r.Post("/api/v1/auth/login", h.login)
	r.Route("/api/v1/orders", func(r chi.Router) {
		r.Use(h.protect)
		r.Post("/", h.create)
		r.Get("/", h.list)
		r.Get("/{id}", h.get)
		r.Get("/{id}/history", h.history)
		r.Patch("/{id}/status", h.update)
	})
	if register != nil {
		r.Group(func(g chi.Router) { g.Use(h.protect); register(g) })
	}
	r.NotFound(func(w http.ResponseWriter, _ *http.Request) { fail(w, 404, "route not found", "NOT_FOUND") })
	r.MethodNotAllowed(func(w http.ResponseWriter, _ *http.Request) { fail(w, 405, "method not allowed", "METHOD_NOT_ALLOWED") })
	return r
}

type ErrorResponse struct {
	Error string `json:"error" example:"order not found"`
	Code  string `json:"code" example:"ORDER_NOT_FOUND"`
}

func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v)
}
func fail(w http.ResponseWriter, status int, message, code string) {
	writeJSON(w, status, ErrorResponse{message, code})
}
func (h *Handler) reply(w http.ResponseWriter, r *http.Request, status int, v any, err error) {
	switch {
	case err == nil:
		writeJSON(w, status, v)
	case errors.Is(err, order.ErrInvalidOrder), errors.Is(err, order.ErrInvalidStatus):
		fail(w, 400, "invalid order or status", "INVALID_ORDER")
	case errors.Is(err, order.ErrOrderNotFound):
		fail(w, 404, "order not found", "ORDER_NOT_FOUND")
	case errors.Is(err, order.ErrInvalidStatusTransition):
		fail(w, 409, "status transition is not allowed", "INVALID_STATUS_TRANSITION")
	case errors.Is(err, context.DeadlineExceeded):
		fail(w, 504, "operation timed out", "TIMEOUT")
	case errors.Is(err, context.Canceled):
		fail(w, 408, "request cancelled", "CANCELLED")
	default:
		h.log.Error("operation failed", "request_id", middleware.GetReqID(r.Context()), "error_type", fmt.Sprintf("%T", err))
		fail(w, 500, "internal server error", "INTERNAL_ERROR")
	}
}
func decode(w http.ResponseWriter, r *http.Request, dst any) bool {
	d := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<20))
	d.DisallowUnknownFields()
	if d.Decode(dst) != nil || d.Decode(new(any)) != io.EOF {
		fail(w, 400, "expected one JSON object up to 1 MiB", "INVALID_JSON")
		return false
	}
	return true
}
func readID(w http.ResponseWriter, r *http.Request) (int64, bool) {
	n, err := strconv.ParseInt(chi.URLParam(r, "id"), 10, 64)
	if err != nil || n <= 0 {
		fail(w, 400, "expected a positive order ID", "INVALID_ID")
		return 0, false
	}
	return n, true
}

// @Summary Проверка процесса
// @Produce json
// @Success 200 {object} map[string]string
// @Router /health [get]
func (h *Handler) health(w http.ResponseWriter, _ *http.Request) {
	writeJSON(w, 200, map[string]string{"status": "ok"})
}

// @Summary Создать заказ с ценами в копейках
// @Accept json
// @Produce json
// @Param body body order.CreateOrderInput true "Позиции заказа"
// @Success 201 {object} order.Order
// @Header 201 {string} Location "Путь к заказу"
// @Failure 400,408,500,504 {object} ErrorResponse
// @Security BearerAuth
// @Failure 401 {object} ErrorResponse
// @Router /api/v1/orders [post]
func (h *Handler) create(w http.ResponseWriter, r *http.Request) {
	var in order.CreateOrderInput
	if !decode(w, r, &in) {
		return
	}
	v, err := h.service.Create(r.Context(), in)
	if err == nil {
		w.Header().Set("Location", fmt.Sprintf("/api/v1/orders/%d", v.ID))
	}
	h.reply(w, r, 201, v, err)
}

// @Summary Заказы в порядке ID
// @Produce json
// @Success 200 {array} order.Order
// @Failure 408,500,504 {object} ErrorResponse
// @Security BearerAuth
// @Failure 401 {object} ErrorResponse
// @Router /api/v1/orders [get]
func (h *Handler) list(w http.ResponseWriter, r *http.Request) {
	v, err := h.service.List(r.Context())
	h.reply(w, r, 200, v, err)
}

// @Summary Прочитать заказ
// @Produce json
// @Param id path int true "ID" minimum(1)
// @Success 200 {object} order.Order
// @Failure 400,404,408,500,504 {object} ErrorResponse
// @Security BearerAuth
// @Failure 401 {object} ErrorResponse
// @Router /api/v1/orders/{id} [get]
func (h *Handler) get(w http.ResponseWriter, r *http.Request) {
	id, ok := readID(w, r)
	if !ok {
		return
	}
	v, err := h.service.GetByID(r.Context(), id)
	h.reply(w, r, 200, v, err)
}

// @Summary История от создания до последнего перехода
// @Produce json
// @Param id path int true "ID" minimum(1)
// @Success 200 {array} order.StatusChange
// @Failure 400,404,408,500,504 {object} ErrorResponse
// @Security BearerAuth
// @Failure 401 {object} ErrorResponse
// @Router /api/v1/orders/{id}/history [get]
func (h *Handler) history(w http.ResponseWriter, r *http.Request) {
	id, ok := readID(w, r)
	if !ok {
		return
	}
	v, err := h.service.History(r.Context(), id)
	h.reply(w, r, 200, v, err)
}

// @Summary Сменить статус
// @Description new → processing или cancelled. processing → completed или cancelled.
// @Accept json
// @Produce json
// @Param id path int true "ID" minimum(1)
// @Param body body order.UpdateStatusInput true "Целевой статус"
// @Success 200 {object} order.Order
// @Failure 400,404,408,409,500,504 {object} ErrorResponse
// @Security BearerAuth
// @Failure 401 {object} ErrorResponse
// @Router /api/v1/orders/{id}/status [patch]
func (h *Handler) update(w http.ResponseWriter, r *http.Request) {
	id, ok := readID(w, r)
	if !ok {
		return
	}
	var in order.UpdateStatusInput
	if !decode(w, r, &in) {
		return
	}
	v, err := h.service.UpdateStatus(r.Context(), id, in.Status)
	h.reply(w, r, 200, v, err)
}
