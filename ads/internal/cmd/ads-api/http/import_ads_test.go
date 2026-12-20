package http

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"github.mpi-internal.com/leboncoin/backend-hiring-assessment/ads/internal/cmd/ads-api/dao"
	"github.mpi-internal.com/leboncoin/backend-hiring-assessment/ads/internal/cmd/ads-api/domain"
	"github.mpi-internal.com/leboncoin/backend-hiring-assessment/ads/internal/cmd/ads-api/usecase"
)

const validItem = `{"title":"bike","price_cents":0,"photo_url":"https://example.com/bike.jpg"}`

func TestHandlerImportAds(t *testing.T) {
	const batch = `{"ads":[` + validItem + `,{"title":"car","price_cents":200000,"photo_url":"https://example.com/car.jpg"}]}`
	t.Run("passes the authenticated owner and the ordered batch once", func(t *testing.T) {
		calls := 0
		fn := func(ctx context.Context, req usecase.ImportAdsRequest) ([]domain.AdID, error) {
			calls++
			assert.Equal(t, domain.UserID(testOwner), req.OwnerID)
			assert.Equal(t, "batch-1", req.IdempotencyKey)
			assert.Equal(t, []usecase.AdInput{
				{Title: "bike", PriceCents: 0, PhotoURL: "https://example.com/bike.jpg"},
				{Title: "car", PriceCents: 200000, PhotoURL: "https://example.com/car.jpg"},
			}, req.Ads)
			return []domain.AdID{10, 11}, nil
		}
		w := post(t, Usecases{ImportAds: fn}, "/ads/import", batch, testOwner, "batch-1")
		assert.Equal(t, 1, calls)
		require.Equal(t, 201, w.Code)
		assert.JSONEq(t, `{"ids":[10,11]}`, w.Body.String())
	})
	t.Run("empty array returns empty IDs without a database call", func(t *testing.T) {
		w := post(t, Usecases{}, "/ads/import", `{"ads":[]}`, testOwner)
		require.Equal(t, 201, w.Code)
		assert.JSONEq(t, `{"ids":[]}`, w.Body.String())
	})
	for _, tt := range []struct {
		name   string
		err    error
		status int
	}{
		{"failed import", errors.New("database error"), 500},
		{"conflicting key", dao.ErrImportConflict, 409},
		{"invalid item", usecase.ErrInvalidAd, 400},
	} {
		t.Run(tt.name, func(t *testing.T) {
			fn := func(context.Context, usecase.ImportAdsRequest) ([]domain.AdID, error) { return nil, tt.err }
			w := post(t, Usecases{ImportAds: fn}, "/ads/import", batch, testOwner, "batch-1")
			assert.Equal(t, tt.status, w.Code)
			assert.Empty(t, w.Body.String())
		})
	}
}

func TestBodyLimitWithoutContentLength(t *testing.T) {
	body := validItem + strings.Repeat(" ", maxCreateBytes)
	r := httptest.NewRequest(http.MethodPost, "/ads", strings.NewReader(body))
	r.ContentLength = -1
	r.Header.Set("Authorization", testOwner)
	w := httptest.NewRecorder()
	NewRouter(Usecases{}, false).ServeHTTP(w, r)
	require.Equal(t, http.StatusRequestEntityTooLarge, w.Code)
}

func TestInvalidWriteRequests(t *testing.T) {
	const batch = `{"ads":[` + validItem + `]}`
	for _, tt := range []struct {
		name, path, body, owner string
		keys                    []string
		status                  int
	}{
		{"missing auth", "/ads/import", batch, "", nil, 401},
		{"invalid auth", "/ads", validItem, "invalid", nil, 401},
		{"missing price", "/ads", `{"title":"bike","photo_url":"photo"}`, testOwner, nil, 400},
		{"null price", "/ads", `{"price_cents":null}`, testOwner, nil, 400},
		{"unknown field", "/ads", `{"extra":true}`, testOwner, nil, 400},
		{"two objects", "/ads", validItem + validItem, testOwner, nil, 400},
		{"invalid suffix", "/ads/import", batch + "!", testOwner, nil, 400},
		{"invalid UTF-8", "/ads/import", strings.Replace(batch, "bike", "bike\xff", 1), testOwner, nil, 400},
		{"missing body", "/ads/import", "", testOwner, nil, 400},
		{"missing batch", "/ads/import", "{}", testOwner, nil, 400},
		{"null batch", "/ads/import", `{"ads":null}`, testOwner, nil, 400},
		{"null item", "/ads/import", `{"ads":[null]}`, testOwner, nil, 400},
		{"missing item price", "/ads/import", `{"ads":[{}]}`, testOwner, nil, 400},
		{"empty key", "/ads/import", batch, testOwner, []string{""}, 400},
		{"long key", "/ads/import", batch, testOwner, []string{strings.Repeat("k", 129)}, 400},
		{"ambiguous key", "/ads/import", batch, testOwner, []string{"k", "k"}, 400},
		{"key with spaces", "/ads/import", batch, testOwner, []string{"a b"}, 400},
		{"too many ads", "/ads/import", `{"ads":[` + strings.Repeat(validItem+",", maxImportAds) + validItem + `]}`, testOwner, nil, 413},
		{"large import", "/ads/import", batch + strings.Repeat(" ", maxImportBytes), testOwner, nil, 413},
		{"large ad", "/ads", validItem + strings.Repeat(" ", maxCreateBytes), testOwner, nil, 413},
	} {
		t.Run(tt.name, func(t *testing.T) {
			w := post(t, Usecases{}, tt.path, tt.body, tt.owner, tt.keys...)
			assert.Equal(t, tt.status, w.Code)
		})
	}
}

func post(t *testing.T, uc Usecases, path, body, owner string, keys ...string) *httptest.ResponseRecorder {
	t.Helper()
	r := httptest.NewRequest(http.MethodPost, path, strings.NewReader(body))
	if owner != "" {
		r.Header.Set("Authorization", owner)
	}
	for _, key := range keys {
		r.Header.Add("Idempotency-Key", key)
	}
	w := httptest.NewRecorder()
	NewRouter(uc, false).ServeHTTP(w, r)
	return w
}
