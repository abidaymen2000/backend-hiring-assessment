package http

import (
	"encoding/json"
	"errors"
	"log/slog"
	"net/http"
	"strconv"
	"time"

	"github.mpi-internal.com/leboncoin/backend-hiring-assessment/ads/internal/cmd/ads-api/dao"
	"github.mpi-internal.com/leboncoin/backend-hiring-assessment/ads/internal/cmd/ads-api/usecase"
)

func writeError(w http.ResponseWriter, err error) {
	var quota *usecase.QuotaExceededError
	switch {
	case errors.As(err, &quota):
		seconds := (quota.RetryAfter + time.Second - 1) / time.Second
		w.Header().Set("Retry-After", strconv.FormatInt(max(1, int64(seconds)), 10))
		w.WriteHeader(http.StatusTooManyRequests)
	case errors.Is(err, usecase.ErrInvalidAd):
		w.WriteHeader(http.StatusBadRequest)
	case errors.Is(err, dao.ErrImportConflict):
		w.WriteHeader(http.StatusConflict)
	case errors.Is(err, dao.ErrNotFound):
		w.WriteHeader(http.StatusNotFound)
	default:
		w.WriteHeader(http.StatusInternalServerError)
	}
}

func writeJSON(w http.ResponseWriter, status int, body any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	if err := json.NewEncoder(w).Encode(body); err != nil {
		slog.Debug("unable to write JSON response", "status", status)
	}
}
