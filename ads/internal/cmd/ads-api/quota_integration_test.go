package main

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http/httptest"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
)

const countEvents = "SELECT count(*) FROM manual_ad_publications WHERE user_id=$1"

func (s *testStack) publish(t *testing.T, owner string) int64 {
	t.Helper()
	w := s.request(0, "POST", "/ads", owner, bike, "")
	require.Equal(t, 201, w.Code)
	var ad struct {
		ID int64 `json:"id"`
	}
	require.NoError(t, json.Unmarshal(w.Body.Bytes(), &ad))
	return ad.ID
}

func TestPostgresConcurrentQuota(t *testing.T) {
	for _, initial := range []int{4, 0} {
		t.Run(fmt.Sprintf("starting_with_%d", initial), func(t *testing.T) {
			s := startTestStack(t)
			for range initial {
				s.publish(t, ownerA)
			}
			responses := concurrent(10, func(i int) *httptest.ResponseRecorder {
				owner := ownerA
				if i == 1 {
					owner = strings.ToUpper(owner)
				}
				return s.request(i, "POST", "/ads", owner, bike, "")
			})
			statuses := map[int]int{}
			for _, w := range responses {
				statuses[w.Code]++
				if w.Code == 429 {
					seconds, err := strconv.Atoi(w.Header().Get("Retry-After"))
					require.NoError(t, err)
					require.Positive(t, seconds)
					require.LessOrEqual(t, seconds, 86400)
				}
			}
			require.Equal(t, map[int]int{201: 5 - initial, 429: 5 + initial}, statuses)
			s.count(t, countAds, 5, ownerA)
			s.count(t, countEvents, 5, ownerA)
			s.count(t, `SELECT count(*) FROM ads a JOIN manual_ad_publications p
				ON a.id=p.ad_id AND a.created_at=p.published_at WHERE a.user_id=$1`, 5, ownerA)
			t.Logf("two pools, %d initial, 10 concurrent: %v, 5 ads and 5 publications", initial, statuses)
		})
	}
}

func TestPostgresPublisherLockCancellation(t *testing.T) {
	s := startTestStack(t)
	holder, err := s.stores[0].Begin(t.Context())
	require.NoError(t, err)
	defer holder.Rollback()
	_, err = holder.LockPublisher(t.Context(), ownerA)
	require.NoError(t, err)
	s.publish(t, ownerB)

	waiter, err := s.stores[1].Begin(t.Context())
	require.NoError(t, err)
	defer waiter.Rollback()
	ctx, cancel := context.WithTimeout(t.Context(), 150*time.Millisecond)
	defer cancel()
	_, err = waiter.LockPublisher(ctx, ownerA)
	require.Error(t, err)
	require.ErrorIs(t, ctx.Err(), context.DeadlineExceeded)
	require.NoError(t, holder.Rollback())
	s.publish(t, ownerA)
	s.count(t, countEvents, 1, ownerA)
	s.count(t, countEvents, 1, ownerB)
}

func TestPostgresQuota(t *testing.T) {
	s := startTestStack(t)
	s.count(t, "SELECT count(*) FROM manual_ad_publications", 0)
	require.Equal(t, 201, s.importBatch(ownerA, batch, "before").Code)
	s.count(t, countEvents, 0, ownerA)
	first := s.publish(t, ownerA)
	for range 4 {
		s.publish(t, ownerA)
	}
	require.Equal(t, 429, s.request(1, "POST", "/ads", ownerA, bike, "").Code)
	s.publish(t, ownerB)
	s.count(t, countEvents, 1, ownerB)
	require.Equal(t, 204, s.request(1, "DELETE", fmt.Sprintf("/ads/%d", first), ownerA, "", "").Code)
	require.Equal(t, 429, s.request(0, "POST", "/ads", ownerA, bike, "").Code)
	require.Equal(t, 201, s.importBatch(ownerA, batch, "after").Code)
	require.Equal(t, 201, s.importBatch(ownerA, batch, "").Code)
	s.count(t, countEvents, 5, ownerA)
	s.count(t, countAds, 10, ownerA)
	_, err := s.db.Exec("UPDATE manual_ad_publications SET published_at = now() - interval '25 hours' WHERE ad_id=$1", first)
	require.NoError(t, err)
	s.publish(t, ownerA)
	s.count(t, countEvents, 6, ownerA)
}

func TestPostgresQuotaBoundary(t *testing.T) {
	s := startTestStack(t)
	at := time.Date(2026, 3, 29, 3, 0, 0, 0, time.UTC)
	_, err := s.db.Exec("INSERT INTO manual_ad_publications (user_id,ad_id,published_at) VALUES ($1,1,$2)", ownerA, at.Add(-24*time.Hour))
	require.NoError(t, err)
	tx, err := s.stores[0].Begin(t.Context())
	require.NoError(t, err)
	defer tx.Rollback()
	for _, tt := range []struct {
		delta time.Duration
		want  int
	}{
		{-time.Microsecond, 1}, {0, 0}, {time.Microsecond, 0},
	} {
		count, expiry, err := tx.PublicationCount(t.Context(), ownerA, at.Add(tt.delta))
		require.NoError(t, err)
		require.Equal(t, tt.want, count)
		if count == 1 {
			require.True(t, expiry.Equal(at))
		}
	}
}

func TestPostgresQuotaExpiresWhileWaiting(t *testing.T) {
	s := startTestStack(t)
	first := s.publish(t, ownerA)
	for range 4 {
		s.publish(t, ownerA)
	}
	holder, err := s.db.BeginTx(t.Context(), nil)
	require.NoError(t, err)
	defer holder.Rollback()
	var pid int
	require.NoError(t, holder.QueryRowContext(t.Context(), `
		SELECT pg_backend_pid() FROM pg_advisory_xact_lock(hashtextextended($1::uuid::text, 0))`,
		ownerA).Scan(&pid))

	done := make(chan int, 1)
	go func() { done <- s.request(1, "POST", "/ads", ownerA, bike, "").Code }()
	require.Eventually(t, func() bool {
		var waiting bool
		err := s.db.QueryRowContext(t.Context(), `
			SELECT EXISTS (SELECT FROM pg_locks WHERE NOT granted AND $1 = ANY(pg_blocking_pids(pid)))`,
			pid).Scan(&waiting)
		return err == nil && waiting
	}, 5*time.Second, 10*time.Millisecond)

	// Put the expiry between the waiting statement's start and lock acquisition.
	_, err = holder.ExecContext(t.Context(), `
		UPDATE manual_ad_publications SET published_at = clock_timestamp() - interval '24 hours'
		WHERE ad_id = $1`, first)
	require.NoError(t, err)
	require.NoError(t, holder.Commit())
	require.Equal(t, 201, <-done)
	s.count(t, countEvents, 6, ownerA)
}

func TestPostgresFailedPublication(t *testing.T) {
	s := startTestStack(t)
	_, err := s.db.Exec("ALTER TABLE manual_ad_publications ADD CONSTRAINT fail_event CHECK (false)")
	require.NoError(t, err)
	require.Equal(t, 500, s.request(0, "POST", "/ads", ownerA, bike, "").Code)
	s.count(t, countEvents, 0, ownerA)
	s.count(t, countAds, 0, ownerA)
	_, err = s.db.Exec("ALTER TABLE manual_ad_publications DROP CONSTRAINT fail_event")
	require.NoError(t, err)
	_, err = s.db.Exec("ALTER TABLE ads ADD CONSTRAINT fail_ad CHECK (title <> 'bike')")
	require.NoError(t, err)
	require.Equal(t, 500, s.request(1, "POST", "/ads", ownerA, bike, "").Code)
	s.count(t, countEvents, 0, ownerA)
	s.count(t, countAds, 0, ownerA)
}
