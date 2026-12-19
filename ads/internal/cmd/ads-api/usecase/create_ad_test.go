package usecase_test

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	adsdao "github.mpi-internal.com/leboncoin/backend-hiring-assessment/ads/internal/cmd/ads-api/dao"
	"github.mpi-internal.com/leboncoin/backend-hiring-assessment/ads/internal/cmd/ads-api/dao/mock"
	"github.mpi-internal.com/leboncoin/backend-hiring-assessment/ads/internal/cmd/ads-api/domain"
	"github.mpi-internal.com/leboncoin/backend-hiring-assessment/ads/internal/cmd/ads-api/usecase"
)

func TestCreateAd(t *testing.T) {
	ctx := context.Background()

	ucReq := usecase.CreateAdRequest{
		AdInput: usecase.AdInput{
			Title:      "mountain bike",
			PriceCents: 15000,
			PhotoURL:   "https://example.com/bike.jpg",
		},
		OwnerID: "user-1",
	}
	at := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)
	daoReq := adsdao.CreateAdRequest{
		CreatedAt:  &at,
		Title:      "mountain bike",
		PriceCents: 15000,
		PhotoURL:   "https://example.com/bike.jpg",
		OwnerID:    "user-1",
	}

	transaction := func(t *testing.T, count int) *mock.Mock {
		m := mock.New(t)
		m.On("Begin", ctx).Return(nil).Once()
		m.On("LockPublisher", ctx, ucReq.OwnerID).Return(at, nil).Once()
		m.On("PublicationCount", ctx, ucReq.OwnerID, at).Return(count, at.Add(time.Minute), nil).Once()
		m.On("Rollback").Return(nil).Once()
		return m
	}

	t.Run("nominal", func(t *testing.T) {
		m := transaction(t, 4)
		m.On("CreateAd", ctx, daoReq).Return(domain.AdID(7), nil).Once()
		m.On("RecordPublication", ctx, ucReq.OwnerID, domain.AdID(7), at).Return(nil).Once()
		m.On("Commit").Return(nil).Once()

		got, err := usecase.NewCreateAdFunc(m)(ctx, ucReq)

		require.NoError(t, err)
		assert.Equal(t, domain.AdID(7), got)
	})

	t.Run("error from dao", func(t *testing.T) {
		m := transaction(t, 0)
		dbErr := errors.New("connection reset")
		m.On("CreateAd", ctx, daoReq).Return(domain.AdID(0), dbErr)

		_, err := usecase.NewCreateAdFunc(m)(ctx, ucReq)

		require.Error(t, err)
		assert.ErrorIs(t, err, dbErr)
	})

	t.Run("quota exceeded", func(t *testing.T) {
		m := transaction(t, 5)
		_, err := usecase.NewCreateAdFunc(m)(ctx, ucReq)
		var quota *usecase.QuotaExceededError
		require.ErrorAs(t, err, &quota)
		assert.Equal(t, time.Minute, quota.RetryAfter)
	})

	t.Run("commit fails", func(t *testing.T) {
		m := transaction(t, 0)
		failure := errors.New("commit failed")
		m.On("CreateAd", ctx, daoReq).Return(domain.AdID(7), nil).Once()
		m.On("RecordPublication", ctx, ucReq.OwnerID, domain.AdID(7), at).Return(nil).Once()
		m.On("Commit").Return(failure).Once()
		id, err := usecase.NewCreateAdFunc(m)(ctx, ucReq)
		assert.Zero(t, id)
		require.ErrorIs(t, err, failure)
	})

	for _, bad := range []usecase.AdInput{
		{Title: " ", PhotoURL: "photo"},
		{Title: "bike", PhotoURL: ""},
		{Title: "bike", PhotoURL: "photo", PriceCents: -1},
	} {
		_, err := usecase.NewCreateAdFunc(mock.New(t))(ctx, usecase.CreateAdRequest{AdInput: bad, OwnerID: ucReq.OwnerID})
		require.ErrorIs(t, err, usecase.ErrInvalidAd)
	}
}
