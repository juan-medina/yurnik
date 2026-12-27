// SPDX-FileCopyrightText: 2026 Juan Medina
// SPDX-License-Identifier: MIT

//go:build integration

package db_test

import (
	"context"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/juan-medina/yurnik/internal/db"
)

func insertRecapTestGame(t *testing.T, pool *pgxpool.Pool, igdbID int, name string, releaseYear int, genres []string) {
	t.Helper()
	ctx := context.Background()
	_, err := pool.Exec(ctx, `
		INSERT INTO igdb_games (igdb_id, name, genres, release_year)
		VALUES ($1, $2, $3, $4)
		ON CONFLICT (igdb_id) DO UPDATE
		  SET name = EXCLUDED.name,
		      genres = EXCLUDED.genres,
		      release_year = EXCLUDED.release_year
	`, igdbID, name, genres, releaseYear)
	if err != nil {
		t.Fatalf("insert recap test game %d: %v", igdbID, err)
	}
	t.Cleanup(func() { cleanupTestGame(ctx, pool, igdbID) })
}

func insertRecapTestJourney(t *testing.T, pool *pgxpool.Pool, userID string, igdbID int, playedAt time.Time, startedAt time.Time, duration int, logText *string) string {
	t.Helper()
	ctx := context.Background()
	var id string
	err := pool.QueryRow(ctx, `
		INSERT INTO journeys (user_id, igdb_id, started_at, ended_at, duration_seconds, log, played_at)
		VALUES ($1, $2, $3, $4, $5, $6, $7)
		RETURNING id
	`, userID, igdbID, startedAt, startedAt.Add(time.Duration(duration)*time.Second), duration, logText, playedAt).Scan(&id)
	if err != nil {
		t.Fatalf("insert recap test journey: %v", err)
	}
	t.Cleanup(func() {
		_, _ = pool.Exec(ctx, "DELETE FROM journeys WHERE id = $1", id)
	})
	return id
}

func insertRecapTestBacklog(t *testing.T, pool *pgxpool.Pool, userID string, igdbID int) {
	t.Helper()
	ctx := context.Background()
	_, err := pool.Exec(ctx, `
		INSERT INTO backlog_entries (player_id, igdb_id)
		VALUES ($1, $2)
		ON CONFLICT (player_id, igdb_id) DO NOTHING
	`, userID, igdbID)
	if err != nil {
		t.Fatalf("insert recap test backlog: %v", err)
	}
	t.Cleanup(func() {
		_, _ = pool.Exec(ctx, "DELETE FROM backlog_entries WHERE player_id = $1 AND igdb_id = $2", userID, igdbID)
	})
}

func TestGetPlayerRecap_YearlyAndMonthly(t *testing.T) {
	pool := connectTestDB(t)
	ctx := context.Background()

	userID := createTestUser(t, pool)

	insertRecapTestGame(t, pool, 991001, "Elden Ring", 2022, []string{"RPG", "Action"})
	insertRecapTestGame(t, pool, 991002, "Chrono Trigger", 1995, []string{"RPG"})
	insertRecapTestGame(t, pool, 991003, "Hades II", 2025, []string{"Action", "Indie"})

	insertRecapTestBacklog(t, pool, userID, 991002)

	logA := "Short note."
	logB := "Beat the secret boss after three hours of tries!"
	logC := "Started a cozy run."

	// 2025-11: 3-day streak (Nov 10, 11, 12) + gap + Nov 20; also 2025-05 entry.
	d1 := time.Date(2025, 5, 4, 0, 0, 0, 0, time.UTC)
	d2 := time.Date(2025, 11, 10, 0, 0, 0, 0, time.UTC)
	d3 := time.Date(2025, 11, 11, 0, 0, 0, 0, time.UTC)
	d4 := time.Date(2025, 11, 12, 0, 0, 0, 0, time.UTC)
	d5 := time.Date(2025, 11, 20, 0, 0, 0, 0, time.UTC)

	insertRecapTestJourney(t, pool, userID, 991003, d1, d1.Add(10*time.Hour), 3600, nil)
	insertRecapTestJourney(t, pool, userID, 991001, d2, d2.Add(10*time.Hour), 7200, &logA)
	j3 := insertRecapTestJourney(t, pool, userID, 991001, d3, d3.Add(10*time.Hour), 10800, &logB)
	insertRecapTestJourney(t, pool, userID, 991002, d4, d4.Add(10*time.Hour), 5400, &logC)
	insertRecapTestJourney(t, pool, userID, 991001, d5, d5.Add(10*time.Hour), 1800, nil)

	// Yearly 2025 recap.
	yrStart := time.Date(2025, 1, 1, 0, 0, 0, 0, time.UTC)
	yrEnd := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)
	yr, err := db.GetPlayerRecap(ctx, pool, userID, yrStart, yrEnd, false)
	if err != nil {
		t.Fatalf("GetPlayerRecap year: %v", err)
	}

	if yr.JourneyCount != 5 {
		t.Errorf("JourneyCount = %d, want 5", yr.JourneyCount)
	}
	if yr.TotalSeconds != 28800 {
		t.Errorf("TotalSeconds = %d, want 28800", yr.TotalSeconds)
	}
	if yr.UniqueGames != 3 {
		t.Errorf("UniqueGames = %d, want 3", yr.UniqueGames)
	}
	if yr.ActiveDays != 5 {
		t.Errorf("ActiveDays = %d, want 5", yr.ActiveDays)
	}
	if yr.LongestStreakDays != 3 {
		t.Errorf("LongestStreakDays = %d, want 3", yr.LongestStreakDays)
	}
	if yr.BacklogTackled != 1 {
		t.Errorf("BacklogTackled = %d, want 1", yr.BacklogTackled)
	}
	if yr.LongestSession == nil || yr.LongestSession.JourneyID != j3 {
		t.Errorf("LongestSession = %+v, want journey %s", yr.LongestSession, j3)
	}
	if yr.FirstJourney == nil || yr.FirstJourney.IGDBID != 991003 {
		t.Errorf("FirstJourney = %+v, want IGDB 991003", yr.FirstJourney)
	}
	if yr.LastJourney == nil || yr.LastJourney.IGDBID != 991001 {
		t.Errorf("LastJourney = %+v, want IGDB 991001", yr.LastJourney)
	}
	if len(yr.TopGames) != 3 || yr.TopGames[0].IGDBID != 991001 || yr.TopGames[0].TotalSeconds != 19800 {
		t.Errorf("TopGames = %+v, want Elden Ring first with 19800s", yr.TopGames)
	}
	// Full-duration genre credit: RPG gets Elden Ring (19800) + Chrono Trigger (5400) = 25200.
	if len(yr.GenreHours) == 0 || yr.GenreHours[0].Genre != "RPG" || yr.GenreHours[0].Seconds != 25200 {
		t.Errorf("GenreHours = %+v, want RPG = 25200 first", yr.GenreHours)
	}
	if yr.OldestGame == nil || yr.OldestGame.IGDBID != 991002 || yr.OldestGame.ReleaseYear != 1995 {
		t.Errorf("OldestGame = %+v, want Chrono Trigger 1995", yr.OldestGame)
	}
	if yr.NewestGame == nil || yr.NewestGame.IGDBID != 991003 || yr.NewestGame.ReleaseYear != 2025 {
		t.Errorf("NewestGame = %+v, want Hades II 2025", yr.NewestGame)
	}
	if len(yr.ActivityBuckets) != 12 || yr.ActivityBuckets[4].Seconds != 3600 || yr.ActivityBuckets[10].Seconds != 25200 {
		t.Errorf("ActivityBuckets unexpected: may=%+v nov=%+v", yr.ActivityBuckets[4], yr.ActivityBuckets[10])
	}
	if len(yr.AvailablePeriods.Years) != 1 || yr.AvailablePeriods.Years[0] != "2025" {
		t.Errorf("AvailablePeriods.Years = %v, want [2025]", yr.AvailablePeriods.Years)
	}
	if len(yr.AvailablePeriods.Months) != 2 || yr.AvailablePeriods.Months[0] != "2025-11" || yr.AvailablePeriods.Months[1] != "2025-05" {
		t.Errorf("AvailablePeriods.Months = %v, want [2025-11 2025-05]", yr.AvailablePeriods.Months)
	}

	// Monthly 2025-11 recap.
	mStart := time.Date(2025, 11, 1, 0, 0, 0, 0, time.UTC)
	mEnd := time.Date(2025, 12, 1, 0, 0, 0, 0, time.UTC)
	mo, err := db.GetPlayerRecap(ctx, pool, userID, mStart, mEnd, true)
	if err != nil {
		t.Fatalf("GetPlayerRecap month: %v", err)
	}
	if mo.JourneyCount != 4 || mo.UniqueGames != 2 || mo.TotalSeconds != 25200 {
		t.Errorf("monthly totals unexpected: %+v", mo)
	}
	if len(mo.ActivityBuckets) != 30 {
		t.Errorf("monthly ActivityBuckets len = %d, want 30", len(mo.ActivityBuckets))
	}
	if len(mo.WeekdayBuckets) != 7 {
		t.Errorf("monthly WeekdayBuckets len = %d, want 7", len(mo.WeekdayBuckets))
	}

	// Empty period 2024.
	emptyStart := time.Date(2024, 1, 1, 0, 0, 0, 0, time.UTC)
	emptyEnd := time.Date(2025, 1, 1, 0, 0, 0, 0, time.UTC)
	empty, err := db.GetPlayerRecap(ctx, pool, userID, emptyStart, emptyEnd, false)
	if err != nil {
		t.Fatalf("GetPlayerRecap empty: %v", err)
	}
	if empty.JourneyCount != 0 || len(empty.TopGames) != 0 {
		t.Errorf("expected empty recap, got %+v", empty)
	}
}

func TestGetGlobalRecap_ExcludesSuspended(t *testing.T) {
	pool := connectTestDB(t)
	ctx := context.Background()

	u1 := createTestUser(t, pool)
	u2 := createSecondTestUser(t, pool)
	uSuspended := createTestUserWithName(t, pool, "_susp", "SuspendedPlayer")

	if err := db.SuspendUser(ctx, pool, uSuspended); err != nil {
		t.Fatalf("suspend user: %v", err)
	}

	insertRecapTestGame(t, pool, 992001, "Balatro", 2024, []string{"Indie", "Strategy"})
	insertRecapTestGame(t, pool, 992002, "Factorio", 2020, []string{"Strategy", "Simulator"})

	// Use an isolated historical year (2020) unlikely to collide with real dev rows,
	// or verify relative counts/presence cleanly.
	d := time.Date(2020, 3, 15, 0, 0, 0, 0, time.UTC)
	insertRecapTestJourney(t, pool, u1, 992001, d, d.Add(1*time.Hour), 1800, nil)
	insertRecapTestJourney(t, pool, u2, 992001, d, d.Add(2*time.Hour), 1800, nil)
	insertRecapTestJourney(t, pool, u1, 992002, d, d.Add(3*time.Hour), 7200, nil)
	insertRecapTestJourney(t, pool, uSuspended, 992002, d, d.Add(4*time.Hour), 36000, nil)

	start := time.Date(2020, 1, 1, 0, 0, 0, 0, time.UTC)
	end := time.Date(2021, 1, 1, 0, 0, 0, 0, time.UTC)

	global, err := db.GetGlobalRecap(ctx, pool, start, end, false)
	if err != nil {
		t.Fatalf("GetGlobalRecap: %v", err)
	}
	if global.JourneyCount != 3 {
		t.Errorf("JourneyCount = %d, want 3 (suspended user excluded)", global.JourneyCount)
	}
	if global.ActivePlayers != 2 {
		t.Errorf("ActivePlayers = %d, want 2", global.ActivePlayers)
	}
	if global.TotalSeconds != 10800 {
		t.Errorf("TotalSeconds = %d, want 10800", global.TotalSeconds)
	}
	// By hours: Factorio (7200) > Balatro (3600)
	if len(global.TopGamesByHours) < 2 || global.TopGamesByHours[0].IGDBID != 992002 {
		t.Errorf("TopGamesByHours = %+v, want Factorio first", global.TopGamesByHours)
	}
	// By players: Balatro (2 players) > Factorio (1 player)
	if len(global.TopGamesByPlayers) < 2 || global.TopGamesByPlayers[0].IGDBID != 992001 {
		t.Errorf("TopGamesByPlayers = %+v, want Balatro first", global.TopGamesByPlayers)
	}
}
