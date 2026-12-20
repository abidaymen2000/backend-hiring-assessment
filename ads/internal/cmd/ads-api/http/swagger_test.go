package http

import (
	"net/http"
	"net/http/httptest"
	"os"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestSwagger(t *testing.T) {
	enabled := NewRouter(Usecases{}, true)
	disabled := NewRouter(Usecases{}, false)
	get := func(router http.Handler, path string) *httptest.ResponseRecorder {
		w := httptest.NewRecorder()
		router.ServeHTTP(w, httptest.NewRequest(http.MethodGet, path, nil))
		return w
	}

	t.Run("redirect", func(t *testing.T) {
		w := get(enabled, "/swagger")
		assert.Equal(t, http.StatusTemporaryRedirect, w.Code)
		assert.Equal(t, "/swagger/", w.Header().Get("Location"))
		assert.Equal(t, http.StatusNotFound, get(disabled, "/swagger").Code)
	})

	for _, tc := range []struct{ path, mediaType, content string }{
		{"/swagger/", "text/html", `url: "/openapi.yaml"`},
		{"/openapi.yaml", "application/yaml", `openapi: "3.0.3"`},
		{"/swagger/swagger-ui.css", "text/css", ".swagger-ui"},
		{"/swagger/swagger-ui-bundle.js", "text/javascript", "SwaggerUIBundle"},
		{"/swagger/favicon-32x32.png", "image/png", "\x89PNG"},
	} {
		t.Run(tc.path[1:], func(t *testing.T) {
			w := get(enabled, tc.path)
			require.Equal(t, http.StatusOK, w.Code)
			assert.Contains(t, w.Header().Get("Content-Type"), tc.mediaType)
			assert.Contains(t, w.Body.String(), tc.content)
			assert.Empty(t, w.Header().Get("Access-Control-Allow-Origin"))
			assert.Equal(t, http.StatusNotFound, get(disabled, tc.path).Code)
		})
	}

	t.Run("local contract only", func(t *testing.T) {
		spec, err := os.ReadFile("../specs/openapi.yaml")
		require.NoError(t, err)
		assert.Equal(t, spec, get(enabled, "/openapi.yaml").Body.Bytes())
		page := get(enabled, "/swagger/")
		assert.Contains(t, page.Header().Get("Content-Security-Policy"), "connect-src 'self'")
		assert.Contains(t, page.Body.String(), "validatorUrl: null")
		assert.Contains(t, page.Body.String(), "persistAuthorization: false")
		assert.Equal(t, http.StatusNotFound, get(enabled, "/swagger/openapi.yaml").Code)
	})

	t.Run("API routes remain independent", func(t *testing.T) {
		for _, router := range []http.Handler{enabled, disabled} {
			assert.Equal(t, http.StatusOK, get(router, "/health").Code)
			assert.Equal(t, http.StatusBadRequest, get(router, "/ads/0").Code)
			w := httptest.NewRecorder()
			router.ServeHTTP(w, httptest.NewRequest(http.MethodPost, "/ads", nil))
			assert.Equal(t, http.StatusUnauthorized, w.Code)
		}
	})
}
