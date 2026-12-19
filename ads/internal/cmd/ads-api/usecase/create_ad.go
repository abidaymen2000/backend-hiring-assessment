package usecase

import (
	"context"
	"fmt"
	"time"

	adsdao "github.mpi-internal.com/leboncoin/backend-hiring-assessment/ads/internal/cmd/ads-api/dao"
	"github.mpi-internal.com/leboncoin/backend-hiring-assessment/ads/internal/cmd/ads-api/domain"
)

const manualPublicationLimit = 5

type QuotaExceededError struct{ RetryAfter time.Duration }

func (*QuotaExceededError) Error() string { return "manual publication quota exceeded" }

type (
	// CreateAdFunc creates an ad owned by the calling user.
	CreateAdFunc func(ctx context.Context, req CreateAdRequest) (domain.AdID, error)

	// CreateAdRequest describes the ad to create. OwnerID is the authenticated user: a caller can never create an ad on behalf of someone else.
	CreateAdRequest struct {
		AdInput
		OwnerID domain.UserID
	}

	createAd struct {
		adDAO adsdao.DAO
	}
)

// NewCreateAdFunc returns a CreateAdFunc backed by the given DAO.
func NewCreateAdFunc(adDAO adsdao.DAO) CreateAdFunc {
	return createAd{adDAO: adDAO}.createAd
}

func (uc createAd) createAd(ctx context.Context, req CreateAdRequest) (domain.AdID, error) {
	if err := req.validate(); err != nil {
		return 0, err
	}
	tx, err := uc.adDAO.Begin(ctx)
	if err != nil {
		return 0, fmt.Errorf("begin publication: %w", err)
	}
	defer func() { _ = tx.Rollback() }()

	at, err := tx.LockPublisher(ctx, req.OwnerID)
	if err != nil {
		return 0, err
	}
	count, expiry, err := tx.PublicationCount(ctx, req.OwnerID, at)
	if err != nil {
		return 0, err
	}
	if count >= manualPublicationLimit {
		return 0, &QuotaExceededError{RetryAfter: expiry.Sub(at)}
	}

	ad := req.forOwner(req.OwnerID)
	ad.CreatedAt = &at
	adID, err := tx.CreateAd(ctx, ad)
	if err != nil {
		return 0, fmt.Errorf("unable to create ad: %w", err)
	}

	if err := tx.RecordPublication(ctx, req.OwnerID, adID, at); err != nil {
		return 0, err
	}
	if err := tx.Commit(); err != nil {
		return 0, fmt.Errorf("commit publication: %w", err)
	}
	return adID, nil
}
