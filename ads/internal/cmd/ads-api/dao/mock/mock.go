package mock

import (
	"context"
	"testing"
	"time"

	"github.com/stretchr/testify/mock"
	adsdao "github.mpi-internal.com/leboncoin/backend-hiring-assessment/ads/internal/cmd/ads-api/dao"
	"github.mpi-internal.com/leboncoin/backend-hiring-assessment/ads/internal/cmd/ads-api/domain"
)

// Mock is a testify-based implementation of dao.DAO.
type Mock struct {
	mock.Mock
}

// New returns a mock bound to the given test. Every expectation set on it is verified when the test finishes.
func New(t *testing.T) *Mock {
	t.Helper()

	m := &Mock{}
	m.Test(t)
	t.Cleanup(func() { m.AssertExpectations(t) })

	return m
}

// SearchAds returns the ads and the error set on the mock.
func (m *Mock) SearchAds(ctx context.Context, req adsdao.SearchAdsRequest) ([]domain.Ad, error) {
	args := m.Called(ctx, req)

	ads, _ := args.Get(0).([]domain.Ad)

	return ads, args.Error(1)
}

// GetAdByID returns the ad and the error set on the mock.
func (m *Mock) GetAdByID(ctx context.Context, id domain.AdID) (domain.Ad, error) {
	args := m.Called(ctx, id)

	ad, _ := args.Get(0).(domain.Ad)

	return ad, args.Error(1)
}

// CreateAd returns the ad and the error set on the mock.
func (m *Mock) CreateAd(ctx context.Context, req adsdao.CreateAdRequest) (domain.AdID, error) {
	args := m.Called(ctx, req)

	adID, _ := args.Get(0).(domain.AdID)

	return adID, args.Error(1)
}

func (m *Mock) DeleteAd(ctx context.Context, id domain.AdID, owner domain.UserID) error {
	return m.Called(ctx, id, owner).Error(0)
}

// Begin returns the mock itself as the transaction, so expectations stay set on a single object, and the error set on the mock.
func (m *Mock) Begin(ctx context.Context) (adsdao.Tx, error) {
	args := m.Called(ctx)

	if err := args.Error(0); err != nil {
		return nil, err
	}

	return m, nil
}

func (m *Mock) ReserveImport(ctx context.Context, owner domain.UserID, key string, hash []byte) ([]domain.AdID, error) {
	args := m.Called(ctx, owner, key, hash)
	ids, _ := args.Get(0).([]domain.AdID)
	return ids, args.Error(1)
}

func (m *Mock) SaveImportResult(ctx context.Context, owner domain.UserID, key string, ids []domain.AdID) error {
	return m.Called(ctx, owner, key, ids).Error(0)
}

func (m *Mock) LockPublisher(ctx context.Context, owner domain.UserID) (time.Time, error) {
	args := m.Called(ctx, owner)
	return args.Get(0).(time.Time), args.Error(1)
}

func (m *Mock) PublicationCount(ctx context.Context, owner domain.UserID, at time.Time) (int, time.Time, error) {
	args := m.Called(ctx, owner, at)
	return args.Int(0), args.Get(1).(time.Time), args.Error(2)
}

func (m *Mock) RecordPublication(ctx context.Context, owner domain.UserID, id domain.AdID, at time.Time) error {
	return m.Called(ctx, owner, id, at).Error(0)
}

// Commit returns the error set on the mock.
func (m *Mock) Commit() error {
	return m.Called().Error(0)
}

// Rollback returns the error set on the mock.
func (m *Mock) Rollback() error {
	return m.Called().Error(0)
}
