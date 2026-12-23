package main

import (
	"crypto/rand"
	"encoding/json"
	"fmt"
	"log/slog"
	"net"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
	"golang.org/x/crypto/bcrypt"
	"google.golang.org/grpc"
	"google.golang.org/grpc/credentials/insecure"

	orders "example.com/order-service/gen/orders/v1"
	pb "example.com/order-service/gen/shop/v1"
	"example.com/order-service/internal/auth"
	"example.com/order-service/internal/models"
	"example.com/order-service/internal/routers"
	cart "example.com/order-service/services/cart/app"
	catalog "example.com/order-service/services/catalog/app"
	orderclient "example.com/order-service/services/gateway/app/orders"
	shop "example.com/order-service/services/gateway/app/routers"
	"example.com/order-service/services/orders/app/database/memory"
	"example.com/order-service/services/orders/app/grpcapi"
	"example.com/order-service/services/orders/app/service"
)

func startRPC(t *testing.T, server *grpc.Server) *grpc.ClientConn {
	t.Helper()
	l, err := net.Listen("tcp", "127.0.0.1:0")
	require.NoError(t, err)
	done := make(chan error, 1)
	go func() { done <- server.Serve(l) }()
	t.Cleanup(func() { server.Stop(); <-done })
	c, err := dial(l.Addr().String(), 5*time.Second)
	require.NoError(t, err)
	t.Cleanup(func() { _ = c.Close() })
	return c
}

func TestShopGateway(t *testing.T) {
	password := rand.Text()
	hash, err := bcrypt.GenerateFromPassword([]byte(password), bcrypt.MinCost)
	require.NoError(t, err)
	tokens, err := auth.New("user", string(hash), rand.Text()+rand.Text(), time.Minute)
	require.NoError(t, err)
	tok, err := tokens.Login(auth.Credentials{Login: "user", Password: password})
	require.NoError(t, err)

	log := slog.Default()
	local := service.NewOrderService(memory.NewOrderRepository())
	apiConn := startRPC(t, grpcapi.New(local, tokens, log))
	api := orders.NewOrderServiceClient(apiConn)
	catalogServer := grpc.NewServer()
	pb.RegisterCatalogServer(catalogServer, &catalog.Server{})
	products := pb.NewCatalogClient(startRPC(t, catalogServer))
	cartServer := grpc.NewServer()
	direct, err := grpc.NewClient(apiConn.Target(), grpc.WithTransportCredentials(insecure.NewCredentials()))
	require.NoError(t, err)
	t.Cleanup(func() { _ = direct.Close() })
	backend := orders.NewOrderServiceClient(direct)
	pb.RegisterCartServer(cartServer, cart.New(products, backend))
	routes := shop.Shop{Catalog: products, Cart: pb.NewCartClient(startRPC(t, cartServer))}
	h := routers.NewGatewayRouter(orderclient.Client{Remote: api}, log, tokens, routes.Register)
	request := func(method, path, data string, want int, withToken bool) string {
		t.Helper()
		r := httptest.NewRequest(method, path, strings.NewReader(data))
		if withToken {
			r.Header.Set("Authorization", "Bearer "+tok.AccessToken)
		}
		w := httptest.NewRecorder()
		h.ServeHTTP(w, r)
		require.Equal(t, want, w.Code, w.Body.String())
		require.True(t, json.Valid(w.Body.Bytes()))
		return w.Body.String()
	}
	spec := request("GET", "/swagger/doc.json", "", 200, false)
	for _, path := range []string{"/api/v1/catalog", "/api/v1/cart", "/api/v1/cart/checkout", "/api/v1/orders"} {
		require.Contains(t, spec, path)
	}
	const cart = "/api/v1/cart"
	request("GET", cart, "", 401, false)
	request("POST", cart+"/checkout", "", 401, false)
	request("GET", "/api/v1/catalog", "", 401, false)
	request("PUT", cart, "{}", 401, false)
	require.Contains(t, request("GET", "/api/v1/catalog", "", 200, true), "keyboard")
	request("POST", cart+"/checkout", "", 409, true)
	request("PUT", cart, `{"sku":"keyboard"}`, 400, true)
	request("PUT", cart, `{"sku":"unknown","quantity":1}`, 404, true)
	request("PUT", cart, `{"sku":"keyboard","quantity":-1}`, 400, true)
	request("PUT", cart, `{"sku":"keyboard","quantity":2}`, 200, true)
	var created models.Order
	require.NoError(t, json.Unmarshal([]byte(request("POST", cart+"/checkout", "", 201, true)), &created))
	require.EqualValues(t, 1000, created.TotalPrice)
	require.JSONEq(t, "[]", request("GET", cart, "", 200, true))
	const ordersPath = "/api/v1/orders"
	id := fmt.Sprintf("%s/%d", ordersPath, created.ID)
	request("GET", ordersPath+"/9999", "", 404, true)
	request("GET", id, "", 200, true)
	request("GET", ordersPath, "", 200, true)
	request("PATCH", id+"/status", `{"status":"completed"}`, 409, true)
	request("PATCH", id+"/status", `{"status":"processing"}`, 200, true)
	require.Contains(t, request("GET", id+"/history", "", 200, true), "processing")
	request("POST", ordersPath, `{"items":[{"name":"Mouse","price":250,"quantity":1}]}`, 201, true)
}
