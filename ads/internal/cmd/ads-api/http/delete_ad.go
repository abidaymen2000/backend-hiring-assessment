package http

import (
	"net/http"

	"github.mpi-internal.com/leboncoin/backend-hiring-assessment/ads/internal/cmd/ads-api/usecase"
	"github.mpi-internal.com/leboncoin/backend-hiring-assessment/common/middleware"
)

func handlerDeleteAd(deleteAd usecase.DeleteAdFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		id, err := adIDFromURL(r)
		if err != nil {
			w.WriteHeader(http.StatusBadRequest)
			return
		}
		if err := deleteAd(r.Context(), id, middleware.UserIDFromRequest(r)); err != nil {
			writeError(w, err)
			return
		}
		w.WriteHeader(http.StatusNoContent)
	}
}
