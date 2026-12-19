package usecase

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"strings"
	"sync/atomic"
	"time"

	"github.mpi-internal.com/leboncoin/backend-hiring-assessment/ads/internal/cmd/ads-api/dao"
	"github.mpi-internal.com/leboncoin/backend-hiring-assessment/ads/internal/cmd/ads-api/domain"
	usersclient "github.mpi-internal.com/leboncoin/backend-hiring-assessment/users/pkg"
	"github.mpi-internal.com/leboncoin/backend-hiring-assessment/users/pkg/api"
)

type AdDetails struct {
	domain.Ad
	Username *string
}

type GetAdByIDFunc func(ctx context.Context, id domain.AdID) (AdDetails, error)

func NewGetAdByIDFunc(store dao.Store, users usersclient.UserClient) GetAdByIDFunc {
	var nextWarning atomic.Int64
	return func(ctx context.Context, id domain.AdID) (AdDetails, error) {
		ad, err := store.GetAdByID(ctx, id)
		if err != nil {
			return AdDetails{}, fmt.Errorf("unable to get ad %s: %w", id, err)
		}

		result := AdDetails{Ad: ad}
		user, err := users.GetUserByID(ctx, ad.UserID)
		if ctx.Err() != nil {
			return AdDetails{}, ctx.Err()
		}
		if errors.Is(err, api.ErrNotFound) {
			return result, nil
		}
		if err == nil && user.UserID == ad.UserID && strings.TrimSpace(user.Nickname) != "" {
			result.Username = &user.Nickname
			return result, nil
		}

		// Limit outage logs on the read path. Raw client errors may include the user URL.
		now := time.Now().Unix()
		if next := nextWarning.Load(); now >= next && nextWarning.CompareAndSwap(next, now+60) {
			reason := "invalid response"
			if errors.Is(err, context.DeadlineExceeded) {
				reason = "timeout"
			} else if err != nil {
				reason = "request failed"
			}
			slog.Warn("serving ad without username", "reason", reason)
		}
		return result, nil
	}
}
