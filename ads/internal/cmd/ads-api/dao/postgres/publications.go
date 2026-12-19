package postgres

import (
	"context"
	"database/sql"
	"fmt"
	"time"

	"github.mpi-internal.com/leboncoin/backend-hiring-assessment/ads/internal/cmd/ads-api/domain"
)

func (d *DAO) LockPublisher(ctx context.Context, owner domain.UserID) (time.Time, error) {
	if d.tx == nil {
		return time.Time{}, errTransactionRequired
	}
	// The function in FROM takes the transaction lock before the clock is read.
	// Only the lock key is hashed. All data is scoped by the full UUID.
	const query = `
		SELECT clock_timestamp()
		FROM pg_advisory_xact_lock(hashtextextended($1::uuid::text, 0))`
	var at time.Time
	if err := d.tx.QueryRowContext(ctx, query, owner.String()).Scan(&at); err != nil {
		return time.Time{}, fmt.Errorf("lock publisher: %w", err)
	}
	return at, nil
}

func (d *DAO) PublicationCount(ctx context.Context, owner domain.UserID, at time.Time) (int, time.Time, error) {
	if d.tx == nil {
		return 0, time.Time{}, errTransactionRequired
	}
	// A separate statement after LockPublisher sees the previous writer's commit.
	const query = `
		SELECT count(*), min(published_at) + interval '24 hours'
		FROM manual_ad_publications
		WHERE user_id = $1
		  AND published_at > $2::timestamptz - interval '24 hours'
		  AND published_at <= $2`
	var count int
	var expiry sql.NullTime
	if err := d.tx.QueryRowContext(ctx, query, owner.String(), at).Scan(&count, &expiry); err != nil {
		return 0, time.Time{}, fmt.Errorf("count publications: %w", err)
	}
	return count, expiry.Time, nil
}

func (d *DAO) RecordPublication(ctx context.Context, owner domain.UserID, id domain.AdID, at time.Time) error {
	if d.tx == nil {
		return errTransactionRequired
	}
	const query = `INSERT INTO manual_ad_publications (user_id, ad_id, published_at) VALUES ($1, $2, $3)`
	if _, err := d.tx.ExecContext(ctx, query, owner.String(), int64(id), at); err != nil {
		return fmt.Errorf("record publication: %w", err)
	}
	return nil
}
