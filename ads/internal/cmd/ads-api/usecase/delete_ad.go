package usecase

import (
	"context"
	"fmt"

	"github.mpi-internal.com/leboncoin/backend-hiring-assessment/ads/internal/cmd/ads-api/dao"
	"github.mpi-internal.com/leboncoin/backend-hiring-assessment/ads/internal/cmd/ads-api/domain"
)

type DeleteAdFunc func(ctx context.Context, id domain.AdID, owner domain.UserID) error

func NewDeleteAdFunc(store dao.Store) DeleteAdFunc {
	return func(ctx context.Context, id domain.AdID, owner domain.UserID) error {
		if err := store.DeleteAd(ctx, id, owner); err != nil {
			return fmt.Errorf("unable to delete ad %s: %w", id, err)
		}
		return nil
	}
}
