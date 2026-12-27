// SPDX-FileCopyrightText: 2026 Juan Medina
// SPDX-License-Identifier: MIT

//go:build integration

package journeys

import (
	"context"
	"crypto/ed25519"
	"crypto/rand"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"sync/atomic"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/juan-medina/yurnik/internal/auth"
	"github.com/juan-medina/yurnik/internal/db"
)

var testUserSeq atomic.Uint64

func connectTestDB(t *testing.T) *pgxpool.Pool {
	t.Helper()
	dsn := os.Getenv("TEST_DATABASE_URL")
	if dsn == "" {
		t.Fatal("TEST_DATABASE_URL must be set when running integration tests")
	}
	pool, err := db.Connect(context.Background(), dsn)
	if err != nil {
		t.Fatalf("connect api: %v", err)
	}
	t.Cleanup(pool.Close)
	return pool
}

func createTestUser(t *testing.T, pool *pgxpool.Pool) string {
	t.Helper()
	ctx := context.Background()
	var id string
	seq := testUserSeq.Add(1)
	providerID := fmt.Sprintf("%s-%d", t.Name(), seq)
	handle := fmt.Sprintf("journeysuser%d", seq)
	err := pool.QueryRow(ctx, `
		INSERT INTO users (provider, provider_id, handle, name)
		VALUES ('test', $1, $2, 'Test User')
		ON CONFLICT (provider, provider_id) DO UPDATE SET name = EXCLUDED.name
		RETURNING id
	`, providerID, handle).Scan(&id)
	if err != nil {
		t.Fatalf("create test user: %v", err)
	}
	t.Cleanup(func() {
		_, _ = pool.Exec(ctx, "DELETE FROM users WHERE id = $1", id)
	})
	return id
}

func TestExclude_deletesAllMatchingPendingByExeAndHash(t *testing.T) {
	pool := connectTestDB(t)
	_, jwtPriv, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		t.Fatalf("generate jwt key: %v", err)
	}
	h := NewHandler(pool, jwtPriv)
	mux := http.NewServeMux()
	h.Register(mux)

	ctx := context.Background()
	userA := createTestUser(t, pool)
	userB := createTestUser(t, pool)
	tokenA, err := auth.CreateSessionJWT(userA, jwtPriv)
	if err != nil {
		t.Fatalf("create session jwt: %v", err)
	}

	base := time.Now().UTC().Add(-3 * time.Hour).Truncate(time.Second)
	ended1 := base.Add(5 * time.Minute)
	start2 := base.Add(30 * time.Minute)
	ended2 := start2.Add(5 * time.Minute)
	start3 := base.Add(60 * time.Minute)
	ended3 := start3.Add(5 * time.Minute)

	hashA := "hash-a"
	hashB := "hash-b"

	pendingA1, err := db.UpsertPendingJourney(ctx, pool, userA, "client.exe", &hashA, "Client A", base, nil, &ended1)
	if err != nil {
		t.Fatalf("insert pendingA1: %v", err)
	}
	if _, err := db.UpsertPendingJourney(ctx, pool, userA, "client.exe", &hashA, "Client A", start2, nil, &ended2); err != nil {
		t.Fatalf("insert pendingA2: %v", err)
	}
	pendingADiffHash, err := db.UpsertPendingJourney(ctx, pool, userA, "client.exe", &hashB, "Client B", start3, nil, &ended3)
	if err != nil {
		t.Fatalf("insert pendingADiffHash: %v", err)
	}
	pendingADiffExe, err := db.UpsertPendingJourney(ctx, pool, userA, "other.exe", &hashA, "Other", base, nil, &ended1)
	if err != nil {
		t.Fatalf("insert pendingADiffExe: %v", err)
	}
	pendingB, err := db.UpsertPendingJourney(ctx, pool, userB, "client.exe", &hashA, "Client A", base, nil, &ended1)
	if err != nil {
		t.Fatalf("insert pendingB: %v", err)
	}

	r := httptest.NewRequest(http.MethodPost, "/api/players/me/journeys/pending/"+pendingA1+"/exclude", nil)
	r.AddCookie(&http.Cookie{Name: "yurnik_session", Value: tokenA})
	w := httptest.NewRecorder()
	mux.ServeHTTP(w, r)

	if w.Code != http.StatusNoContent {
		t.Fatalf("status = %d, want %d (body: %s)", w.Code, http.StatusNoContent, w.Body.String())
	}

	remainingA, err := db.ListPendingJourneys(ctx, pool, userA)
	if err != nil {
		t.Fatalf("ListPendingJourneys userA: %v", err)
	}
	if len(remainingA) != 2 {
		t.Fatalf("userA remaining pending = %d, want 2 (%+v)", len(remainingA), remainingA)
	}
	remainingIDs := map[string]bool{}
	for _, p := range remainingA {
		remainingIDs[p.ID] = true
	}
	if !remainingIDs[pendingADiffHash] || !remainingIDs[pendingADiffExe] {
		t.Errorf("userA remaining IDs = %v, want %s and %s", remainingIDs, pendingADiffHash, pendingADiffExe)
	}

	remainingB, err := db.ListPendingJourneys(ctx, pool, userB)
	if err != nil {
		t.Fatalf("ListPendingJourneys userB: %v", err)
	}
	if len(remainingB) != 1 || remainingB[0].ID != pendingB {
		t.Errorf("userB remaining pending = %+v, want [%s]", remainingB, pendingB)
	}

	excludedA, err := db.IsExcluded(ctx, pool, userA, "client.exe", hashA)
	if err != nil || !excludedA {
		t.Errorf("IsExcluded(client.exe, hashA) = %v, %v; want true, nil", excludedA, err)
	}
	excludedB, err := db.IsExcluded(ctx, pool, userA, "client.exe", hashB)
	if err != nil || excludedB {
		t.Errorf("IsExcluded(client.exe, hashB) = %v, %v; want false, nil", excludedB, err)
	}
}

func TestExclude_alreadyExcludedSucceedsAndDeletesAllMatchingPending(t *testing.T) {
	pool := connectTestDB(t)
	_, jwtPriv, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		t.Fatalf("generate jwt key: %v", err)
	}
	h := NewHandler(pool, jwtPriv)
	mux := http.NewServeMux()
	h.Register(mux)

	ctx := context.Background()
	userID := createTestUser(t, pool)
	token, err := auth.CreateSessionJWT(userID, jwtPriv)
	if err != nil {
		t.Fatalf("create session jwt: %v", err)
	}

	hash := "hash1"
	if err := db.InsertExclusion(ctx, pool, userID, "Discord.exe", hash); err != nil {
		t.Fatalf("InsertExclusion: %v", err)
	}

	base := time.Now().UTC().Add(-2 * time.Hour).Truncate(time.Second)
	ended1 := base.Add(5 * time.Minute)
	start2 := base.Add(30 * time.Minute)
	ended2 := start2.Add(5 * time.Minute)

	pending1, err := db.UpsertPendingJourney(ctx, pool, userID, "Discord.exe", &hash, "Discord", base, nil, &ended1)
	if err != nil {
		t.Fatalf("insert pending1: %v", err)
	}
	if _, err := db.UpsertPendingJourney(ctx, pool, userID, "Discord.exe", &hash, "Discord", start2, nil, &ended2); err != nil {
		t.Fatalf("insert pending2: %v", err)
	}

	r := httptest.NewRequest(http.MethodPost, "/api/players/me/journeys/pending/"+pending1+"/exclude", nil)
	r.AddCookie(&http.Cookie{Name: "yurnik_session", Value: token})
	w := httptest.NewRecorder()
	mux.ServeHTTP(w, r)

	if w.Code != http.StatusNoContent {
		t.Fatalf("status = %d, want %d (body: %s)", w.Code, http.StatusNoContent, w.Body.String())
	}

	pending, err := db.ListPendingJourneys(ctx, pool, userID)
	if err != nil {
		t.Fatalf("ListPendingJourneys: %v", err)
	}
	if len(pending) != 0 {
		t.Errorf("got %d pending journeys, want 0", len(pending))
	}

	exs, err := db.ListExclusions(ctx, pool, userID)
	if err != nil {
		t.Fatalf("ListExclusions: %v", err)
	}
	if len(exs) != 1 {
		t.Errorf("got %d exclusions (%+v), want 1", len(exs), exs)
	}
}
