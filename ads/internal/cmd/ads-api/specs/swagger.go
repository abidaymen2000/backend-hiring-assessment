// Package specs serves the embedded Ads API contract and Swagger UI.
package specs

import (
	"compress/gzip"
	"embed"
	"io"
	"net/http"

	"github.com/swaggest/swgui/v5/static"
)

//go:embed openapi.yaml swagger.html
var docs embed.FS

// Register exposes only the files used by the local documentation page.
func Register(mux *http.ServeMux) {
	mux.HandleFunc("GET /openapi.yaml", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/yaml")
		http.ServeFileFS(w, r, docs, "openapi.yaml")
	})
	mux.HandleFunc("GET /swagger/{$}", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		w.Header().Set("Content-Security-Policy", "connect-src 'self'; img-src 'self' data:; base-uri 'none'; frame-ancestors 'none'")
		http.ServeFileFS(w, r, docs, "swagger.html")
	})
	mux.HandleFunc("GET /swagger/favicon-32x32.png", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "image/png")
		http.ServeFileFS(w, r, static.FS, "favicon-32x32.png")
	})
	mux.HandleFunc("GET /swagger/swagger-ui.css", asset("swagger-ui.css.gz", "text/css"))
	mux.HandleFunc("GET /swagger/swagger-ui-bundle.js", asset("swagger-ui-bundle.js.gz", "text/javascript"))
}

// swgui stores its CSS and JavaScript compressed. Decode them for any HTTP client.
func asset(name, contentType string) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		file, err := static.FS.Open(name)
		if err != nil {
			http.NotFound(w, r)
			return
		}
		defer file.Close()
		reader, err := gzip.NewReader(file)
		if err != nil {
			w.WriteHeader(http.StatusInternalServerError)
			return
		}
		defer reader.Close()
		w.Header().Set("Content-Type", contentType)
		io.Copy(w, reader)
	}
}
