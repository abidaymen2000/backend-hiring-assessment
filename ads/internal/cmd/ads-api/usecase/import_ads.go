package usecase

import (
	"context"
	"crypto/sha256"
	"encoding/json"
	"fmt"

	"github.mpi-internal.com/leboncoin/backend-hiring-assessment/ads/internal/cmd/ads-api/dao"
	"github.mpi-internal.com/leboncoin/backend-hiring-assessment/ads/internal/cmd/ads-api/domain"
)

type ImportAdsFunc func(context.Context, ImportAdsRequest) ([]domain.AdID, error)

type ImportAdsRequest struct {
	OwnerID        domain.UserID
	Ads            []AdInput
	IdempotencyKey string
}

func NewImportAdsFunc(store dao.DAO) ImportAdsFunc {
	return func(ctx context.Context, req ImportAdsRequest) ([]domain.AdID, error) {
		for _, ad := range req.Ads {
			if err := ad.validate(); err != nil {
				return nil, err
			}
		}

		key := req.IdempotencyKey
		var hash [sha256.Size]byte
		if key != "" {
			// Hash the ordered, typed inputs so JSON whitespace and object key order do not matter.
			payload, err := json.Marshal(req.Ads)
			if err != nil {
				return nil, fmt.Errorf("encode import inputs: %w", err)
			}
			hash = sha256.Sum256(payload)
		}

		tx, err := store.Begin(ctx)
		if err != nil {
			return nil, fmt.Errorf("begin import: %w", err)
		}
		defer func() { _ = tx.Rollback() }()

		if key != "" {
			ids, err := tx.ReserveImport(ctx, req.OwnerID, key, hash[:])
			if err != nil {
				return nil, fmt.Errorf("reserve import key: %w", err)
			}
			if ids != nil {
				return ids, nil
			}
		}

		ids := make([]domain.AdID, 0, len(req.Ads))
		for i, ad := range req.Ads {
			id, err := tx.CreateAd(ctx, ad.forOwner(req.OwnerID))
			if err != nil {
				return nil, fmt.Errorf("import ad %d: %w", i, err)
			}
			ids = append(ids, id)
		}
		if key != "" {
			if err := tx.SaveImportResult(ctx, req.OwnerID, key, ids); err != nil {
				return nil, fmt.Errorf("record import result: %w", err)
			}
		}
		if err := tx.Commit(); err != nil {
			return nil, fmt.Errorf("commit import: %w", err)
		}
		return ids, nil
	}
}
