package postgres

import (
	"context"
	"encoding/json"
	"fmt"

	"github.mpi-internal.com/leboncoin/backend-hiring-assessment/ads/internal/cmd/ads-api/dao"
	"github.mpi-internal.com/leboncoin/backend-hiring-assessment/ads/internal/cmd/ads-api/domain"
)

func (d *DAO) ReserveImport(ctx context.Context, owner domain.UserID, key string, hash []byte) ([]domain.AdID, error) {
	if d.tx == nil {
		return nil, errTransactionRequired
	}
	const reserve = `
		INSERT INTO ad_imports (user_id, idempotency_key, payload_hash)
		VALUES ($1, $2, $3)
		ON CONFLICT (user_id, idempotency_key) DO NOTHING`

	result, err := d.tx.ExecContext(ctx, reserve, owner.String(), key, hash)
	if err != nil {
		return nil, fmt.Errorf("reserve import: %w", err)
	}
	n, err := result.RowsAffected()
	if err != nil {
		return nil, fmt.Errorf("check import reservation: %w", err)
	}
	if n == 1 {
		return nil, nil
	}

	// A concurrent insert may have committed while we waited. Read its result
	// in a new READ COMMITTED snapshot.
	const replay = `
		SELECT payload_hash = $3, ad_ids FROM ad_imports
		WHERE user_id = $1 AND idempotency_key = $2`

	var matches bool
	var data []byte
	if err := d.tx.QueryRowContext(ctx, replay, owner.String(), key, hash).Scan(&matches, &data); err != nil {
		return nil, fmt.Errorf("read import result: %w", err)
	}
	if !matches {
		return nil, dao.ErrImportConflict
	}
	var ids []domain.AdID
	if err := json.Unmarshal(data, &ids); err != nil {
		return nil, fmt.Errorf("decode import result: %w", err)
	}
	return ids, nil
}

func (d *DAO) SaveImportResult(ctx context.Context, owner domain.UserID, key string, ids []domain.AdID) error {
	if d.tx == nil {
		return errTransactionRequired
	}
	const query = `UPDATE ad_imports SET ad_ids = $3 WHERE user_id = $1 AND idempotency_key = $2`
	data, err := json.Marshal(ids)
	if err != nil {
		return fmt.Errorf("encode import result: %w", err)
	}
	result, err := d.tx.ExecContext(ctx, query, owner.String(), key, data)
	if err != nil {
		return fmt.Errorf("save import result: %w", err)
	}
	n, err := result.RowsAffected()
	if err != nil {
		return fmt.Errorf("check saved import: %w", err)
	}
	if n != 1 {
		return fmt.Errorf("expected to update one import, got %d", n)
	}
	return nil
}
