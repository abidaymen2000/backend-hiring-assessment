package usecase_test

import (
	"context"
	"errors"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"
	"github.mpi-internal.com/leboncoin/backend-hiring-assessment/ads/internal/cmd/ads-api/dao"
	mockdao "github.mpi-internal.com/leboncoin/backend-hiring-assessment/ads/internal/cmd/ads-api/dao/mock"
	"github.mpi-internal.com/leboncoin/backend-hiring-assessment/ads/internal/cmd/ads-api/domain"
	"github.mpi-internal.com/leboncoin/backend-hiring-assessment/ads/internal/cmd/ads-api/usecase"
)

func TestImportAds(t *testing.T) {
	ctx := context.Background()
	input := usecase.AdInput{Title: "bike", PriceCents: 100, PhotoURL: "photo"}
	req := usecase.ImportAdsRequest{OwnerID: "owner", Ads: []usecase.AdInput{input, input, input}}
	item := dao.CreateAdRequest{Title: input.Title, PriceCents: input.PriceCents, PhotoURL: input.PhotoURL, OwnerID: req.OwnerID}
	failure := errors.New("database error")

	t.Run("rejects the entire batch before starting a transaction", func(t *testing.T) {
		m := mockdao.New(t)
		bad := req
		bad.Ads = []usecase.AdInput{input, {Title: " ", PhotoURL: "photo"}}
		_, err := usecase.NewImportAdsFunc(m)(ctx, bad)
		require.ErrorIs(t, err, usecase.ErrInvalidAd)
	})
	t.Run("begin error", func(t *testing.T) {
		m := mockdao.New(t)
		m.On("Begin", ctx).Return(failure).Once()
		_, err := usecase.NewImportAdsFunc(m)(ctx, req)
		require.ErrorIs(t, err, failure)
	})
	t.Run("stops at the second item and rolls back", func(t *testing.T) {
		m := mockdao.New(t)
		mock.InOrder(
			m.On("Begin", ctx).Return(nil).Once(),
			m.On("CreateAd", ctx, item).Return(domain.AdID(1), nil).Once(),
			m.On("CreateAd", ctx, item).Return(domain.AdID(0), failure).Once(),
			m.On("Rollback").Return(nil).Once(),
		)
		ids, err := usecase.NewImportAdsFunc(m)(ctx, req)
		require.ErrorIs(t, err, failure)
		assert.Nil(t, ids)
	})
	t.Run("does not return IDs on commit failure", func(t *testing.T) {
		m := mockdao.New(t)
		m.On("Begin", ctx).Return(nil).Once()
		m.On("CreateAd", ctx, item).Return(domain.AdID(1), nil).Times(3)
		m.On("Commit").Return(failure).Once()
		m.On("Rollback").Return(nil).Once()
		ids, err := usecase.NewImportAdsFunc(m)(ctx, req)
		require.ErrorIs(t, err, failure)
		assert.Nil(t, ids)
	})
}
