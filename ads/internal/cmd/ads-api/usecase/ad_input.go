package usecase

import (
	"errors"
	"strings"

	"github.mpi-internal.com/leboncoin/backend-hiring-assessment/ads/internal/cmd/ads-api/dao"
	"github.mpi-internal.com/leboncoin/backend-hiring-assessment/ads/internal/cmd/ads-api/domain"
)

var ErrInvalidAd = errors.New("invalid ad")

// AdInput is shared by manual creation and import. The owner always comes from authentication.
type AdInput struct {
	Title      string `json:"title"`
	PriceCents int64  `json:"price_cents"`
	PhotoURL   string `json:"photo_url"`
}

func (ad AdInput) validate() error {
	if ad.PriceCents < 0 || strings.TrimSpace(ad.Title) == "" || strings.TrimSpace(ad.PhotoURL) == "" ||
		strings.ContainsRune(ad.Title, 0) || strings.ContainsRune(ad.PhotoURL, 0) {
		return ErrInvalidAd
	}
	return nil
}

func (ad AdInput) forOwner(owner domain.UserID) dao.CreateAdRequest {
	return dao.CreateAdRequest{OwnerID: owner, Title: ad.Title, PriceCents: ad.PriceCents, PhotoURL: ad.PhotoURL}
}
