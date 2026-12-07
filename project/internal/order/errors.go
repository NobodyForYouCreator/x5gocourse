package order

import "errors"

var (
	ErrOrderNotFound           = errors.New("order not found")
	ErrInvalidOrder            = errors.New("invalid order")
	ErrInvalidStatus           = errors.New("invalid status")
	ErrStatusChanged           = errors.New("order status changed concurrently")
	ErrInvalidStatusTransition = errors.New("invalid status transition")
)
