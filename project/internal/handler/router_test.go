package handler_test

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"example.com/order-service/internal/handler"
	"example.com/order-service/internal/order"
	"example.com/order-service/internal/repository/memory"
	"example.com/order-service/internal/service"
	"github.com/stretchr/testify/require"
)

func TestOrderAPI(t *testing.T) {
	svc := service.NewOrderService(memory.NewOrderRepository())
	router := handler.NewRouter(svc, slog.New(slog.NewTextHandler(io.Discard, nil)))

	tests := []struct {
		name, method, path, body string
		code                     int
		wantJSON                 string
	}{
		{"health", "GET", "/health", "", 200, `{"status":"ok"}`},
		{"empty list", "GET", "/api/v1/orders", "", 200, `[]`},
		{"create", "POST", "/api/v1/orders", `{"items":[{"name":"Mouse","quantity":2,"price":300}]}`, 201, ""},
		{"read", "GET", "/api/v1/orders/1", "", 200, ""},
		{"list", "GET", "/api/v1/orders", "", 200, ""},
		{"initial history", "GET", "/api/v1/orders/1/history", "", 200, ""},
		{"update", "PATCH", "/api/v1/orders/1/status", `{"status":"processing"}`, 200, ""},
		{"updated history", "GET", "/api/v1/orders/1/history", "", 200, ""},
		{"bad JSON", "POST", "/api/v1/orders", `{`, 400, `{"error":"invalid JSON","code":"INVALID_JSON"}`},
		{"unknown field", "POST", "/api/v1/orders", `{"items":[],"extra":true}`, 400, `{"error":"invalid JSON","code":"INVALID_JSON"}`},
		{"unknown item field", "POST", "/api/v1/orders", `{"items":[{"name":"Mouse","quantity":2,"price":300,"extra":true}]}`, 400, `{"error":"invalid JSON","code":"INVALID_JSON"}`},
		{"unknown update field", "PATCH", "/api/v1/orders/1/status", `{"status":"completed","extra":true}`, 400, `{"error":"invalid JSON","code":"INVALID_JSON"}`},
		{"multiple JSON values", "PATCH", "/api/v1/orders/1/status", `{"status":"completed"}{}`, 400, `{"error":"invalid JSON","code":"INVALID_JSON"}`},
		{"oversized JSON", "POST", "/api/v1/orders", `{"items":[]}` + strings.Repeat(" ", 1<<20), 413, `{"error":"request body too large","code":"REQUEST_BODY_TOO_LARGE"}`},
		{"bad order", "POST", "/api/v1/orders", `{"items":[]}`, 400, `{"error":"invalid order","code":"INVALID_ORDER"}`},
		{"bad ID", "GET", "/api/v1/orders/abc", "", 400, `{"error":"invalid order id","code":"INVALID_ORDER_ID"}`},
		{"missing order", "GET", "/api/v1/orders/99", "", 404, `{"error":"order not found","code":"ORDER_NOT_FOUND"}`},
		{"bad status", "PATCH", "/api/v1/orders/1/status", `{"status":"sent"}`, 400, `{"error":"invalid status","code":"INVALID_STATUS"}`},
		{"bad transition", "PATCH", "/api/v1/orders/1/status", `{"status":"new"}`, 409, `{"error":"status transition is not allowed","code":"INVALID_STATUS_TRANSITION"}`},
	}

	var created, createdAt string
	var updatedHistory json.RawMessage
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			request := httptest.NewRequest(tt.method, tt.path, strings.NewReader(tt.body))
			request.Header.Set("Content-Type", "application/json")
			response := httptest.NewRecorder()
			router.ServeHTTP(response, request)
			require.Equal(t, tt.code, response.Code, response.Body.String())
			require.Equal(t, "application/json", response.Header().Get("Content-Type"))
			require.NotEmpty(t, response.Header().Get("X-Request-Id"))
			body := response.Body.String()

			switch tt.name {
			case "create", "update":
				var value struct {
					CreatedAt string          `json:"created_at"`
					History   json.RawMessage `json:"history"`
				}
				require.NoError(t, json.Unmarshal(response.Body.Bytes(), &value))
				require.NotEmpty(t, value.CreatedAt)
				initialHistory := `[{"status":"new","changed_at":"` + value.CreatedAt + `"}]`
				if tt.name == "create" {
					require.JSONEq(t, initialHistory, string(value.History))
					created, createdAt = body, value.CreatedAt
				} else {
					require.Equal(t, createdAt, value.CreatedAt)
					updatedHistory = value.History
				}
				status := "new"
				if tt.name == "update" {
					status = "processing"
				}
				want := `{"id":1,"items":[{"name":"Mouse","quantity":2,"price":300}],"total_price":600,"status":"` + status + `","created_at":"` + value.CreatedAt + `","history":` + string(value.History) + `}`
				require.JSONEq(t, want, body)
			case "read":
				require.JSONEq(t, created, body)
			case "list":
				require.JSONEq(t, "["+created+"]", body)
			case "initial history":
				require.JSONEq(t, `[{"status":"new","changed_at":"`+createdAt+`"}]`, body)
			case "updated history":
				var history []struct {
					Status    string `json:"status"`
					ChangedAt string `json:"changed_at"`
				}
				require.NoError(t, json.Unmarshal(response.Body.Bytes(), &history))
				require.Len(t, history, 2)
				changedAt := history[1].ChangedAt
				require.NotEmpty(t, changedAt)
				require.JSONEq(t, `[{"status":"new","changed_at":"`+createdAt+`"},{"status":"processing","changed_at":"`+changedAt+`"}]`, body)
				require.JSONEq(t, body, string(updatedHistory))
			default:
				require.JSONEq(t, tt.wantJSON, body)
			}
		})
	}
}

type panickingOrderService struct {
	handler.OrderService
}

func (panickingOrderService) List(context.Context) ([]order.Order, error) {
	panic("storage panic")
}

func TestRequestIDOnRecoveredPanic(t *testing.T) {
	var logs bytes.Buffer
	router := handler.NewRouter(panickingOrderService{}, slog.New(slog.NewJSONHandler(&logs, nil)))
	request := httptest.NewRequest(http.MethodGet, "/api/v1/orders", nil)
	request.Header.Set("X-Request-Id", "test-request-42")
	response := httptest.NewRecorder()
	router.ServeHTTP(response, request)

	require.Equal(t, http.StatusInternalServerError, response.Code)
	require.JSONEq(t, `{"error":"internal server error","code":"INTERNAL_ERROR"}`, response.Body.String())
	require.Equal(t, "test-request-42", response.Header().Get("X-Request-Id"))
	require.Contains(t, logs.String(), `"msg":"HTTP panic"`)
	require.Contains(t, logs.String(), `"status":500`)
	require.Equal(t, 2, strings.Count(logs.String(), `"request_id":"test-request-42"`))

	health := httptest.NewRecorder()
	router.ServeHTTP(health, httptest.NewRequest(http.MethodGet, "/health", nil))
	require.Equal(t, http.StatusOK, health.Code)
}
