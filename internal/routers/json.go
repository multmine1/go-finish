package routers

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net/http"

	"github.com/go-chi/chi/v5/middleware"

	"example.com/order-service/internal/models"
)

type ErrorResponse struct {
	Error string `json:"error" example:"order not found"`
	Code  string `json:"code" example:"ORDER_NOT_FOUND"`
}

func WriteJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	if err := json.NewEncoder(w).Encode(v); err != nil {
		slog.Error("write JSON response", "error_type", fmt.Sprintf("%T", err))
	}
}

func Fail(w http.ResponseWriter, status int, message, code string) {
	WriteJSON(w, status, ErrorResponse{message, code})
}

func (h *Handler) reply(w http.ResponseWriter, r *http.Request, status int, v any, err error) {
	switch {
	case err == nil:
		WriteJSON(w, status, v)
	case errors.Is(err, models.ErrInvalidOrder), errors.Is(err, models.ErrInvalidStatus):
		Fail(w, 400, "invalid order or status", "INVALID_ORDER")
	case errors.Is(err, models.ErrOrderNotFound):
		Fail(w, 404, "order not found", "ORDER_NOT_FOUND")
	case errors.Is(err, models.ErrInvalidStatusTransition):
		Fail(w, 409, "status transition is not allowed", "INVALID_STATUS_TRANSITION")
	case errors.Is(err, context.DeadlineExceeded):
		Fail(w, 504, "operation timed out", "TIMEOUT")
	case errors.Is(err, context.Canceled):
		Fail(w, 408, "request cancelled", "CANCELLED")
	default:
		h.log.Error("operation failed", "request_id", middleware.GetReqID(r.Context()), "error_type", fmt.Sprintf("%T", err))
		Fail(w, 500, "internal server error", "INTERNAL_ERROR")
	}
}

func decode(w http.ResponseWriter, r *http.Request, dst any) bool {
	decoder := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<20))
	decoder.DisallowUnknownFields()
	if decoder.Decode(dst) != nil || decoder.Decode(new(any)) != io.EOF {
		Fail(w, 400, "expected one JSON object up to 1 MiB", "INVALID_JSON")
		return false
	}
	return true
}
