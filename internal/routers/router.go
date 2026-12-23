package routers

import (
	"log/slog"
	"net/http"

	"github.com/go-chi/chi/v5"
	"github.com/go-chi/chi/v5/middleware"
	httpSwagger "github.com/swaggo/http-swagger"

	_ "example.com/order-service/docs"
	"example.com/order-service/internal/auth"
	"example.com/order-service/internal/models"
)

type OrderService = models.Service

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
	h := &Handler{auth: tokens, service: service, log: log}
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
	r.NotFound(func(w http.ResponseWriter, _ *http.Request) { Fail(w, 404, "route not found", "NOT_FOUND") })
	r.MethodNotAllowed(func(w http.ResponseWriter, _ *http.Request) { Fail(w, 405, "method not allowed", "METHOD_NOT_ALLOWED") })
	return r
}

// @Summary Проверка процесса
// @Produce json
// @Success 200 {object} map[string]string
// @Router /health [get]
func (h *Handler) health(w http.ResponseWriter, _ *http.Request) {
	WriteJSON(w, 200, map[string]string{"status": "ok"})
}
