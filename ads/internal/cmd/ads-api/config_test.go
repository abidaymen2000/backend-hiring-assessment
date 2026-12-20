package main

import (
	"testing"
	"time"

	"github.com/stretchr/testify/require"
)

func TestIdentityTimeout(t *testing.T) {
	for _, value := range []string{"-2s", "0", "not-a-duration"} {
		t.Setenv("IDENTITY_TIMEOUT", value)
		_, err := Load()
		require.Error(t, err)
	}
	for value, want := range map[string]time.Duration{"": 2 * time.Second, "350ms": 350 * time.Millisecond} {
		t.Setenv("IDENTITY_TIMEOUT", value)
		cfg, err := Load()
		require.NoError(t, err)
		require.Equal(t, want, cfg.IdentityTimeout)
	}
}

func TestSwaggerEnabled(t *testing.T) {
	for value, want := range map[string]bool{"": false, "true": true, "false": false} {
		t.Setenv("SWAGGER_ENABLED", value)
		cfg, err := Load()
		require.NoError(t, err)
		require.Equal(t, want, cfg.SwaggerEnabled)
	}
	t.Setenv("SWAGGER_ENABLED", "invalid")
	_, err := Load()
	require.ErrorContains(t, err, "SWAGGER_ENABLED")
}
