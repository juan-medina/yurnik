// SPDX-FileCopyrightText: 2026 Juan Medina
// SPDX-License-Identifier: MIT
package recap

import (
	"context"
	"encoding/json"
	"fmt"
	"log"
	"net/http"
	"sync"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/juan-medina/yurnik/internal/db"
	"github.com/juan-medina/yurnik/internal/r2"
)

const (
	globalCacheCompletedTTL  = time.Hour
	globalCacheInProgressTTL = 10 * time.Minute
	maxConcurrentRenders     = 4
)

type cachedGlobalRecap struct {
	data      db.GlobalRecapData
	expiresAt time.Time
}

// Handler serves player and community recap JSON and PNG cards.
type Handler struct {
	pool        *pgxpool.Pool
	r2          *r2.Client
	frontendURL string
	renderer    *CardRenderer
	now         func() time.Time
	renderSem   chan struct{}

	cacheMu     sync.RWMutex
	globalCache map[string]cachedGlobalRecap
}

// NewHandler creates a recap Handler.
func NewHandler(pool *pgxpool.Pool, r2Client *r2.Client, frontendURL string) *Handler {
	r2Pub := ""
	if r2Client != nil {
		r2Pub = r2Client.PublicURL()
	}
	return &Handler{
		pool:        pool,
		r2:          r2Client,
		frontendURL: frontendURL,
		renderer:    NewCardRenderer(r2Pub, nil),
		now:         func() time.Time { return time.Now().UTC() },
		renderSem:   make(chan struct{}, maxConcurrentRenders),
		globalCache: make(map[string]cachedGlobalRecap),
	}
}

// Register mounts recap endpoints on mux.
func (h *Handler) Register(mux *http.ServeMux) {
	mux.HandleFunc("GET /api/players/{handle}/recap", h.getPlayerRecap)
	mux.HandleFunc("GET /api/players/{handle}/recap/card.png", h.getPlayerCard)
	mux.HandleFunc("GET /api/recap/global", h.getGlobalRecap)
	mux.HandleFunc("GET /api/recap/global/card.png", h.getGlobalCard)
}

// --- JSON response shapes ---

type playerSummaryResp struct {
	ID        string  `json:"id"`
	Handle    string  `json:"handle"`
	Name      string  `json:"name"`
	AvatarURL *string `json:"avatar_url,omitempty"`
	Color     string  `json:"color"`
}

type playerTotalsResp struct {
	JourneyCount      int `json:"journey_count"`
	TotalSeconds      int `json:"total_seconds"`
	UniqueGames       int `json:"unique_games"`
	ActiveDays        int `json:"active_days"`
	LongestStreakDays int `json:"longest_streak_days"`
	BacklogTackled    int `json:"backlog_tackled"`
}

type topGameResp struct {
	IGDBID                int      `json:"igdb_id"`
	Name                  string   `json:"name"`
	CoverURL              *string  `json:"cover_url,omitempty"`
	ReleaseYear           *int     `json:"release_year,omitempty"`
	Genres                []string `json:"genres"`
	TotalSeconds          int      `json:"total_seconds"`
	JourneyCount          int      `json:"journey_count"`
	LongestSessionSeconds int      `json:"longest_session_seconds"`
	SharePercent          int      `json:"share_percent"`
}

type genreHoursResp struct {
	Genre   string `json:"genre"`
	Seconds int    `json:"seconds"`
}

type activityBucketResp struct {
	Label        string `json:"label"`
	Seconds      int    `json:"seconds"`
	JourneyCount int    `json:"journey_count"`
}

type sessionRefResp struct {
	JourneyID       string  `json:"journey_id"`
	IGDBID          int     `json:"igdb_id"`
	Game            string  `json:"game"`
	CoverURL        *string `json:"cover_url,omitempty"`
	DurationSeconds int     `json:"duration_seconds"`
	PlayedAt        string  `json:"played_at"`
}

type gameRefResp struct {
	IGDBID      int     `json:"igdb_id"`
	Name        string  `json:"name"`
	CoverURL    *string `json:"cover_url,omitempty"`
	ReleaseYear int     `json:"release_year"`
}

type eraResp struct {
	AverageReleaseYear *int         `json:"average_release_year,omitempty"`
	OldestGame         *gameRefResp `json:"oldest_game,omitempty"`
	NewestGame         *gameRefResp `json:"newest_game,omitempty"`
}

type availablePeriodsResp struct {
	Years  []string `json:"years"`
	Months []string `json:"months"`
}

type playerRecapResp struct {
	Period           string               `json:"period"`
	PeriodKind       string               `json:"period_kind"`
	PeriodLabel      string               `json:"period_label"`
	InProgress       bool                 `json:"in_progress"`
	Player           playerSummaryResp    `json:"player"`
	Archetype        string               `json:"archetype"`
	Totals           playerTotalsResp     `json:"totals"`
	TopGames         []topGameResp        `json:"top_games"`
	GenreHours       []genreHoursResp     `json:"genre_hours"`
	ActivityBuckets  []activityBucketResp `json:"activity_buckets"`
	WeekdayBuckets   []activityBucketResp `json:"weekday_buckets,omitempty"`
	LongestSession   *sessionRefResp      `json:"longest_session,omitempty"`
	FirstJourney     *sessionRefResp      `json:"first_journey,omitempty"`
	LastJourney      *sessionRefResp      `json:"last_journey,omitempty"`
	Era              eraResp              `json:"era"`
	AvailablePeriods availablePeriodsResp `json:"available_periods"`
}

type globalTotalsResp struct {
	JourneyCount  int `json:"journey_count"`
	TotalSeconds  int `json:"total_seconds"`
	UniqueGames   int `json:"unique_games"`
	ActivePlayers int `json:"active_players"`
}

type globalTopGameResp struct {
	IGDBID       int      `json:"igdb_id"`
	Name         string   `json:"name"`
	CoverURL     *string  `json:"cover_url,omitempty"`
	ReleaseYear  *int     `json:"release_year,omitempty"`
	Genres       []string `json:"genres"`
	TotalSeconds int      `json:"total_seconds"`
	JourneyCount int      `json:"journey_count"`
	PlayerCount  int      `json:"player_count"`
}

type globalRecapResp struct {
	Period            string               `json:"period"`
	PeriodKind        string               `json:"period_kind"`
	PeriodLabel       string               `json:"period_label"`
	InProgress        bool                 `json:"in_progress"`
	Totals            globalTotalsResp     `json:"totals"`
	TopGamesByHours   []globalTopGameResp  `json:"top_games_by_hours"`
	TopGamesByPlayers []globalTopGameResp  `json:"top_games_by_players"`
	GenreHours        []genreHoursResp     `json:"genre_hours"`
	ActivityBuckets   []activityBucketResp `json:"activity_buckets"`
	WeekdayBuckets    []activityBucketResp `json:"weekday_buckets,omitempty"`
	AvailablePeriods  availablePeriodsResp `json:"available_periods"`
}

// --- Handlers ---

func (h *Handler) resolvePlayer(w http.ResponseWriter, r *http.Request) (db.User, bool) {
	handle := r.PathValue("handle")
	user, err := db.GetUserByHandle(r.Context(), h.pool, handle)
	if err != nil || user.SuspendedAt != nil {
		http.Error(w, `{"error":"not_found"}`, http.StatusNotFound)
		return db.User{}, false
	}
	return user, true
}

func (h *Handler) resolvePlayerPeriod(ctx context.Context, userID, rawPeriod string) (Period, error) {
	now := h.now()
	if rawPeriod != "" {
		return ParsePeriod(rawPeriod, now)
	}
	avail, err := db.GetPlayerAvailableRecapPeriods(ctx, h.pool, userID)
	if err != nil {
		return Period{}, err
	}
	return DefaultPeriod(avail, now), nil
}

func (h *Handler) resolveGlobalPeriod(ctx context.Context, rawPeriod string) (Period, error) {
	now := h.now()
	if rawPeriod != "" {
		return ParsePeriod(rawPeriod, now)
	}
	avail, err := db.GetGlobalAvailableRecapPeriods(ctx, h.pool)
	if err != nil {
		return Period{}, err
	}
	return DefaultPeriod(avail, now), nil
}

func (h *Handler) getPlayerRecap(w http.ResponseWriter, r *http.Request) {
	user, ok := h.resolvePlayer(w, r)
	if !ok {
		return
	}

	rawPeriod := r.URL.Query().Get("period")
	period, err := h.resolvePlayerPeriod(r.Context(), user.ID, rawPeriod)
	if err != nil {
		if rawPeriod != "" {
			http.Error(w, `{"error":"invalid_request","message":"period must be YYYY or YYYY-MM and not in the future"}`, http.StatusBadRequest)
			return
		}
		log.Printf("recap/player resolve period: %v", err)
		http.Error(w, `{"error":"internal_error"}`, http.StatusInternalServerError)
		return
	}

	data, err := db.GetPlayerRecap(r.Context(), h.pool, user.ID, period.Start, period.End, period.Kind == "month")
	if err != nil {
		log.Printf("recap/player %s (%s): %v", user.Handle, period.Raw, err)
		http.Error(w, `{"error":"internal_error"}`, http.StatusInternalServerError)
		return
	}

	now := h.now()
	archetype := SelectArchetype(data, period, now)
	resp := buildPlayerRecapResp(user, period, archetype, data)

	setCacheHeader(w, period.InProgress)
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(resp)
}

func (h *Handler) getGlobalRecap(w http.ResponseWriter, r *http.Request) {
	rawPeriod := r.URL.Query().Get("period")
	period, err := h.resolveGlobalPeriod(r.Context(), rawPeriod)
	if err != nil {
		if rawPeriod != "" {
			http.Error(w, `{"error":"invalid_request","message":"period must be YYYY or YYYY-MM and not in the future"}`, http.StatusBadRequest)
			return
		}
		log.Printf("recap/global resolve period: %v", err)
		http.Error(w, `{"error":"internal_error"}`, http.StatusInternalServerError)
		return
	}

	data, err := h.fetchGlobalDataCached(r.Context(), period)
	if err != nil {
		log.Printf("recap/global (%s): %v", period.Raw, err)
		http.Error(w, `{"error":"internal_error"}`, http.StatusInternalServerError)
		return
	}

	resp := buildGlobalRecapResp(period, data)
	setCacheHeader(w, period.InProgress)
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(resp)
}

func (h *Handler) fetchGlobalDataCached(ctx context.Context, period Period) (db.GlobalRecapData, error) {
	now := h.now()
	h.cacheMu.RLock()
	entry, hit := h.globalCache[period.Raw]
	h.cacheMu.RUnlock()
	if hit && now.Before(entry.expiresAt) {
		return entry.data, nil
	}

	data, err := db.GetGlobalRecap(ctx, h.pool, period.Start, period.End, period.Kind == "month")
	if err != nil {
		return data, err
	}

	ttl := globalCacheCompletedTTL
	if period.InProgress {
		ttl = globalCacheInProgressTTL
	}
	h.cacheMu.Lock()
	h.globalCache[period.Raw] = cachedGlobalRecap{
		data:      data,
		expiresAt: now.Add(ttl),
	}
	h.cacheMu.Unlock()
	return data, nil
}

func (h *Handler) getPlayerCard(w http.ResponseWriter, r *http.Request) {
	user, ok := h.resolvePlayer(w, r)
	if !ok {
		return
	}

	rawPeriod := r.URL.Query().Get("period")
	period, err := h.resolvePlayerPeriod(r.Context(), user.ID, rawPeriod)
	if err != nil {
		if rawPeriod != "" {
			http.Error(w, `{"error":"invalid_request","message":"period must be YYYY or YYYY-MM and not in the future"}`, http.StatusBadRequest)
			return
		}
		log.Printf("recap/player card resolve period: %v", err)
		http.Error(w, `{"error":"internal_error"}`, http.StatusInternalServerError)
		return
	}

	q := r.URL.Query()
	opts := NormalizeCardOptions(q.Get("format"), q.Get("theme"))

	data, err := db.GetPlayerRecap(r.Context(), h.pool, user.ID, period.Start, period.End, period.Kind == "month")
	if err != nil {
		log.Printf("recap/player card %s (%s): %v", user.Handle, period.Raw, err)
		http.Error(w, `{"error":"internal_error"}`, http.StatusInternalServerError)
		return
	}

	in := PlayerCardInput{
		Period:      period,
		Player:      user,
		Archetype:   SelectArchetype(data, period, h.now()),
		Data:        data,
		FrontendURL: h.frontendURL,
	}
	hash := ComputePlayerCardHash(in, opts)
	r2Key := fmt.Sprintf("recap-cards/player/%s/%s/%s.png", user.ID, period.Raw, hash)

	pngBytes, err := h.getOrRenderCard(r.Context(), r2Key, func() ([]byte, error) {
		return h.renderer.RenderPlayerCard(r.Context(), in, opts)
	})
	if err != nil {
		log.Printf("recap/player card render %s (%s): %v", user.Handle, period.Raw, err)
		http.Error(w, `{"error":"internal_error"}`, http.StatusInternalServerError)
		return
	}

	filename := fmt.Sprintf("yurnik-recap-%s-%s-%s.png", user.Handle, period.Raw, opts.Format)
	writePNGResponse(w, pngBytes, filename, period.InProgress)
}

func (h *Handler) getGlobalCard(w http.ResponseWriter, r *http.Request) {
	rawPeriod := r.URL.Query().Get("period")
	period, err := h.resolveGlobalPeriod(r.Context(), rawPeriod)
	if err != nil {
		if rawPeriod != "" {
			http.Error(w, `{"error":"invalid_request","message":"period must be YYYY or YYYY-MM and not in the future"}`, http.StatusBadRequest)
			return
		}
		log.Printf("recap/global card resolve period: %v", err)
		http.Error(w, `{"error":"internal_error"}`, http.StatusInternalServerError)
		return
	}

	q := r.URL.Query()
	opts := NormalizeCardOptions(q.Get("format"), q.Get("theme"))

	data, err := h.fetchGlobalDataCached(r.Context(), period)
	if err != nil {
		log.Printf("recap/global card (%s): %v", period.Raw, err)
		http.Error(w, `{"error":"internal_error"}`, http.StatusInternalServerError)
		return
	}

	in := GlobalCardInput{
		Period:      period,
		Data:        data,
		FrontendURL: h.frontendURL,
	}
	hash := ComputeGlobalCardHash(in, opts)
	r2Key := fmt.Sprintf("recap-cards/global/community/%s/%s.png", period.Raw, hash)

	pngBytes, err := h.getOrRenderCard(r.Context(), r2Key, func() ([]byte, error) {
		return h.renderer.RenderGlobalCard(r.Context(), in, opts)
	})
	if err != nil {
		log.Printf("recap/global card render (%s): %v", period.Raw, err)
		http.Error(w, `{"error":"internal_error"}`, http.StatusInternalServerError)
		return
	}

	filename := fmt.Sprintf("yurnik-community-recap-%s-%s.png", period.Raw, opts.Format)
	writePNGResponse(w, pngBytes, filename, period.InProgress)
}

func (h *Handler) getOrRenderCard(ctx context.Context, r2Key string, renderFn func() ([]byte, error)) ([]byte, error) {
	if h.r2 != nil {
		if cached, found, err := h.r2.GetBytes(ctx, r2Key); err == nil && found {
			return cached, nil
		}
	}

	select {
	case h.renderSem <- struct{}{}:
		defer func() { <-h.renderSem }()
	case <-ctx.Done():
		return nil, ctx.Err()
	}

	pngBytes, err := renderFn()
	if err != nil {
		return nil, err
	}

	if h.r2 != nil {
		if err := h.r2.PutBytes(ctx, r2Key, "image/png", pngBytes); err != nil {
			log.Printf("recap/card cache put %s: %v", r2Key, err)
		}
	}

	return pngBytes, nil
}

func setCacheHeader(w http.ResponseWriter, inProgress bool) {
	if inProgress {
		w.Header().Set("Cache-Control", "public, max-age=300")
		return
	}
	w.Header().Set("Cache-Control", "public, max-age=3600")
}

func writePNGResponse(w http.ResponseWriter, pngBytes []byte, filename string, inProgress bool) {
	setCacheHeader(w, inProgress)
	w.Header().Set("Content-Type", "image/png")
	w.Header().Set("Content-Disposition", fmt.Sprintf(`inline; filename=%q`, filename))
	_, _ = w.Write(pngBytes)
}

// --- Response builders ---

func buildPlayerRecapResp(user db.User, period Period, archetype string, data db.PlayerRecapData) playerRecapResp {
	topGames := make([]topGameResp, 0, len(data.TopGames))
	for _, g := range data.TopGames {
		topGames = append(topGames, topGameResp{
			IGDBID:                g.IGDBID,
			Name:                  g.Name,
			CoverURL:              g.CoverURL,
			ReleaseYear:           g.ReleaseYear,
			Genres:                g.Genres,
			TotalSeconds:          g.TotalSeconds,
			JourneyCount:          g.JourneyCount,
			LongestSessionSeconds: g.LongestSessionSeconds,
			SharePercent:          sharePercent(g.TotalSeconds, data.TotalSeconds),
		})
	}

	genres := toGenreResp(data.GenreHours)
	buckets := toBucketResp(data.ActivityBuckets)
	weekdays := toBucketResp(data.WeekdayBuckets)

	var era eraResp
	era.AverageReleaseYear = data.AverageReleaseYear
	if data.OldestGame != nil {
		era.OldestGame = &gameRefResp{
			IGDBID:      data.OldestGame.IGDBID,
			Name:        data.OldestGame.Name,
			CoverURL:    data.OldestGame.CoverURL,
			ReleaseYear: data.OldestGame.ReleaseYear,
		}
	}
	if data.NewestGame != nil {
		era.NewestGame = &gameRefResp{
			IGDBID:      data.NewestGame.IGDBID,
			Name:        data.NewestGame.Name,
			CoverURL:    data.NewestGame.CoverURL,
			ReleaseYear: data.NewestGame.ReleaseYear,
		}
	}

	return playerRecapResp{
		Period:      period.Raw,
		PeriodKind:  period.Kind,
		PeriodLabel: period.Label,
		InProgress:  period.InProgress,
		Player: playerSummaryResp{
			ID:        user.ID,
			Handle:    user.Handle,
			Name:      user.Name,
			AvatarURL: user.AvatarURL,
			Color:     user.Color,
		},
		Archetype: archetype,
		Totals: playerTotalsResp{
			JourneyCount:      data.JourneyCount,
			TotalSeconds:      data.TotalSeconds,
			UniqueGames:       data.UniqueGames,
			ActiveDays:        data.ActiveDays,
			LongestStreakDays: data.LongestStreakDays,
			BacklogTackled:    data.BacklogTackled,
		},
		TopGames:        topGames,
		GenreHours:      genres,
		ActivityBuckets: buckets,
		WeekdayBuckets:  weekdays,
		LongestSession:  toSessionRefResp(data.LongestSession),
		FirstJourney:    toSessionRefResp(data.FirstJourney),
		LastJourney:     toSessionRefResp(data.LastJourney),
		Era:             era,
		AvailablePeriods: availablePeriodsResp{
			Years:  nonNilStrings(data.AvailablePeriods.Years),
			Months: nonNilStrings(data.AvailablePeriods.Months),
		},
	}
}

func buildGlobalRecapResp(period Period, data db.GlobalRecapData) globalRecapResp {
	return globalRecapResp{
		Period:      period.Raw,
		PeriodKind:  period.Kind,
		PeriodLabel: period.Label,
		InProgress:  period.InProgress,
		Totals: globalTotalsResp{
			JourneyCount:  data.JourneyCount,
			TotalSeconds:  data.TotalSeconds,
			UniqueGames:   data.UniqueGames,
			ActivePlayers: data.ActivePlayers,
		},
		TopGamesByHours:   toGlobalGameResp(data.TopGamesByHours),
		TopGamesByPlayers: toGlobalGameResp(data.TopGamesByPlayers),
		GenreHours:        toGenreResp(data.GenreHours),
		ActivityBuckets:   toBucketResp(data.ActivityBuckets),
		WeekdayBuckets:    toBucketResp(data.WeekdayBuckets),
		AvailablePeriods: availablePeriodsResp{
			Years:  nonNilStrings(data.AvailablePeriods.Years),
			Months: nonNilStrings(data.AvailablePeriods.Months),
		},
	}
}

func toGlobalGameResp(games []db.RecapGlobalTopGame) []globalTopGameResp {
	out := make([]globalTopGameResp, 0, len(games))
	for _, g := range games {
		out = append(out, globalTopGameResp{
			IGDBID:       g.IGDBID,
			Name:         g.Name,
			CoverURL:     g.CoverURL,
			ReleaseYear:  g.ReleaseYear,
			Genres:       g.Genres,
			TotalSeconds: g.TotalSeconds,
			JourneyCount: g.JourneyCount,
			PlayerCount:  g.PlayerCount,
		})
	}
	return out
}

func toGenreResp(genres []db.ProfileGenreHours) []genreHoursResp {
	out := make([]genreHoursResp, 0, len(genres))
	for _, g := range genres {
		out = append(out, genreHoursResp{Genre: g.Genre, Seconds: g.Seconds})
	}
	return out
}

func toBucketResp(buckets []db.RecapActivityBucket) []activityBucketResp {
	if len(buckets) == 0 {
		return nil
	}
	out := make([]activityBucketResp, 0, len(buckets))
	for _, b := range buckets {
		out = append(out, activityBucketResp{
			Label:        b.Label,
			Seconds:      b.Seconds,
			JourneyCount: b.JourneyCount,
		})
	}
	return out
}

func toSessionRefResp(ref *db.RecapSessionRef) *sessionRefResp {
	if ref == nil {
		return nil
	}
	return &sessionRefResp{
		JourneyID:       ref.JourneyID,
		IGDBID:          ref.IGDBID,
		Game:            ref.GameName,
		CoverURL:        ref.CoverURL,
		DurationSeconds: ref.DurationSeconds,
		PlayedAt:        ref.PlayedAt.Format(db.DateFormat),
	}
}

func nonNilStrings(s []string) []string {
	if s == nil {
		return []string{}
	}
	return s
}
