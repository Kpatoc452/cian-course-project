package httpapi

import (
	"context"
	"encoding/json"
	"errors"
	"log/slog"
	"net/http"

	"cian/internal/core"
)

func respond(w http.ResponseWriter, status int, data any) {
	w.Header().Set("Cache-Control", "no-store")
	if status == http.StatusNoContent {
		w.WriteHeader(status)
		return
	}
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	if err := json.NewEncoder(w).Encode(data); err != nil {
		slog.Warn("write response", "error", err)
	}
}
func failure(err error) (int, string) {
	switch {
	case errors.Is(err, errJSON):
		return http.StatusBadRequest, errJSON.Error()
	case errors.Is(err, errUnexpectedBody):
		return http.StatusBadRequest, errUnexpectedBody.Error()
	case errors.Is(err, core.ErrUnauthorized):
		return http.StatusUnauthorized, "unauthorized"
	case errors.Is(err, core.ErrForbidden):
		return http.StatusForbidden, "forbidden"
	case errors.Is(err, core.ErrNotFound):
		return http.StatusNotFound, "not found"
	case errors.Is(err, core.ErrConflict):
		return http.StatusConflict, "conflict"
	case errors.Is(err, core.ErrInvalid):
		return http.StatusUnprocessableEntity, "invalid input"
	case errors.Is(err, context.DeadlineExceeded):
		return http.StatusGatewayTimeout, "timeout"
	default:
		slog.Error("request failed", "error", err)
		return http.StatusInternalServerError, "internal error"
	}
}
