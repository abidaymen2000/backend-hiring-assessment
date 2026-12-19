package http

import (
	"net/http"

	"github.mpi-internal.com/leboncoin/backend-hiring-assessment/ads/internal/cmd/ads-api/usecase"
	"github.mpi-internal.com/leboncoin/backend-hiring-assessment/common/middleware"
)

const maxCreateBytes = 64 << 10

type createAdBody struct {
	Title      string `json:"title"`
	PriceCents *int64 `json:"price_cents"`
	PhotoURL   string `json:"photo_url"`
}

func (b createAdBody) input() (usecase.AdInput, bool) {
	if b.PriceCents == nil {
		return usecase.AdInput{}, false
	}
	return usecase.AdInput{Title: b.Title, PriceCents: *b.PriceCents, PhotoURL: b.PhotoURL}, true
}

type createAdResponse struct {
	ID int64 `json:"id"`
}

func handlerCreateAd(createAd usecase.CreateAdFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		var body createAdBody
		if !decodeBody(w, r, maxCreateBytes, &body) {
			return
		}
		input, ok := body.input()
		if !ok {
			w.WriteHeader(http.StatusBadRequest)
			return
		}
		id, err := createAd(r.Context(), usecase.CreateAdRequest{AdInput: input, OwnerID: middleware.UserIDFromRequest(r)})
		if err != nil {
			writeError(w, err)
			return
		}
		writeJSON(w, http.StatusCreated, createAdResponse{ID: int64(id)})
	}
}
