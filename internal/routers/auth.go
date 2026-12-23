package routers

import (
	"context"
	"errors"
	"net/http"

	"example.com/order-service/internal/auth"
)

type headerKey struct{}

func Authorization(ctx context.Context) string {
	header, _ := ctx.Value(headerKey{}).(string)
	return header
}

func (h *Handler) protect(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		header := r.Header.Get("Authorization")
		if len(r.Header.Values("Authorization")) != 1 || !h.auth.Valid(header) {
			w.Header().Set("WWW-Authenticate", "Bearer")
			Fail(w, 401, "valid bearer token required", "UNAUTHORIZED")
			return
		}
		next.ServeHTTP(w, r.WithContext(context.WithValue(r.Context(), headerKey{}, header)))
	})
}

// @Summary Получить JWT
// @Accept json
// @Produce json
// @Param body body auth.Credentials true "Учётные данные"
// @Success 200 {object} auth.Token
// @Failure 400,401,500 {object} ErrorResponse
// @Router /api/v1/auth/login [post]
func (h *Handler) login(w http.ResponseWriter, r *http.Request) {
	var in auth.Credentials
	if !decode(w, r, &in) {
		return
	}
	token, err := h.auth.Login(in)
	if errors.Is(err, auth.ErrDenied) {
		Fail(w, 401, "invalid credentials", "UNAUTHORIZED")
		return
	}
	w.Header().Set("Cache-Control", "no-store")
	h.reply(w, r, 200, token, err)
}
