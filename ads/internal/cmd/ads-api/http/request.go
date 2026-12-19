package http

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strconv"
	"unicode/utf8"

	"github.mpi-internal.com/leboncoin/backend-hiring-assessment/ads/internal/cmd/ads-api/domain"
)

func adIDFromURL(r *http.Request) (domain.AdID, error) {
	raw := r.PathValue("adID")

	id, err := strconv.ParseInt(raw, 10, 64)
	if err != nil || id <= 0 {
		return 0, fmt.Errorf("invalid ad id %q", raw)
	}

	return domain.AdID(id), nil
}

func decodeBody(w http.ResponseWriter, r *http.Request, limit int64, target any) bool {
	if r.ContentLength > limit {
		w.WriteHeader(http.StatusRequestEntityTooLarge)
		return false
	}
	data, err := io.ReadAll(http.MaxBytesReader(w, r.Body, limit))
	var tooLarge *http.MaxBytesError
	if errors.As(err, &tooLarge) {
		w.WriteHeader(http.StatusRequestEntityTooLarge)
		return false
	}
	// encoding/json silently replaces invalid UTF-8 before the import is hashed.
	if err != nil || !utf8.Valid(data) {
		w.WriteHeader(http.StatusBadRequest)
		return false
	}
	decoder := json.NewDecoder(bytes.NewReader(data))
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(target); err != nil || len(bytes.Trim(data[decoder.InputOffset():], " \t\r\n")) != 0 {
		w.WriteHeader(http.StatusBadRequest)
		return false
	}
	return true
}
