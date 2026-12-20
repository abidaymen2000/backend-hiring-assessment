package main

import (
	"context"
	"log/slog"
	"os"

	"github.mpi-internal.com/leboncoin/backend-hiring-assessment/ads/internal/cmd/ads-api/dao"
	"github.mpi-internal.com/leboncoin/backend-hiring-assessment/ads/internal/cmd/ads-api/dao/postgres"
	"github.mpi-internal.com/leboncoin/backend-hiring-assessment/ads/internal/cmd/ads-api/http"
	"github.mpi-internal.com/leboncoin/backend-hiring-assessment/ads/internal/cmd/ads-api/usecase"
	"github.mpi-internal.com/leboncoin/backend-hiring-assessment/common/httpserver"
	usersclient "github.mpi-internal.com/leboncoin/backend-hiring-assessment/users/pkg"
	"github.mpi-internal.com/leboncoin/backend-hiring-assessment/users/pkg/api"
)

func main() {
	if err := run(); err != nil {
		slog.Error("api stopped", "error", err)
		os.Exit(1)
	}
}

func run() error {
	ctx := context.Background()
	cfg, err := Load()
	if err != nil {
		return err
	}

	adDAO, err := postgres.New(ctx, cfg.DatabaseURL)
	if err != nil {
		return err
	}
	defer func() {
		if err := adDAO.Close(); err != nil {
			slog.Error("unable to close the database", "error", err)
		}
	}()

	users := api.NewClient(cfg.IdentityURL, cfg.IdentityTimeout)
	return httpserver.Run(ctx, cfg.HTTPAddr, http.NewRouter(newUsecases(adDAO, users), cfg.SwaggerEnabled))
}

func newUsecases(adDAO dao.DAO, users usersclient.UserClient) http.Usecases {
	return http.Usecases{
		CreateAd:  usecase.NewCreateAdFunc(adDAO),
		DeleteAd:  usecase.NewDeleteAdFunc(adDAO),
		ImportAds: usecase.NewImportAdsFunc(adDAO),
		GetAd:     usecase.NewGetAdByIDFunc(adDAO, users),
		ListAds:   usecase.NewListAdsFunc(adDAO),
	}
}
