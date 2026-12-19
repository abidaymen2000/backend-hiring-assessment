package usecase_test

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
	"github.mpi-internal.com/leboncoin/backend-hiring-assessment/ads/internal/cmd/ads-api/dao/mock"
	"github.mpi-internal.com/leboncoin/backend-hiring-assessment/ads/internal/cmd/ads-api/domain"
	"github.mpi-internal.com/leboncoin/backend-hiring-assessment/ads/internal/cmd/ads-api/usecase"
	"github.mpi-internal.com/leboncoin/backend-hiring-assessment/users/pkg/api"
)

func TestUsernameFallback(t *testing.T) {
	for _, tt := range []struct {
		name   string
		status int
		body   string
	}{
		{"unknown user", 404, ""},
		{"server error", 500, ""},
		{"invalid JSON", 200, "{"},
		{"empty nickname", 200, `{"user_id":"owner","nickname":" "}`},
		{"wrong user", 200, `{"user_id":"another","nickname":"bob"}`},
		{"network error", 0, ""},
		{"timeout", 408, ""},
	} {
		t.Run(tt.name, func(t *testing.T) {
			srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				if tt.status == 408 {
					<-r.Context().Done()
					return
				}
				w.WriteHeader(tt.status)
				_, _ = w.Write([]byte(tt.body))
			}))
			defer srv.Close()
			timeout := time.Second
			if tt.status == 0 {
				srv.Close()
			}
			if tt.status == 408 {
				timeout = 100 * time.Millisecond
			}
			store := mock.New(t)
			ad := domain.Ad{ID: 42, UserID: "owner"}
			store.On("GetAdByID", t.Context(), ad.ID).Return(ad, nil).Once()
			got, err := usecase.NewGetAdByIDFunc(store, api.NewClient(srv.URL, timeout))(t.Context(), ad.ID)
			require.NoError(t, err)
			require.Equal(t, ad, got.Ad)
			require.Nil(t, got.Username)
		})
	}
}

func TestUsernameCancellation(t *testing.T) {
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	stopped := make(chan struct{})
	srv := httptest.NewServer(http.HandlerFunc(func(_ http.ResponseWriter, r *http.Request) {
		cancel()
		<-r.Context().Done()
		close(stopped)
	}))
	defer srv.Close()
	store := mock.New(t)
	ad := domain.Ad{ID: 42, UserID: "owner"}
	store.On("GetAdByID", ctx, ad.ID).Return(ad, nil).Once()
	_, err := usecase.NewGetAdByIDFunc(store, api.NewClient(srv.URL, time.Second))(ctx, ad.ID)
	require.ErrorIs(t, err, context.Canceled)
	select {
	case <-stopped:
	case <-time.After(2 * time.Second):
		t.Fatal("Users request was not canceled")
	}
}
