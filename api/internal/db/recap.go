// SPDX-FileCopyrightText: 2026 Juan Medina
// SPDX-License-Identifier: MIT
package db

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

// RecapAvailablePeriods lists the year ("YYYY") and month ("YYYY-MM") periods
// that contain at least one journey, ordered newest first.
type RecapAvailablePeriods struct {
	Years  []string
	Months []string
}

// RecapTopGame summarizes a single game played by a player within a recap period.
type RecapTopGame struct {
	IGDBID                int
	Name                  string
	CoverURL              *string
	ReleaseYear           *int
	Genres                []string
	TotalSeconds          int
	JourneyCount          int
	LongestSessionSeconds int
}

// RecapGlobalTopGame summarizes a single game across the community within a recap period.
type RecapGlobalTopGame struct {
	IGDBID       int
	Name         string
	CoverURL     *string
	ReleaseYear  *int
	Genres       []string
	TotalSeconds int
	JourneyCount int
	PlayerCount  int
}

// RecapSessionRef points to a notable journey within a recap period.
type RecapSessionRef struct {
	JourneyID       string
	IGDBID          int
	GameName        string
	CoverURL        *string
	DurationSeconds int
	PlayedAt        time.Time
}

// RecapGameRef points to a game with a known release year (for era stats).
type RecapGameRef struct {
	IGDBID      int
	Name        string
	CoverURL    *string
	ReleaseYear int
}

// RecapActivityBucket holds aggregated playtime and journey count for a bucket
// (month "01".."12", day "01".."31", or weekday "0".."6" Mon..Sun).
type RecapActivityBucket struct {
	Label        string
	Seconds      int
	JourneyCount int
}

// PlayerRecapData contains all aggregated data for a player's recap period.
type PlayerRecapData struct {
	JourneyCount       int
	TotalSeconds       int
	UniqueGames        int
	ActiveDays         int
	LongestStreakDays  int
	BacklogTackled     int
	LongestSession     *RecapSessionRef
	FirstJourney       *RecapSessionRef
	LastJourney        *RecapSessionRef
	TopGames           []RecapTopGame
	GenreHours         []ProfileGenreHours
	ActivityBuckets    []RecapActivityBucket
	WeekdayBuckets     []RecapActivityBucket
	AverageReleaseYear *int
	OldestGame         *RecapGameRef
	NewestGame         *RecapGameRef
	AvailablePeriods   RecapAvailablePeriods
}

// GlobalRecapData contains all aggregated community data for a recap period.
type GlobalRecapData struct {
	JourneyCount      int
	TotalSeconds      int
	UniqueGames       int
	ActivePlayers     int
	TopGamesByHours   []RecapGlobalTopGame
	TopGamesByPlayers []RecapGlobalTopGame
	GenreHours        []ProfileGenreHours
	ActivityBuckets   []RecapActivityBucket
	WeekdayBuckets    []RecapActivityBucket
	AvailablePeriods  RecapAvailablePeriods
}

// GetPlayerAvailableRecapPeriods returns distinct years and months with confirmed
// journeys for userID, sorted newest first.
func GetPlayerAvailableRecapPeriods(ctx context.Context, pool *pgxpool.Pool, userID string) (RecapAvailablePeriods, error) {
	return queryAvailablePeriods(ctx, pool, `
		SELECT DISTINCT TO_CHAR(j.played_at, 'YYYY') AS y
		FROM journeys j
		WHERE j.user_id = $1
		ORDER BY y DESC
	`, `
		SELECT DISTINCT TO_CHAR(j.played_at, 'YYYY-MM') AS m
		FROM journeys j
		WHERE j.user_id = $1
		ORDER BY m DESC
	`, userID)
}

// GetGlobalAvailableRecapPeriods returns distinct years and months with confirmed
// journeys from non-suspended players, sorted newest first.
func GetGlobalAvailableRecapPeriods(ctx context.Context, pool *pgxpool.Pool) (RecapAvailablePeriods, error) {
	return queryAvailablePeriods(ctx, pool, `
		SELECT DISTINCT TO_CHAR(j.played_at, 'YYYY') AS y
		FROM journeys j
		JOIN users u ON u.id = j.user_id
		WHERE u.suspended_at IS NULL
		ORDER BY y DESC
	`, `
		SELECT DISTINCT TO_CHAR(j.played_at, 'YYYY-MM') AS m
		FROM journeys j
		JOIN users u ON u.id = j.user_id
		WHERE u.suspended_at IS NULL
		ORDER BY m DESC
	`)
}

func queryAvailablePeriods(ctx context.Context, pool *pgxpool.Pool, yearsSQL, monthsSQL string, args ...any) (RecapAvailablePeriods, error) {
	periods := RecapAvailablePeriods{
		Years:  []string{},
		Months: []string{},
	}

	yRows, err := pool.Query(ctx, yearsSQL, args...)
	if err != nil {
		return periods, fmt.Errorf("query recap years: %w", err)
	}
	defer yRows.Close()
	for yRows.Next() {
		var y string
		if err := yRows.Scan(&y); err != nil {
			return periods, fmt.Errorf("scan recap year: %w", err)
		}
		periods.Years = append(periods.Years, y)
	}
	if err := yRows.Err(); err != nil {
		return periods, fmt.Errorf("iterate recap years: %w", err)
	}

	mRows, err := pool.Query(ctx, monthsSQL, args...)
	if err != nil {
		return periods, fmt.Errorf("query recap months: %w", err)
	}
	defer mRows.Close()
	for mRows.Next() {
		var m string
		if err := mRows.Scan(&m); err != nil {
			return periods, fmt.Errorf("scan recap month: %w", err)
		}
		periods.Months = append(periods.Months, m)
	}
	if err := mRows.Err(); err != nil {
		return periods, fmt.Errorf("iterate recap months: %w", err)
	}

	return periods, nil
}

// GetPlayerRecap aggregates a player's confirmed journeys in [startDate, endDate).
func GetPlayerRecap(ctx context.Context, pool *pgxpool.Pool, userID string, startDate, endDate time.Time, isMonth bool) (PlayerRecapData, error) {
	var data PlayerRecapData
	data.TopGames = []RecapTopGame{}
	data.GenreHours = []ProfileGenreHours{}

	periods, err := GetPlayerAvailableRecapPeriods(ctx, pool, userID)
	if err != nil {
		return data, err
	}
	data.AvailablePeriods = periods

	if err := pool.QueryRow(ctx, `
		SELECT
			COUNT(*)::int,
			COALESCE(SUM(duration_seconds), 0)::int,
			COUNT(DISTINCT igdb_id)::int,
			COUNT(DISTINCT played_at)::int
		FROM journeys
		WHERE user_id = $1 AND played_at >= $2 AND played_at < $3
	`, userID, startDate, endDate).Scan(
		&data.JourneyCount,
		&data.TotalSeconds,
		&data.UniqueGames,
		&data.ActiveDays,
	); err != nil {
		return data, fmt.Errorf("query player recap totals: %w", err)
	}

	data.ActivityBuckets = initActivityBuckets(startDate, endDate, isMonth)
	if isMonth {
		data.WeekdayBuckets = initWeekdayBuckets()
	}

	if data.JourneyCount == 0 {
		return data, nil
	}

	if err := pool.QueryRow(ctx, `
		SELECT COUNT(DISTINCT j.igdb_id)::int
		FROM journeys j
		JOIN backlog_entries b ON b.player_id = j.user_id AND b.igdb_id = j.igdb_id
		WHERE j.user_id = $1 AND j.played_at >= $2 AND j.played_at < $3
	`, userID, startDate, endDate).Scan(&data.BacklogTackled); err != nil {
		return data, fmt.Errorf("query player recap backlog tackled: %w", err)
	}

	streak, err := queryPlayerStreak(ctx, pool, userID, startDate, endDate)
	if err != nil {
		return data, err
	}
	data.LongestStreakDays = streak

	if data.LongestSession, err = queryPlayerSessionRef(ctx, pool, userID, startDate, endDate,
		"j.duration_seconds DESC, j.played_at DESC, j.created_at DESC"); err != nil {
		return data, err
	}
	if data.FirstJourney, err = queryPlayerSessionRef(ctx, pool, userID, startDate, endDate,
		"j.played_at ASC, j.created_at ASC"); err != nil {
		return data, err
	}
	if data.LastJourney, err = queryPlayerSessionRef(ctx, pool, userID, startDate, endDate,
		"j.played_at DESC, j.created_at DESC"); err != nil {
		return data, err
	}

	if data.TopGames, err = queryPlayerTopGames(ctx, pool, userID, startDate, endDate); err != nil {
		return data, err
	}
	if data.GenreHours, err = queryPlayerRecapGenres(ctx, pool, userID, startDate, endDate); err != nil {
		return data, err
	}

	if err := populatePlayerActivity(ctx, pool, userID, startDate, endDate, isMonth, &data); err != nil {
		return data, err
	}

	if err := populatePlayerEraStats(ctx, pool, userID, startDate, endDate, &data); err != nil {
		return data, err
	}

	return data, nil
}

func queryPlayerStreak(ctx context.Context, pool *pgxpool.Pool, userID string, startDate, endDate time.Time) (int, error) {
	rows, err := pool.Query(ctx, `
		SELECT DISTINCT played_at
		FROM journeys
		WHERE user_id = $1 AND played_at >= $2 AND played_at < $3
		ORDER BY played_at ASC
	`, userID, startDate, endDate)
	if err != nil {
		return 0, fmt.Errorf("query player streak dates: %w", err)
	}
	defer rows.Close()

	best, cur := 0, 0
	var prev time.Time
	hasPrev := false
	for rows.Next() {
		var d time.Time
		if err := rows.Scan(&d); err != nil {
			return 0, fmt.Errorf("scan streak date: %w", err)
		}
		day := time.Date(d.Year(), d.Month(), d.Day(), 0, 0, 0, 0, time.UTC)
		if hasPrev && day.Equal(prev.AddDate(0, 0, 1)) {
			cur++
		} else {
			cur = 1
		}
		if cur > best {
			best = cur
		}
		prev = day
		hasPrev = true
	}
	return best, rows.Err()
}

func queryPlayerSessionRef(ctx context.Context, pool *pgxpool.Pool, userID string, startDate, endDate time.Time, orderBy string) (*RecapSessionRef, error) {
	var ref RecapSessionRef
	err := pool.QueryRow(ctx, `
		SELECT j.id, j.igdb_id, g.name, g.cover_url, j.duration_seconds, j.played_at
		FROM journeys j
		JOIN igdb_games g ON g.igdb_id = j.igdb_id
		WHERE j.user_id = $1 AND j.played_at >= $2 AND j.played_at < $3
		ORDER BY `+orderBy+`
		LIMIT 1
	`, userID, startDate, endDate).Scan(
		&ref.JourneyID, &ref.IGDBID, &ref.GameName, &ref.CoverURL, &ref.DurationSeconds, &ref.PlayedAt,
	)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("query player session ref: %w", err)
	}
	return &ref, nil
}

func queryPlayerTopGames(ctx context.Context, pool *pgxpool.Pool, userID string, startDate, endDate time.Time) ([]RecapTopGame, error) {
	rows, err := pool.Query(ctx, `
		SELECT
			j.igdb_id,
			g.name,
			g.cover_url,
			g.release_year,
			g.genres,
			SUM(j.duration_seconds)::int AS total_seconds,
			COUNT(*)::int AS journey_count,
			MAX(j.duration_seconds)::int AS longest_session_seconds
		FROM journeys j
		JOIN igdb_games g ON g.igdb_id = j.igdb_id
		WHERE j.user_id = $1 AND j.played_at >= $2 AND j.played_at < $3
		GROUP BY j.igdb_id, g.name, g.cover_url, g.release_year, g.genres
		ORDER BY total_seconds DESC, journey_count DESC, j.igdb_id ASC
		LIMIT 5
	`, userID, startDate, endDate)
	if err != nil {
		return nil, fmt.Errorf("query player top games: %w", err)
	}
	defer rows.Close()

	games := []RecapTopGame{}
	for rows.Next() {
		var g RecapTopGame
		if err := rows.Scan(
			&g.IGDBID, &g.Name, &g.CoverURL, &g.ReleaseYear, &g.Genres,
			&g.TotalSeconds, &g.JourneyCount, &g.LongestSessionSeconds,
		); err != nil {
			return nil, fmt.Errorf("scan player top game: %w", err)
		}
		if g.Genres == nil {
			g.Genres = []string{}
		}
		games = append(games, g)
	}
	return games, rows.Err()
}

func queryPlayerRecapGenres(ctx context.Context, pool *pgxpool.Pool, userID string, startDate, endDate time.Time) ([]ProfileGenreHours, error) {
	rows, err := pool.Query(ctx, `
		SELECT genre, SUM(j.duration_seconds)::int AS total_seconds
		FROM journeys j
		JOIN igdb_games g ON g.igdb_id = j.igdb_id
		CROSS JOIN UNNEST(g.genres) AS genre
		WHERE j.user_id = $1 AND j.played_at >= $2 AND j.played_at < $3
		GROUP BY genre
		ORDER BY total_seconds DESC, genre ASC
		LIMIT 6
	`, userID, startDate, endDate)
	if err != nil {
		return nil, fmt.Errorf("query player recap genres: %w", err)
	}
	defer rows.Close()

	genres := []ProfileGenreHours{}
	for rows.Next() {
		var gh ProfileGenreHours
		if err := rows.Scan(&gh.Genre, &gh.Seconds); err != nil {
			return nil, fmt.Errorf("scan player recap genre: %w", err)
		}
		genres = append(genres, gh)
	}
	return genres, rows.Err()
}

func populatePlayerActivity(ctx context.Context, pool *pgxpool.Pool, userID string, startDate, endDate time.Time, isMonth bool, data *PlayerRecapData) error {
	part := "MONTH"
	if isMonth {
		part = "DAY"
	}
	rows, err := pool.Query(ctx, `
		SELECT EXTRACT(`+part+` FROM played_at)::int AS bucket, SUM(duration_seconds)::int, COUNT(*)::int
		FROM journeys
		WHERE user_id = $1 AND played_at >= $2 AND played_at < $3
		GROUP BY bucket
		ORDER BY bucket ASC
	`, userID, startDate, endDate)
	if err != nil {
		return fmt.Errorf("query player activity buckets: %w", err)
	}
	defer rows.Close()

	for rows.Next() {
		var idx, secs, cnt int
		if err := rows.Scan(&idx, &secs, &cnt); err != nil {
			return fmt.Errorf("scan player activity bucket: %w", err)
		}
		if idx >= 1 && idx <= len(data.ActivityBuckets) {
			data.ActivityBuckets[idx-1].Seconds = secs
			data.ActivityBuckets[idx-1].JourneyCount = cnt
		}
	}
	if err := rows.Err(); err != nil {
		return err
	}

	if isMonth {
		wRows, err := pool.Query(ctx, `
			SELECT (EXTRACT(ISODOW FROM played_at)::int - 1) AS wd, SUM(duration_seconds)::int, COUNT(*)::int
			FROM journeys
			WHERE user_id = $1 AND played_at >= $2 AND played_at < $3
			GROUP BY wd
			ORDER BY wd ASC
		`, userID, startDate, endDate)
		if err != nil {
			return fmt.Errorf("query player weekday buckets: %w", err)
		}
		defer wRows.Close()

		for wRows.Next() {
			var wd, secs, cnt int
			if err := wRows.Scan(&wd, &secs, &cnt); err != nil {
				return fmt.Errorf("scan player weekday bucket: %w", err)
			}
			if wd >= 0 && wd < len(data.WeekdayBuckets) {
				data.WeekdayBuckets[wd].Seconds = secs
				data.WeekdayBuckets[wd].JourneyCount = cnt
			}
		}
		if err := wRows.Err(); err != nil {
			return err
		}
	}

	return nil
}

func populatePlayerEraStats(ctx context.Context, pool *pgxpool.Pool, userID string, startDate, endDate time.Time, data *PlayerRecapData) error {
	var avg *int
	if err := pool.QueryRow(ctx, `
		SELECT ROUND(AVG(sub.release_year))::int
		FROM (
			SELECT DISTINCT j.igdb_id, g.release_year
			FROM journeys j
			JOIN igdb_games g ON g.igdb_id = j.igdb_id
			WHERE j.user_id = $1 AND j.played_at >= $2 AND j.played_at < $3 AND g.release_year IS NOT NULL
		) sub
	`, userID, startDate, endDate).Scan(&avg); err != nil && !errors.Is(err, pgx.ErrNoRows) {
		return fmt.Errorf("query average release year: %w", err)
	}
	data.AverageReleaseYear = avg

	oldest, err := queryPlayerEraGame(ctx, pool, userID, startDate, endDate, "g.release_year ASC, j.igdb_id ASC")
	if err != nil {
		return err
	}
	data.OldestGame = oldest

	newest, err := queryPlayerEraGame(ctx, pool, userID, startDate, endDate, "g.release_year DESC, j.igdb_id ASC")
	if err != nil {
		return err
	}
	data.NewestGame = newest
	return nil
}

func queryPlayerEraGame(ctx context.Context, pool *pgxpool.Pool, userID string, startDate, endDate time.Time, orderBy string) (*RecapGameRef, error) {
	var ref RecapGameRef
	err := pool.QueryRow(ctx, `
		SELECT DISTINCT j.igdb_id, g.name, g.cover_url, g.release_year
		FROM journeys j
		JOIN igdb_games g ON g.igdb_id = j.igdb_id
		WHERE j.user_id = $1 AND j.played_at >= $2 AND j.played_at < $3 AND g.release_year IS NOT NULL
		ORDER BY `+orderBy+`
		LIMIT 1
	`, userID, startDate, endDate).Scan(&ref.IGDBID, &ref.Name, &ref.CoverURL, &ref.ReleaseYear)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("query era game: %w", err)
	}
	return &ref, nil
}

// GetGlobalRecap aggregates community-wide confirmed journeys from non-suspended
// players in [startDate, endDate).
func GetGlobalRecap(ctx context.Context, pool *pgxpool.Pool, startDate, endDate time.Time, isMonth bool) (GlobalRecapData, error) {
	var data GlobalRecapData
	data.TopGamesByHours = []RecapGlobalTopGame{}
	data.TopGamesByPlayers = []RecapGlobalTopGame{}
	data.GenreHours = []ProfileGenreHours{}

	periods, err := GetGlobalAvailableRecapPeriods(ctx, pool)
	if err != nil {
		return data, err
	}
	data.AvailablePeriods = periods

	if err := pool.QueryRow(ctx, `
		SELECT
			COUNT(*)::int,
			COALESCE(SUM(j.duration_seconds), 0)::int,
			COUNT(DISTINCT j.igdb_id)::int,
			COUNT(DISTINCT j.user_id)::int
		FROM journeys j
		JOIN users u ON u.id = j.user_id
		WHERE u.suspended_at IS NULL AND j.played_at >= $1 AND j.played_at < $2
	`, startDate, endDate).Scan(
		&data.JourneyCount,
		&data.TotalSeconds,
		&data.UniqueGames,
		&data.ActivePlayers,
	); err != nil {
		return data, fmt.Errorf("query global recap totals: %w", err)
	}

	data.ActivityBuckets = initActivityBuckets(startDate, endDate, isMonth)
	if isMonth {
		data.WeekdayBuckets = initWeekdayBuckets()
	}

	if data.JourneyCount == 0 {
		return data, nil
	}

	if data.TopGamesByHours, err = queryGlobalTopGames(ctx, pool, startDate, endDate,
		"total_seconds DESC, player_count DESC, j.igdb_id ASC", 10); err != nil {
		return data, err
	}
	if data.TopGamesByPlayers, err = queryGlobalTopGames(ctx, pool, startDate, endDate,
		"player_count DESC, total_seconds DESC, j.igdb_id ASC", 5); err != nil {
		return data, err
	}
	if data.GenreHours, err = queryGlobalRecapGenres(ctx, pool, startDate, endDate); err != nil {
		return data, err
	}
	if err := populateGlobalActivity(ctx, pool, startDate, endDate, isMonth, &data); err != nil {
		return data, err
	}

	return data, nil
}

func queryGlobalTopGames(ctx context.Context, pool *pgxpool.Pool, startDate, endDate time.Time, orderBy string, limit int) ([]RecapGlobalTopGame, error) {
	rows, err := pool.Query(ctx, `
		SELECT
			j.igdb_id,
			g.name,
			g.cover_url,
			g.release_year,
			g.genres,
			SUM(j.duration_seconds)::int AS total_seconds,
			COUNT(*)::int AS journey_count,
			COUNT(DISTINCT j.user_id)::int AS player_count
		FROM journeys j
		JOIN users u ON u.id = j.user_id
		JOIN igdb_games g ON g.igdb_id = j.igdb_id
		WHERE u.suspended_at IS NULL AND j.played_at >= $1 AND j.played_at < $2
		GROUP BY j.igdb_id, g.name, g.cover_url, g.release_year, g.genres
		ORDER BY `+orderBy+`
		LIMIT $3
	`, startDate, endDate, limit)
	if err != nil {
		return nil, fmt.Errorf("query global top games: %w", err)
	}
	defer rows.Close()

	games := []RecapGlobalTopGame{}
	for rows.Next() {
		var g RecapGlobalTopGame
		if err := rows.Scan(
			&g.IGDBID, &g.Name, &g.CoverURL, &g.ReleaseYear, &g.Genres,
			&g.TotalSeconds, &g.JourneyCount, &g.PlayerCount,
		); err != nil {
			return nil, fmt.Errorf("scan global top game: %w", err)
		}
		if g.Genres == nil {
			g.Genres = []string{}
		}
		games = append(games, g)
	}
	return games, rows.Err()
}

func queryGlobalRecapGenres(ctx context.Context, pool *pgxpool.Pool, startDate, endDate time.Time) ([]ProfileGenreHours, error) {
	rows, err := pool.Query(ctx, `
		SELECT genre, SUM(j.duration_seconds)::int AS total_seconds
		FROM journeys j
		JOIN users u ON u.id = j.user_id
		JOIN igdb_games g ON g.igdb_id = j.igdb_id
		CROSS JOIN UNNEST(g.genres) AS genre
		WHERE u.suspended_at IS NULL AND j.played_at >= $1 AND j.played_at < $2
		GROUP BY genre
		ORDER BY total_seconds DESC, genre ASC
		LIMIT 8
	`, startDate, endDate)
	if err != nil {
		return nil, fmt.Errorf("query global recap genres: %w", err)
	}
	defer rows.Close()

	genres := []ProfileGenreHours{}
	for rows.Next() {
		var gh ProfileGenreHours
		if err := rows.Scan(&gh.Genre, &gh.Seconds); err != nil {
			return nil, fmt.Errorf("scan global recap genre: %w", err)
		}
		genres = append(genres, gh)
	}
	return genres, rows.Err()
}

func populateGlobalActivity(ctx context.Context, pool *pgxpool.Pool, startDate, endDate time.Time, isMonth bool, data *GlobalRecapData) error {
	part := "MONTH"
	if isMonth {
		part = "DAY"
	}
	rows, err := pool.Query(ctx, `
		SELECT EXTRACT(`+part+` FROM j.played_at)::int AS bucket, SUM(j.duration_seconds)::int, COUNT(*)::int
		FROM journeys j
		JOIN users u ON u.id = j.user_id
		WHERE u.suspended_at IS NULL AND j.played_at >= $1 AND j.played_at < $2
		GROUP BY bucket
		ORDER BY bucket ASC
	`, startDate, endDate)
	if err != nil {
		return fmt.Errorf("query global activity buckets: %w", err)
	}
	defer rows.Close()

	for rows.Next() {
		var idx, secs, cnt int
		if err := rows.Scan(&idx, &secs, &cnt); err != nil {
			return fmt.Errorf("scan global activity bucket: %w", err)
		}
		if idx >= 1 && idx <= len(data.ActivityBuckets) {
			data.ActivityBuckets[idx-1].Seconds = secs
			data.ActivityBuckets[idx-1].JourneyCount = cnt
		}
	}
	if err := rows.Err(); err != nil {
		return err
	}

	if isMonth {
		wRows, err := pool.Query(ctx, `
			SELECT (EXTRACT(ISODOW FROM j.played_at)::int - 1) AS wd, SUM(j.duration_seconds)::int, COUNT(*)::int
			FROM journeys j
			JOIN users u ON u.id = j.user_id
			WHERE u.suspended_at IS NULL AND j.played_at >= $1 AND j.played_at < $2
			GROUP BY wd
			ORDER BY wd ASC
		`, startDate, endDate)
		if err != nil {
			return fmt.Errorf("query global weekday buckets: %w", err)
		}
		defer wRows.Close()

		for wRows.Next() {
			var wd, secs, cnt int
			if err := wRows.Scan(&wd, &secs, &cnt); err != nil {
				return fmt.Errorf("scan global weekday bucket: %w", err)
			}
			if wd >= 0 && wd < len(data.WeekdayBuckets) {
				data.WeekdayBuckets[wd].Seconds = secs
				data.WeekdayBuckets[wd].JourneyCount = cnt
			}
		}
		if err := wRows.Err(); err != nil {
			return err
		}
	}

	return nil
}

func initActivityBuckets(startDate, endDate time.Time, isMonth bool) []RecapActivityBucket {
	n := 12
	if isMonth {
		n = endDate.AddDate(0, 0, -1).Day()
	}
	buckets := make([]RecapActivityBucket, n)
	for i := 0; i < n; i++ {
		buckets[i] = RecapActivityBucket{Label: fmt.Sprintf("%02d", i+1)}
	}
	return buckets
}

func initWeekdayBuckets() []RecapActivityBucket {
	buckets := make([]RecapActivityBucket, 7)
	for i := 0; i < 7; i++ {
		buckets[i] = RecapActivityBucket{Label: fmt.Sprintf("%d", i)}
	}
	return buckets
}
