package handler

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"net/http"
	"strconv"

	"example.com/order-service/internal/order"
	"github.com/go-chi/chi/v5"
	"github.com/go-chi/chi/v5/middleware"
	httpSwagger "github.com/swaggo/http-swagger/v2"
)

type OrderService interface {
	Create(ctx context.Context, input order.CreateOrderInput) (order.Order, error)
	GetByID(ctx context.Context, id int64) (order.Order, error)
	List(ctx context.Context) ([]order.Order, error)
	UpdateStatus(ctx context.Context, id int64, status order.Status) (order.Order, error)
	History(ctx context.Context, id int64) ([]order.StatusChange, error)
}

type Handler struct {
	service OrderService
	logger  *slog.Logger
}

func NewRouter(service OrderService, logger *slog.Logger) http.Handler {
	h := &Handler{service: service, logger: logger}
	router := chi.NewRouter()
	router.Use(middleware.RequestID)
	router.Use(requestLoggingMiddleware(logger))
	router.Use(recoveryMiddleware(logger))

	router.Get("/health", h.health)
	router.Get("/swagger/*", httpSwagger.Handler(httpSwagger.URL("/swagger/doc.json")))
	router.Route("/api/v1/orders", func(r chi.Router) {
		r.Post("/", h.createOrder)
		r.Get("/", h.listOrders)
		r.Get("/{id}", h.getOrder)
		r.Patch("/{id}/status", h.updateStatus)
		r.Get("/{id}/history", h.getHistory)
	})

	return router
}

// func oneOrderRequestAtATime(next http.Handler) http.Handler {
// 	busy := make(chan struct{}, 1)
// 	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
// 		select {
// 		case busy <- struct{}{}:
// 			defer func() { <-busy }()
// 		case <-r.Context().Done():
// 			return
// 		}
// 		next.ServeHTTP(w, r)
// 	})
// }

// @Summary Create order
// @Accept json
// @Produce json
// @Param input body order.CreateOrderInput true "Order items"
// @Success 201 {object} order.Order
// @Failure 400 {object} errorResponse "Invalid JSON or order"
// @Failure 500 {object} errorResponse "Internal error"
// @Router /api/v1/orders [post]
func (h *Handler) createOrder(w http.ResponseWriter, r *http.Request) {
	var input order.CreateOrderInput
	if !readJSON(w, r, &input) {
		return
	}

	value, err := h.service.Create(r.Context(), input)
	if err != nil {
		h.writeServiceError(w, err)
		return
	}
	writeJSON(w, http.StatusCreated, value)
}

// @Summary List orders
// @Produce json
// @Success 200 {array} order.Order
// @Failure 500 {object} errorResponse "Internal error"
// @Router /api/v1/orders [get]
func (h *Handler) listOrders(w http.ResponseWriter, r *http.Request) {
	values, err := h.service.List(r.Context())
	if err != nil {
		h.writeServiceError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, values)
}

// @Summary Get an order
// @Produce json
// @Param id path integer true "Order ID" minimum(1)
// @Success 200 {object} order.Order
// @Failure 400 {object} errorResponse "Invalid ID"
// @Failure 404 {object} errorResponse "Order not found"
// @Failure 500 {object} errorResponse "Internal error"
// @Router /api/v1/orders/{id} [get]
func (h *Handler) getOrder(w http.ResponseWriter, r *http.Request) {
	id, ok := readOrderID(w, r)
	if !ok {
		return
	}

	value, err := h.service.GetByID(r.Context(), id)
	if err != nil {
		h.writeServiceError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, value)
}

// @Summary Update order status
// @Accept json
// @Produce json
// @Param id path integer true "Order ID" minimum(1)
// @Param input body order.UpdateStatusInput true "New status"
// @Success 200 {object} order.Order
// @Failure 400 {object} errorResponse "Invalid ID, JSON or status"
// @Failure 404 {object} errorResponse "Order not found"
// @Failure 409 {object} errorResponse "Status transition is not allowed"
// @Failure 500 {object} errorResponse "Internal error"
// @Router /api/v1/orders/{id}/status [patch]
func (h *Handler) updateStatus(w http.ResponseWriter, r *http.Request) {
	id, ok := readOrderID(w, r)
	if !ok {
		return
	}

	var input order.UpdateStatusInput
	if !readJSON(w, r, &input) {
		return
	}

	value, err := h.service.UpdateStatus(r.Context(), id, input.Status)
	if err != nil {
		h.writeServiceError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, value)
}

// @Summary Get order status history
// @Produce json
// @Param id path integer true "Order ID" minimum(1)
// @Success 200 {array} order.StatusChange
// @Failure 400 {object} errorResponse "Invalid ID"
// @Failure 404 {object} errorResponse "Order not found"
// @Failure 500 {object} errorResponse "Internal error"
// @Router /api/v1/orders/{id}/history [get]
func (h *Handler) getHistory(w http.ResponseWriter, r *http.Request) {
	id, ok := readOrderID(w, r)
	if !ok {
		return
	}

	history, err := h.service.History(r.Context(), id)
	if err != nil {
		h.writeServiceError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, history)
}

func readOrderID(w http.ResponseWriter, r *http.Request) (int64, bool) {
	id, err := strconv.ParseInt(chi.URLParam(r, "id"), 10, 64)
	if err != nil || id <= 0 {
		writeError(w, http.StatusBadRequest, "invalid order id", "INVALID_ORDER_ID")
		return 0, false
	}
	return id, true
}

func readJSON(w http.ResponseWriter, r *http.Request, value any) bool {
	decoder := json.NewDecoder(r.Body)
	if decoder.Decode(value) != nil || decoder.Decode(new(any)) != io.EOF {
		writeError(w, http.StatusBadRequest, "invalid JSON", "INVALID_JSON")
		return false
	}
	return true
}

func (h *Handler) writeServiceError(w http.ResponseWriter, err error) {
	switch {
	case errors.Is(err, order.ErrInvalidOrder):
		writeError(w, http.StatusBadRequest, "invalid order", "INVALID_ORDER")
	case errors.Is(err, order.ErrInvalidStatus):
		writeError(w, http.StatusBadRequest, "invalid status", "INVALID_STATUS")
	case errors.Is(err, order.ErrOrderNotFound):
		writeError(w, http.StatusNotFound, "order not found", "ORDER_NOT_FOUND")
	case errors.Is(err, order.ErrInvalidStatusTransition):
		writeError(w, http.StatusConflict, "status transition is not allowed", "INVALID_STATUS_TRANSITION")
	default:
		h.logger.Error("order service error", slog.String("error", err.Error()))
		writeError(w, http.StatusInternalServerError, "internal server error", "INTERNAL_ERROR")
	}
}

func writeError(w http.ResponseWriter, status int, message, code string) {
	writeJSON(w, status, errorResponse{Error: message, Code: code})
}

type healthResponse struct {
	Status string `json:"status"`
}

// @Summary Check service availability
// @Produce json
// @Success 200 {object} healthResponse
// @Router /health [get]
func (h *Handler) health(w http.ResponseWriter, _ *http.Request) {
	writeJSON(w, http.StatusOK, healthResponse{Status: "ok"})
}

// func (h *Handler) notImplemented(w http.ResponseWriter, _ *http.Request) {
// 	// TODO: replace this placeholder with separate handlers for every endpoint.
// 	writeJSON(w, http.StatusNotImplemented, errorResponse{
// 		Error: "endpoint is not implemented",
// 		Code:  "NOT_IMPLEMENTED",
// 	})
// }

type errorResponse struct {
	Error string `json:"error"`
	Code  string `json:"code"`
}

func writeJSON(w http.ResponseWriter, status int, value any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(value)
}
