package dao

import (
	"context"
	"time"

	"github.mpi-internal.com/leboncoin/backend-hiring-assessment/ads/internal/cmd/ads-api/domain"
)

// Store reads and writes ads. It is implemented both by the DAO, where every call is its own transaction, and by a Tx opened from it.
type Store interface {
	// CreateAd inserts an ad and returns its generated identifier.
	CreateAd(ctx context.Context, req CreateAdRequest) (domain.AdID, error)
	// DeleteAd returns ErrNotFound if the ad is absent or belongs to another owner.
	DeleteAd(ctx context.Context, id domain.AdID, owner domain.UserID) error
	// GetAdByID returns a single ad, or ErrNotFound.
	GetAdByID(ctx context.Context, id domain.AdID) (domain.Ad, error)
	// SearchAds returns all ads matching the filters.
	SearchAds(ctx context.Context, req SearchAdsRequest) ([]domain.Ad, error)
}

// DAO stores and retrieves ads.
type DAO interface {
	Store
	// Begin opens a transaction. Every call made on the returned Tx is part of it, and the caller must end it with Commit or Rollback.
	Begin(ctx context.Context) (Tx, error)
}

// Tx is a Store scoped to an opened transaction.
type Tx interface {
	Store
	// LockPublisher serializes manual publications and returns the database time after waiting.
	LockPublisher(ctx context.Context, owner domain.UserID) (time.Time, error)
	// PublicationCount returns the count and first expiry for the given reference time.
	PublicationCount(ctx context.Context, owner domain.UserID, at time.Time) (int, time.Time, error)
	RecordPublication(ctx context.Context, owner domain.UserID, id domain.AdID, at time.Time) error
	// ReserveImport returns nil for a new key, or the original non-nil slice on replay.
	ReserveImport(ctx context.Context, owner domain.UserID, key string, hash []byte) ([]domain.AdID, error)
	SaveImportResult(ctx context.Context, owner domain.UserID, key string, ids []domain.AdID) error
	// Commit applies every change made through the transaction.
	Commit() error
	// Rollback discards every change made through the transaction. Calling it on an already committed transaction does nothing, so `defer func() { _ = tx.Rollback() }()` is a safe guard.
	Rollback() error
}

// SearchAdsRequest describes an ad search. Zero prices and empty strings disable their filters.
type SearchAdsRequest struct {
	OwnerID       domain.UserID
	MinPriceCents int64
	MaxPriceCents int64
	Title         string
}

// CreateAdRequest carries the data needed to create an ad.
type CreateAdRequest struct {
	Title      string
	PriceCents int64
	PhotoURL   string
	OwnerID    domain.UserID
	CreatedAt  *time.Time
}

const (
	// ErrNotFound is returned when no ad matches the requested identifier.
	ErrNotFound sentinelError = "ad not found"
	// ErrUnknownOwner is returned when an ad references a user that does not exist.
	ErrUnknownOwner   sentinelError = "unknown owner"
	ErrImportConflict sentinelError = "import key already used with different content"
)

type sentinelError string

// Error implements the error interface.
func (e sentinelError) Error() string { return string(e) }
