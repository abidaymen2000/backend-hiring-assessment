package http

import (
	"net/http"
	"regexp"

	"github.mpi-internal.com/leboncoin/backend-hiring-assessment/ads/internal/cmd/ads-api/domain"
	"github.mpi-internal.com/leboncoin/backend-hiring-assessment/ads/internal/cmd/ads-api/usecase"
	"github.mpi-internal.com/leboncoin/backend-hiring-assessment/common/middleware"
)

const (
	maxImportBytes = 1 << 20
	maxImportAds   = 100
)

var validImportKey = regexp.MustCompile(`^[!-~]{1,128}$`)

type importAdsBody struct {
	Ads []createAdBody `json:"ads"`
}

type importAdsResponse struct {
	IDs []domain.AdID `json:"ids"`
}

func handlerImportAds(importAds usecase.ImportAdsFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		keys := r.Header.Values("Idempotency-Key")
		if len(keys) > 1 || (len(keys) == 1 && !validImportKey.MatchString(keys[0])) {
			w.WriteHeader(http.StatusBadRequest)
			return
		}
		var body importAdsBody
		if !decodeBody(w, r, maxImportBytes, &body) {
			return
		}
		if body.Ads == nil {
			w.WriteHeader(http.StatusBadRequest)
			return
		}
		if len(body.Ads) > maxImportAds {
			w.WriteHeader(http.StatusRequestEntityTooLarge)
			return
		}

		req := usecase.ImportAdsRequest{
			OwnerID:        middleware.UserIDFromRequest(r),
			IdempotencyKey: r.Header.Get("Idempotency-Key"),
			Ads:            make([]usecase.AdInput, 0, len(body.Ads)),
		}
		for _, item := range body.Ads {
			ad, ok := item.input()
			if !ok {
				w.WriteHeader(http.StatusBadRequest)
				return
			}
			req.Ads = append(req.Ads, ad)
		}
		if len(req.Ads) == 0 && req.IdempotencyKey == "" {
			writeJSON(w, http.StatusCreated, importAdsResponse{IDs: []domain.AdID{}})
			return
		}
		ids, err := importAds(r.Context(), req)
		if err != nil {
			writeError(w, err)
			return
		}
		writeJSON(w, http.StatusCreated, importAdsResponse{IDs: ids})
	}
}
