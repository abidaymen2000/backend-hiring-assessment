package http

import (
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/stretchr/testify/assert"
	testify "github.com/stretchr/testify/mock"
	"github.mpi-internal.com/leboncoin/backend-hiring-assessment/ads/internal/cmd/ads-api/dao"
	"github.mpi-internal.com/leboncoin/backend-hiring-assessment/ads/internal/cmd/ads-api/dao/mock"
	"github.mpi-internal.com/leboncoin/backend-hiring-assessment/ads/internal/cmd/ads-api/domain"
	"github.mpi-internal.com/leboncoin/backend-hiring-assessment/ads/internal/cmd/ads-api/usecase"
)

const testOwner = "abcdef01-0000-0000-0000-000000000001"

func TestDeleteAd(t *testing.T) {
	for _, tt := range []struct {
		name, id, auth string
		daoErr         error
		status         int
	}{
		{"owner", "42", "ABCDEF01-0000-0000-0000-000000000001", nil, 204},
		{"not owned or missing", "42", testOwner, dao.ErrNotFound, 404},
		{"database failure", "42", testOwner, errors.New("private database error"), 500},
		{"missing auth", "42", "", nil, 401},
		{"invalid auth", "42", "invalid", nil, 401},
		{"invalid ID", "abc", testOwner, nil, 400},
		{"nonpositive ID", "0", testOwner, nil, 400},
	} {
		t.Run(tt.name, func(t *testing.T) {
			store := mock.New(t)
			req := httptest.NewRequest(http.MethodDelete, "/ads/"+tt.id, nil)
			if tt.auth != "" {
				req.Header.Set("Authorization", tt.auth)
			}
			if tt.status != 401 && tt.status != 400 {
				store.On("DeleteAd", testify.Anything, domain.AdID(42), domain.UserID(testOwner)).Return(tt.daoErr).Once()
			}
			w := httptest.NewRecorder()
			NewRouter(Usecases{DeleteAd: usecase.NewDeleteAdFunc(store)}, false).ServeHTTP(w, req)
			assert.Equal(t, tt.status, w.Code)
			assert.Empty(t, w.Body.String())
		})
	}
}
