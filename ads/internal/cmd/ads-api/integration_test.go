package main

import (
	"context"
	"crypto/rand"
	"database/sql"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
	"github.mpi-internal.com/leboncoin/backend-hiring-assessment/ads/internal/cmd/ads-api/dao/postgres"
	adshttp "github.mpi-internal.com/leboncoin/backend-hiring-assessment/ads/internal/cmd/ads-api/http"
	usersmock "github.mpi-internal.com/leboncoin/backend-hiring-assessment/users/pkg/mock"
)

const (
	countAds = "SELECT count(*) FROM ads WHERE user_id=$1"
	ownerA   = "abcdef01-0000-0000-0000-000000000001"
	ownerB   = "abcdef02-0000-0000-0000-000000000002"
	bike     = `{"title":"bike","price_cents":0,"photo_url":"https://example.com/b.jpg"}`
	car      = `{"title":"car","price_cents":200,"photo_url":"https://example.com/c.jpg"}`
	batch    = `{"ads":[` + bike + `,` + car + `]}`
)

type testStack struct {
	db       *sql.DB
	stores   [2]*postgres.DAO
	handlers [2]http.Handler
}

// Every test uses its own schema. Both API instances share the schema, never a connection pool.
func startTestStack(t *testing.T) *testStack {
	t.Helper()
	dsn := os.Getenv("TEST_DATABASE_URL")
	if dsn == "" {
		t.Skip("set TEST_DATABASE_URL to run PostgreSQL integration tests")
	}
	u, err := url.Parse(dsn)
	require.NoError(t, err)
	admin, err := sql.Open("pgx", dsn)
	require.NoError(t, err)
	t.Cleanup(func() { require.NoError(t, admin.Close()) })
	schema := "ads_test_" + strings.ToLower(rand.Text())
	ctx, cancel := context.WithTimeout(t.Context(), 15*time.Second)
	defer cancel()
	_, err = admin.ExecContext(ctx, "CREATE SCHEMA "+schema)
	require.NoError(t, err)
	t.Cleanup(func() {
		cleanup, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		_, err := admin.ExecContext(cleanup, "DROP SCHEMA "+schema+" CASCADE")
		require.NoError(t, err)
	})

	q := u.Query()
	q.Set("search_path", schema)
	u.RawQuery = q.Encode()
	db, err := sql.Open("pgx", u.String())
	require.NoError(t, err)
	t.Cleanup(func() { require.NoError(t, db.Close()) })
	var currentSchema string
	require.NoError(t, db.QueryRowContext(ctx, "SELECT current_schema()").Scan(&currentSchema))
	require.Equal(t, schema, currentSchema)
	migrations, err := filepath.Glob("dao/postgres/migrations/*.sql")
	require.NoError(t, err)
	require.NotEmpty(t, migrations)
	s := &testStack{db: db}
	for _, file := range migrations {
		data, err := os.ReadFile(file)
		require.NoError(t, err)
		_, err = db.ExecContext(ctx, string(data))
		require.NoError(t, err, file)
		if strings.HasPrefix(filepath.Base(file), "002_") {
			s.count(t, "SELECT count(*) FROM ads", 100)
		}
	}
	s.count(t, "SELECT count(*) FROM ads", 100)
	for i := range s.stores {
		store, err := postgres.New(ctx, u.String())
		require.NoError(t, err)
		t.Cleanup(func() { require.NoError(t, store.Close()) })
		s.stores[i] = store
		s.handlers[i] = adshttp.NewRouter(newUsecases(store, usersmock.New(t)), false)
	}
	return s
}

func (s *testStack) count(t *testing.T, query string, want int, args ...any) {
	t.Helper()
	var got int
	require.NoError(t, s.db.QueryRowContext(t.Context(), query, args...).Scan(&got))
	require.Equal(t, want, got, query)
}

func (s *testStack) request(instance int, method, path, owner, body, key string) *httptest.ResponseRecorder {
	r := httptest.NewRequest(method, path, strings.NewReader(body))
	r.Header.Set("Authorization", owner)
	if key != "" {
		r.Header.Set("Idempotency-Key", key)
	}
	w := httptest.NewRecorder()
	s.handlers[instance].ServeHTTP(w, r)
	return w
}

func concurrent(n int, call func(int) *httptest.ResponseRecorder) []*httptest.ResponseRecorder {
	responses := make([]*httptest.ResponseRecorder, n)
	start := make(chan struct{})
	var ready, done sync.WaitGroup
	ready.Add(n)
	for i := range n {
		done.Go(func() {
			ready.Done()
			<-start
			responses[i] = call(i % 2)
		})
	}
	ready.Wait()
	close(start)
	done.Wait()
	return responses
}

func TestPostgresListPrices(t *testing.T) {
	s := startTestStack(t)
	const amount = "2147483648"
	body := strings.Replace(bike, `"price_cents":0`, `"price_cents":`+amount, 1)
	require.Equal(t, 201, s.request(0, "POST", "/ads", ownerA, body, "").Code)
	w := s.request(1, "GET", "/ads?min_price_cents="+amount+"&max_price_cents="+amount, "", "", "")
	require.Equal(t, 200, w.Code)
	var page struct {
		Ads []map[string]json.RawMessage `json:"ads"`
	}
	require.NoError(t, json.Unmarshal(w.Body.Bytes(), &page))
	require.Len(t, page.Ads, 1)
	require.Equal(t, amount, string(page.Ads[0]["price_cents"]))
	require.NotContains(t, page.Ads[0], "username")
}

func TestPostgresDelete(t *testing.T) {
	s := startTestStack(t)
	w := s.request(0, "POST", "/ads", ownerA, bike, "")
	require.Equal(t, 201, w.Code)
	var ad struct {
		ID int64 `json:"id"`
	}
	require.NoError(t, json.Unmarshal(w.Body.Bytes(), &ad))
	path := fmt.Sprintf("/ads/%d", ad.ID)
	require.Equal(t, 404, s.request(1, "DELETE", path, ownerB, "", "").Code)
	s.count(t, "SELECT count(*) FROM ads WHERE id=$1", 1, ad.ID)
	responses := concurrent(2, func(i int) *httptest.ResponseRecorder { return s.request(i, "DELETE", path, ownerA, "", "") })
	require.ElementsMatch(t, []int{204, 404}, []int{responses[0].Code, responses[1].Code})
	require.Equal(t, 404, s.request(0, "DELETE", path, ownerA, "", "").Code)
	require.Equal(t, 404, s.request(1, "GET", path, "", "", "").Code)
	s.count(t, "SELECT count(*) FROM ads WHERE id=$1", 0, ad.ID)
}

func (s *testStack) importBatch(owner, body, key string) *httptest.ResponseRecorder {
	return s.request(0, "POST", "/ads/import", owner, body, key)
}

type lostResponse struct{ *httptest.ResponseRecorder }

func (lostResponse) Write([]byte) (int, error) { return 0, io.ErrClosedPipe }

func TestPostgresImport(t *testing.T) {
	t.Run("rollback on second insert and retry with the same key", func(t *testing.T) {
		s := startTestStack(t)
		_, err := s.db.Exec("ALTER TABLE ads ADD CONSTRAINT fail_second CHECK (title <> 'car')")
		require.NoError(t, err)
		require.Equal(t, 500, s.importBatch(ownerA, batch, "retry").Code)
		s.count(t, countAds, 0, ownerA)
		s.count(t, "SELECT count(*) FROM ad_imports", 0)
		_, err = s.db.Exec("ALTER TABLE ads DROP CONSTRAINT fail_second")
		require.NoError(t, err)
		w := s.importBatch(ownerA, batch, "retry")
		require.Equal(t, 201, w.Code)
		var result struct {
			IDs []int64 `json:"ids"`
		}
		require.NoError(t, json.Unmarshal(w.Body.Bytes(), &result))
		require.Len(t, result.IDs, 2)
		for i, title := range []string{"bike", "car"} {
			s.count(t, "SELECT count(*) FROM ads WHERE id=$1 AND title=$2 AND user_id=$3", 1, result.IDs[i], title, ownerA)
		}
		replay := s.importBatch(strings.ToUpper(ownerA), `{ "ads": [{"photo_url":"https://example.com/b.jpg","price_cents":0,"title":"bike"},`+car+`]}`, "retry")
		require.Equal(t, 201, replay.Code)
		require.Equal(t, w.Body.String(), replay.Body.String())
		require.Equal(t, 409, s.importBatch(ownerA, `{"ads":[`+car+`,`+bike+`]}`, "retry").Code)
		s.count(t, countAds, 2, ownerA)
	})

	t.Run("independent owners and legitimate copies", func(t *testing.T) {
		s := startTestStack(t)
		require.Equal(t, 201, s.importBatch(ownerA, batch, "retry").Code)
		require.Equal(t, 201, s.importBatch(ownerB, batch, "retry").Code)
		require.Equal(t, 201, s.importBatch(ownerA, batch, "another").Code)
		s.count(t, countAds, 4, ownerA)
		s.count(t, countAds, 2, ownerB)
	})
	t.Run("replay after losing the response", func(t *testing.T) {
		s := startTestStack(t)
		req := httptest.NewRequest("POST", "/ads/import", strings.NewReader(batch))
		req.Header.Set("Authorization", ownerB)
		req.Header.Set("Idempotency-Key", "lost")
		lost := lostResponse{httptest.NewRecorder()}
		s.handlers[0].ServeHTTP(lost, req)
		require.Equal(t, 201, lost.Code)
		require.Empty(t, lost.Body.String())
		replay := s.request(1, "POST", "/ads/import", ownerB, batch, "lost")
		require.Equal(t, 201, replay.Code)
		var stored []byte
		require.NoError(t, s.db.QueryRow("SELECT ad_ids FROM ad_imports WHERE user_id=$1 AND idempotency_key='lost'", ownerB).Scan(&stored))
		require.JSONEq(t, `{"ids":`+string(stored)+"}", replay.Body.String())
		s.count(t, countAds, 2, ownerB)

		var ids []int64
		require.NoError(t, json.Unmarshal(stored, &ids))
		require.Len(t, ids, 2)
		require.Equal(t, 204, s.request(0, "DELETE", fmt.Sprintf("/ads/%d", ids[0]), ownerB, "", "").Code)
		again := s.importBatch(ownerB, batch, "lost")
		require.Equal(t, 201, again.Code)
		require.Equal(t, replay.Body.String(), again.Body.String())
		s.count(t, countAds, 1, ownerB)
	})
	t.Run("failure saving IDs rolls back both ads and the key", func(t *testing.T) {
		s := startTestStack(t)
		_, err := s.db.Exec(`ALTER TABLE ad_imports ADD CONSTRAINT fail_result CHECK (ad_ids = '[]'::jsonb)`)
		require.NoError(t, err)
		require.Equal(t, 500, s.importBatch(ownerA, batch, "broken").Code)
		s.count(t, countAds, 0, ownerA)
		s.count(t, "SELECT count(*) FROM ad_imports", 0)
	})

	t.Run("two pools claim the same key", func(t *testing.T) {
		s := startTestStack(t)
		replies := concurrent(2, func(i int) *httptest.ResponseRecorder {
			return s.request(i, "POST", "/ads/import", ownerB, batch, "concurrent")
		})
		for _, w := range replies {
			require.Equal(t, 201, w.Code)
		}
		require.Equal(t, replies[0].Body.String(), replies[1].Body.String())
		s.count(t, countAds, 2, ownerB)
		s.count(t, "SELECT count(*) FROM ad_imports WHERE idempotency_key='concurrent'", 1)
	})
	t.Run("two different batches race for the same key", func(t *testing.T) {
		s := startTestStack(t)
		items := []string{bike, car}
		replies := concurrent(2, func(i int) *httptest.ResponseRecorder {
			return s.request(i, "POST", "/ads/import", ownerA, `{"ads":[`+items[i]+`]}`, "race")
		})
		require.ElementsMatch(t, []int{201, 409}, []int{replies[0].Code, replies[1].Code})
		s.count(t, countAds, 1, ownerA)
	})
	t.Run("unkeyed failure also rolls back all inserts", func(t *testing.T) {
		s := startTestStack(t)
		_, err := s.db.Exec("ALTER TABLE ads ADD CONSTRAINT fail_second CHECK (title <> 'car')")
		require.NoError(t, err)
		require.Equal(t, 500, s.importBatch(ownerA, batch, "").Code)
		s.count(t, countAds, 0, ownerA)
	})
	t.Run("empty batch is replayable", func(t *testing.T) {
		s := startTestStack(t)
		for range 2 {
			w := s.importBatch(ownerA, `{"ads":[]}`, "empty")
			require.Equal(t, 201, w.Code)
			require.JSONEq(t, `{"ids":[]}`, w.Body.String())
		}
		require.Equal(t, 409, s.importBatch(ownerA, batch, "empty").Code)
	})
	t.Run("no key permits repeated equal items", func(t *testing.T) {
		s := startTestStack(t)
		for range 2 {
			require.Equal(t, 201, s.importBatch(ownerA, `{"ads":[`+bike+`,`+bike+`]}`, "").Code)
		}
		s.count(t, countAds, 4, ownerA)
	})
}
