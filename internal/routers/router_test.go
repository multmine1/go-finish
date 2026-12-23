package routers

import (
	"bytes"
	"context"
	"crypto/rand"
	"encoding/json"
	"errors"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
	"golang.org/x/crypto/bcrypt"

	"example.com/order-service/internal/auth"
	"example.com/order-service/internal/models"
	"example.com/order-service/services/orders/app/database/memory"
	"example.com/order-service/services/orders/app/service"
)

const sample = `{"items":[{"name":"Keyboard","quantity":2,"price":500}]}`
const route = "/api/v1/orders"

func call(t *testing.T, h http.Handler, m, path, body string, want int) string {
	t.Helper()
	r := httptest.NewRequest(m, path, strings.NewReader(body))
	r.Header.Set("Content-Type", "application/json")
	w := httptest.NewRecorder()
	h.ServeHTTP(w, r)
	require.Equal(t, want, w.Code, w.Body.String())
	require.NotEmpty(t, w.Header().Get("X-Request-ID"))
	require.Equal(t, "application/json", w.Header().Get("Content-Type"))
	require.True(t, json.Valid(w.Body.Bytes()))
	if want >= 400 {
		var res map[string]string
		require.NoError(t, json.Unmarshal(w.Body.Bytes(), &res))
		require.Len(t, res, 2)
		require.NotEmpty(t, res["error"])
		require.NotEmpty(t, res["code"])
	}
	if want == 201 {
		require.Equal(t, route+"/1", w.Header().Get("Location"))
	}
	return w.Body.String()
}

func TestHTTP(t *testing.T) {
	var buf bytes.Buffer
	h := authorized(t, service.NewOrderService(memory.NewOrderRepository()), slog.New(slog.NewJSONHandler(&buf, nil)))
	require.JSONEq(t, `{"status":"ok"}`, call(t, h, "GET", "/health", "", 200))
	require.JSONEq(t, "[]", call(t, h, "GET", route, "", 200))
	for _, bad := range []string{"", "{", "null", sample + sample, `{"id":42}`, `{"items":[]}`} {
		call(t, h, "POST", route, bad, 400)
	}
	body := call(t, h, "POST", route, sample, 201)
	require.Contains(t, body, `"total_price":1000`)
	require.JSONEq(t, body, call(t, h, "GET", route+"/1", "", 200))
	require.JSONEq(t, "["+body+"]", call(t, h, "GET", route, "", 200))
	for _, path := range []string{"/0", "/x", "/9223372036854775808", "/-2/history"} {
		call(t, h, "GET", route+path, "", 400)
	}
	call(t, h, "GET", route+"/2", "", 404)
	call(t, h, "GET", route+"/2/history", "", 404)
	call(t, h, "PATCH", route+"/1/status", `{"status":"other"}`, 400)
	for _, s := range []string{"processing", "completed"} {
		require.Contains(t, call(t, h, "PATCH", route+"/1/status", `{"status":"`+s+`"}`, 200), s)
	}
	require.Contains(t, call(t, h, "PATCH", route+"/1/status", `{"status":"cancelled"}`, 409), "INVALID_STATUS_TRANSITION")
	var events []models.StatusChange
	require.NoError(t, json.Unmarshal([]byte(call(t, h, "GET", route+"/1/history", "", 200)), &events))
	require.Len(t, events, 3)
	require.Equal(t, models.StatusCompleted, events[2].Status)
	require.Contains(t, buf.String(), `"status":409`)
	require.NotContains(t, buf.String(), "Keyboard")
	for _, path := range []string{"/swagger/index.html", "/swagger/doc.json"} {
		w := httptest.NewRecorder()
		h.ServeHTTP(w, httptest.NewRequest("GET", path, nil))
		require.Equal(t, 200, w.Code)
		require.Greater(t, w.Body.Len(), 100)
		if strings.HasSuffix(path, "json") {
			require.True(t, json.Valid(w.Body.Bytes()))
			require.Contains(t, w.Body.String(), route+"/{id}/history")
		}
	}
}

type broken struct{ OrderService }

func (broken) List(context.Context) ([]models.Order, error) { panic("private info") }

func TestRecovery(t *testing.T) {
	var buf bytes.Buffer
	h := authorized(t, broken{}, slog.New(slog.NewJSONHandler(&buf, nil)))
	require.NotContains(t, call(t, h, "GET", route, "", 500), "private info")
	require.Contains(t, buf.String(), `"status":500`)
}

func authorized(t *testing.T, svc OrderService, log *slog.Logger) http.Handler {
	password := rand.Text()
	hash, err := bcrypt.GenerateFromPassword([]byte(password), bcrypt.MinCost)
	require.NoError(t, err)
	m, err := auth.New("student", string(hash), rand.Text()+rand.Text(), time.Minute)
	require.NoError(t, err)
	h := NewRouter(svc, log, m)
	for _, path := range []string{route, route + "/1", route + "/1/history"} {
		call(t, h, "GET", path, "", 401)
	}
	call(t, h, "POST", route, sample, 401)
	call(t, h, "PATCH", route+"/1/status", "{}", 401)
	call(t, h, "POST", "/api/v1/auth/login", "{}", 401)
	response := call(t, h, "POST", "/api/v1/auth/login", `{"login":"student","password":"`+password+`"}`, 200)
	var token auth.Token
	require.NoError(t, json.Unmarshal([]byte(response), &token))
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		r.Header.Set("Authorization", "Bearer "+token.AccessToken)
		h.ServeHTTP(w, r)
	})
}

type failing struct {
	OrderService
	err error
}

func (s failing) List(context.Context) ([]models.Order, error) { return nil, s.err }

func TestSafeErrors(t *testing.T) {
	for _, tc := range []struct {
		err    error
		status int
		code   string
	}{
		{context.Canceled, 408, "CANCELLED"},
		{context.DeadlineExceeded, 504, "TIMEOUT"},
		{errors.New("private SQL details"), 500, "INTERNAL_ERROR"},
	} {
		t.Run(tc.code, func(t *testing.T) {
			h := authorized(t, failing{err: tc.err}, slog.Default())
			body := call(t, h, "GET", route, "", tc.status)
			require.Contains(t, body, tc.code)
			require.NotContains(t, body, "private")
			call(t, h, "DELETE", route+"/1", "", 405)
			call(t, h, "GET", "/unknown", "", 404)
		})
	}
}
