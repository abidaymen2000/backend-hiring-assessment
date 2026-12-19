package main

import (
	"errors"
	"os"
	"time"
)

// Config holds everything the API needs to start.
type Config struct {
	// HTTPAddr is the address the API listens on, for example ":8080".
	HTTPAddr string
	// DatabaseURL is the PostgreSQL connection string.
	DatabaseURL string
	// IdentityURL is the base URL of the identity service.
	IdentityURL string
	// IdentityTimeout bounds every call to the identity service.
	IdentityTimeout time.Duration
}

// Load reads the configuration from the environment.
func Load() (Config, error) {
	timeout, err := time.ParseDuration(text("IDENTITY_TIMEOUT", "2s"))
	if err != nil || timeout <= 0 {
		return Config{}, errors.New("IDENTITY_TIMEOUT must be a positive duration")
	}
	return Config{
		HTTPAddr:        text("HTTP_ADDR", ":8080"),
		DatabaseURL:     text("DATABASE_URL", "postgres://ads:ads@localhost:5432/ads?sslmode=disable"),
		IdentityURL:     text("IDENTITY_URL", "http://localhost:8081"),
		IdentityTimeout: timeout,
	}, nil
}

func text(name, fallback string) string {
	if value := os.Getenv(name); value != "" {
		return value
	}

	return fallback
}
