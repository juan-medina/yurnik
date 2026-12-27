// SPDX-FileCopyrightText: 2026 Juan Medina
// SPDX-License-Identifier: MIT

// Package journeys handles journey confirmation, manual logging, and deletion.
package journeys

import (
	"crypto/ed25519"
	"encoding/json"
	"fmt"
	"log"
	"net/http"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/juan-medina/yurnik/internal/auth"
	"github.com/juan-medina/yurnik/internal/db"
	"github.com/juan-medina/yurnik/internal/middleware"
	"mvdan.cc/xurls/v2"
)

// urlPattern matches URLs (with or without a scheme, e.g. "example.com" or
// "https://example.com") so they can be rejected from journey logs and
// comments. These fields are plain text and never rendered as links, so a
// URL is either spam or useless to the reader — either way, not allowed.
var urlPattern = xurls.Relaxed()

// containsURL reports whether s contains anything that looks like a URL.
func containsURL(s string) bool {
	return urlPattern.MatchString(s)
}

// maxTextLength is the maximum number of characters allowed in the journey
// log and comment text fields. Mirrored on the frontend in
// web/src/lib/constants.ts and enforced at the database level by a CHECK
// constraint.
const maxTextLength = 400

// maxRequestBodyBytes caps the size of JSON request bodies accepted by this
// handler. It is generous for the largest expected payload (a few hundred
// characters of text plus a handful of other fields) so it never rejects a
// legitimate request, while still rejecting wildly oversized bodies before
// they are decoded.
const maxRequestBodyBytes = 16 * 1024

// writeVelocityMinInterval is the minimum time a user must wait between
// journey/comment writes before incurring an escalating cooldown.
const writeVelocityMinInterval = 20 * time.Second

// writeVelocityMaxPenalty caps how long a repeat offender's cooldown can grow to.
const writeVelocityMaxPenalty = 5 * time.Minute

// maxMentionsPerComment caps how many @mentions a single comment can resolve.
// Beyond this is treated as spam, not a legitimate group shout-out.
const maxMentionsPerComment = 10

// Handler handles journey routes.
type Handler struct {
	pool     *pgxpool.Pool
	jwtPriv  ed25519.PrivateKey
	velocity *middleware.VelocityLimiter
}

// NewHandler returns a Handler.
func NewHandler(pool *pgxpool.Pool, jwtPriv ed25519.PrivateKey) *Handler {
	return &Handler{
		pool:     pool,
		jwtPriv:  jwtPriv,
		velocity: middleware.NewVelocityLimiter(writeVelocityMinInterval, writeVelocityMaxPenalty),
	}
}

// checkVelocity enforces the per-user write velocity limit for userID. If
// the user must slow down, it writes a 429 with a Retry-After header and
// returns false.
func (h *Handler) checkVelocity(w http.ResponseWriter, userID string) bool {
	if ok, retryAfter := h.velocity.Allow(userID); !ok {
		seconds := int(retryAfter.Round(time.Second) / time.Second)
		if seconds < 1 {
			seconds = 1
		}
		w.Header().Set("Retry-After", strconv.Itoa(seconds))
		http.Error(w, `{"error":"too_many_requests","message":"you're posting too fast, please slow down"}`, http.StatusTooManyRequests)
		return false
	}
	return true
}

// mentionResp is the JSON shape for a resolved @mention within a comment.
// StartOffset/Length are rune offsets into Text, so the frontend can splice
// in the mentioned user's current handle/name at render time regardless of
// whether they've renamed since the comment was posted.
type mentionResp struct {
	UserID      string `json:"user_id"`
	Handle      string `json:"handle"`
	Name        string `json:"name"`
	StartOffset int    `json:"start_offset"`
	Length      int    `json:"length"`
}

// commentResp is the JSON shape for a single comment.
type commentResp struct {
	ID     string `json:"id"`
	Player struct {
		ID        string  `json:"id"`
		Handle    string  `json:"handle"`
		Name      string  `json:"name"`
		AvatarURL *string `json:"avatar_url,omitempty"`
		Color     string  `json:"color"`
	} `json:"player"`
	Text        string        `json:"text"`
	CommentedAt string        `json:"commented_at"`
	Mentions    []mentionResp `json:"mentions,omitempty"`
}

func toCommentResp(c db.JourneyComment) commentResp {
	var r commentResp
	r.ID = c.ID
	r.Player.ID = c.UserID
	r.Player.Handle = c.PlayerHandle
	r.Player.Name = c.PlayerName
	r.Player.AvatarURL = c.PlayerAvatarURL
	r.Player.Color = c.PlayerColor
	r.Text = c.Body
	r.CommentedAt = c.CreatedAt.UTC().Format(time.RFC3339)
	for _, m := range c.Mentions {
		r.Mentions = append(r.Mentions, mentionResp{
			UserID:      m.UserID,
			Handle:      m.Handle,
			Name:        m.Name,
			StartOffset: m.StartOffset,
			Length:      m.Length,
		})
	}
	return r
}

// Register mounts journey routes on mux.
func (h *Handler) Register(mux *http.ServeMux) {
	mux.HandleFunc("GET /api/journeys/{id}", h.get)
	mux.HandleFunc("GET /api/journeys/{id}/players", h.players)
	mux.HandleFunc("GET /api/journeys/{id}/comments", h.listComments)
	mux.HandleFunc("POST /api/journeys/{id}/comments", h.postComment)
	mux.HandleFunc("DELETE /api/journeys/{id}/comments/{commentId}", h.deleteComment)
	mux.HandleFunc("POST /api/players/me/journeys", h.add)
	mux.HandleFunc("PATCH /api/players/me/journeys/{id}", h.update)
	mux.HandleFunc("DELETE /api/players/me/journeys/{id}", h.delete)
	mux.HandleFunc("GET /api/players/me/journeys", h.listMine)
	mux.HandleFunc("GET /api/players/me/journeys/pending", h.listPending)
	mux.HandleFunc("GET /api/players/me/journeys/pending/count", h.pendingCount)
	mux.HandleFunc("GET /api/players/{id}/journeys", h.listByPlayer)
	mux.HandleFunc("POST /api/players/me/journeys/pending/{id}/confirm", h.confirm)
	mux.HandleFunc("POST /api/players/me/journeys/pending/{id}/discard", h.discard)
	mux.HandleFunc("POST /api/players/me/journeys/pending/{id}/exclude", h.exclude)
}

func (h *Handler) get(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	j, err := db.GetJourneyByID(r.Context(), h.pool, id)
	if err != nil {
		http.Error(w, `{"error":"not_found"}`, http.StatusNotFound)
		return
	}

	type playerResp struct {
		ID        string  `json:"id"`
		Handle    string  `json:"handle"`
		Name      string  `json:"name"`
		AvatarURL *string `json:"avatar_url,omitempty"`
		Color     string  `json:"color"`
	}
	type detailResp struct {
		ID              string     `json:"id"`
		IGDBID          int        `json:"igdb_id"`
		GameTitle       string     `json:"game"`
		CoverURL        *string    `json:"cover_url,omitempty"`
		Genres          []string   `json:"genres"`
		ReleaseYear     *int       `json:"release_year,omitempty"`
		DurationSeconds int        `json:"duration_seconds"`
		Log             *string    `json:"log,omitempty"`
		PlayedAt        string     `json:"played_at"`
		Player          playerResp `json:"player"`
	}

	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(detailResp{
		ID:              j.ID,
		IGDBID:          j.IGDBID,
		GameTitle:       j.GameName,
		CoverURL:        j.CoverURL,
		Genres:          j.Genres,
		ReleaseYear:     j.ReleaseYear,
		DurationSeconds: j.DurationSeconds,
		Log:             j.Log,
		PlayedAt:        j.PlayedAt.Format(db.DateFormat),
		Player: playerResp{
			ID:        j.UserID,
			Handle:    j.PlayerHandle,
			Name:      j.PlayerName,
			AvatarURL: j.PlayerAvatarURL,
			Color:     j.PlayerColor,
		},
	})
}

func (h *Handler) players(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	others, err := db.ListOthersOnJourney(r.Context(), h.pool, id)
	if err != nil {
		log.Printf("journeys/players: %v", err)
		http.Error(w, `{"error":"internal_error"}`, http.StatusInternalServerError)
		return
	}

	followingIDs := map[string]bool{}
	if callerID, ok := auth.TryAuthenticate(w, r, h.jwtPriv, h.pool); ok {
		followingIDs, _ = db.GetFollowingIDs(r.Context(), h.pool, callerID)
	}

	type playerResp struct {
		ID          string  `json:"id"`
		Handle      string  `json:"handle"`
		Name        string  `json:"name"`
		AvatarURL   *string `json:"avatar_url,omitempty"`
		Color       string  `json:"color"`
		IsFollowing bool    `json:"is_following"`
	}
	type entryResp struct {
		JourneyID       string     `json:"journey_id"`
		Player          playerResp `json:"player"`
		DurationSeconds int        `json:"duration_seconds"`
		PlayedAt        string     `json:"played_at"`
	}

	resp := make([]entryResp, 0, len(others))
	for _, p := range others {
		resp = append(resp, entryResp{
			JourneyID: p.JourneyID,
			Player: playerResp{
				ID:          p.UserID,
				Handle:      p.Handle,
				Name:        p.Name,
				AvatarURL:   p.AvatarURL,
				Color:       p.Color,
				IsFollowing: followingIDs[p.UserID],
			},
			DurationSeconds: p.DurationSeconds,
			PlayedAt:        p.PlayedAt.Format(db.DateFormat),
		})
	}

	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(map[string]any{"players": resp})
}

func (h *Handler) listComments(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	limit := 50
	if s := r.URL.Query().Get("limit"); s != "" {
		if n, err := strconv.Atoi(s); err == nil && n > 0 && n <= 100 {
			limit = n
		}
	}
	cursor := r.URL.Query().Get("cursor")
	comments, err := db.ListComments(r.Context(), h.pool, id, limit+1, cursor)
	if err != nil {
		log.Printf("journeys/listComments: %v", err)
		http.Error(w, `{"error":"internal_error"}`, http.StatusInternalServerError)
		return
	}

	result := map[string]any{}
	if len(comments) == limit+1 {
		last := comments[limit-1]
		result["next_cursor"] = db.EncodeCommentCursor(last.CreatedAt, last.ID)
		comments = comments[:limit]
	}
	resp := make([]commentResp, 0, len(comments))
	for _, c := range comments {
		resp = append(resp, toCommentResp(c))
	}
	result["comments"] = resp

	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(result)
}

func (h *Handler) postComment(w http.ResponseWriter, r *http.Request) {
	userID, ok := auth.Authenticate(w, r, h.jwtPriv, h.pool)
	if !ok {
		return
	}
	if !h.checkVelocity(w, userID) {
		return
	}

	id := r.PathValue("id")

	var body struct {
		Text string `json:"text"`
	}
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, maxRequestBodyBytes)).Decode(&body); err != nil {
		http.Error(w, `{"error":"invalid_request"}`, http.StatusBadRequest)
		return
	}
	body.Text = strings.TrimSpace(body.Text)
	if body.Text == "" || !withinMaxTextLength(body.Text) {
		http.Error(w, `{"error":"invalid_request","message":"text must be between 1 and 400 characters"}`, http.StatusBadRequest)
		return
	}
	if containsURL(body.Text) {
		http.Error(w, `{"error":"disallowed_content","message":"links are not allowed in comments"}`, http.StatusBadRequest)
		return
	}

	if last, err := db.LastCommentBody(r.Context(), h.pool, userID); err == nil && last == body.Text {
		http.Error(w, `{"error":"duplicate_content","message":"this is identical to your last comment"}`, http.StatusBadRequest)
		return
	}

	comment, err := db.InsertComment(r.Context(), h.pool, id, userID, body.Text)
	if err != nil {
		log.Printf("journeys/postComment: %v", err)
		http.Error(w, `{"error":"internal_error"}`, http.StatusInternalServerError)
		return
	}

	// @mentions: resolved to a stable user_id, never matched by handle text,
	// so a later Discord rename is reflected automatically when rendered.
	mentionTokens := db.ParseMentions(body.Text, maxMentionsPerComment)
	resolvedMentions, err := db.ResolveMentions(r.Context(), h.pool, mentionTokens)
	if err != nil {
		log.Printf("journeys/postComment: resolve mentions: %v", err)
	}
	var mentionedUserIDs []string
	if len(resolvedMentions) > 0 {
		mentionedUserIDs, err = db.InsertCommentMentions(r.Context(), h.pool, comment.ID, userID, mentionTokens, resolvedMentions)
		if err != nil {
			log.Printf("journeys/postComment: insert mentions: %v", err)
		}
		if byComment, err := db.ListCommentMentions(r.Context(), h.pool, []string{comment.ID}); err == nil {
			comment.Mentions = byComment[comment.ID]
		} else {
			log.Printf("journeys/postComment: list mentions for response: %v", err)
		}
	}

	// Best-effort notification/activity — never block the response on these failures.
	if meta, err := db.GetJourneyMeta(r.Context(), h.pool, id); err == nil {
		if err := db.UpsertCommentNotification(r.Context(), h.pool, meta.OwnerID, userID, id, meta.GameName); err != nil {
			log.Printf("journeys/postComment: upsert notification: %v", err)
		}
		if err := db.RecordActivity(r.Context(), h.pool, userID, meta.OwnerID, "new_comment", &id, &meta.GameName, &comment.ID); err != nil {
			log.Printf("journeys/postComment: record activity: %v", err)
		}

		if priorCommenters, err := db.ListPriorCommenterIDs(r.Context(), h.pool, id, userID); err == nil {
			for _, recipientID := range priorCommenters {
				if recipientID == meta.OwnerID {
					continue
				}
				if err := db.UpsertCommentReplyNotification(r.Context(), h.pool, recipientID, userID, id, meta.GameName); err != nil {
					log.Printf("journeys/postComment: upsert reply notification: %v", err)
				}
			}
		} else {
			log.Printf("journeys/postComment: list prior commenters: %v", err)
		}

		for _, recipientID := range mentionedUserIDs {
			if err := db.UpsertMentionNotification(r.Context(), h.pool, recipientID, userID, id, meta.GameName); err != nil {
				log.Printf("journeys/postComment: upsert mention notification: %v", err)
			}
		}
	}

	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusCreated)
	_ = json.NewEncoder(w).Encode(toCommentResp(comment))
}

func (h *Handler) deleteComment(w http.ResponseWriter, r *http.Request) {
	userID, ok := auth.Authenticate(w, r, h.jwtPriv, h.pool)
	if !ok {
		return
	}

	commentId := r.PathValue("commentId")
	if err := db.DeleteComment(r.Context(), h.pool, commentId, userID); err != nil {
		http.Error(w, `{"error":"not_found"}`, http.StatusNotFound)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

// pendingResponse is the JSON shape for a pending journey.
type pendingResponse struct {
	ID          string   `json:"id"`
	Status      string   `json:"status"`
	IGDBID      *int     `json:"igdb_id,omitempty"`
	GameTitle   *string  `json:"game,omitempty"`
	CoverURL    *string  `json:"cover_url,omitempty"`
	Genres      []string `json:"genres,omitempty"`
	ExeName     *string  `json:"exe_name,omitempty"`
	PathHash    *string  `json:"path_hash,omitempty"`
	WindowTitle *string  `json:"window_title,omitempty"`
	StartedAt   string   `json:"started_at"`
	EndedAt     *string  `json:"ended_at,omitempty"`
	Duration    string   `json:"duration,omitempty"`
}

// journeyResponse is the JSON shape for a confirmed journey.
type journeyResponse struct {
	ID                   string   `json:"id"`
	IGDBID               int      `json:"igdb_id"`
	GameTitle            string   `json:"game"`
	CoverURL             *string  `json:"cover_url,omitempty"`
	Genres               []string `json:"genres"`
	ReleaseYear          *int     `json:"release_year,omitempty"`
	StartedAt            string   `json:"started_at"`
	EndedAt              string   `json:"ended_at"`
	DurationSeconds      int      `json:"duration_seconds"`
	TotalDurationSeconds int      `json:"total_duration_seconds"`
	Log                  *string  `json:"log,omitempty"`
	PlayedAt             string   `json:"played_at"`
}

func (h *Handler) listPending(w http.ResponseWriter, r *http.Request) {
	userID, ok := auth.Authenticate(w, r, h.jwtPriv, h.pool)
	if !ok {
		return
	}

	pending, err := db.ListPendingJourneys(r.Context(), h.pool, userID)
	if err != nil {
		log.Printf("journeys/listPending: %v", err)
		http.Error(w, `{"error":"internal_error"}`, http.StatusInternalServerError)
		return
	}

	resp := make([]pendingResponse, 0, len(pending))
	for _, p := range pending {
		item := pendingResponse{
			ID:          p.ID,
			Status:      p.Status,
			IGDBID:      p.IGDBID,
			GameTitle:   p.GameName,
			CoverURL:    p.CoverURL,
			Genres:      p.Genres,
			ExeName:     p.ExeName,
			PathHash:    p.PathHash,
			WindowTitle: p.WindowTitle,
			StartedAt:   p.StartedAt.UTC().Format(time.RFC3339),
		}
		if p.EndedAt != nil {
			s := p.EndedAt.UTC().Format(time.RFC3339)
			item.EndedAt = &s
			item.Duration = formatDuration(p.EndedAt.Sub(p.StartedAt))
		}
		resp = append(resp, item)
	}

	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(map[string]any{"journeys": resp})
}

func (h *Handler) pendingCount(w http.ResponseWriter, r *http.Request) {
	userID, ok := auth.Authenticate(w, r, h.jwtPriv, h.pool)
	if !ok {
		return
	}

	count, err := db.CountPendingJourneys(r.Context(), h.pool, userID)
	if err != nil {
		log.Printf("journeys/pendingCount: %v", err)
		http.Error(w, `{"error":"internal_error"}`, http.StatusInternalServerError)
		return
	}

	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(map[string]any{"count": count})
}

func (h *Handler) confirm(w http.ResponseWriter, r *http.Request) {
	userID, ok := auth.Authenticate(w, r, h.jwtPriv, h.pool)
	if !ok {
		return
	}
	if !h.checkVelocity(w, userID) {
		return
	}

	id := r.PathValue("id")

	pending, err := db.GetPendingJourney(r.Context(), h.pool, id, userID)
	if err != nil {
		http.Error(w, `{"error":"not_found"}`, http.StatusNotFound)
		return
	}

	var body struct {
		IGDBID          *int    `json:"igdb_id"`
		DurationSeconds *int    `json:"duration_seconds"`
		PlayedAt        *string `json:"played_at"`
		Log             *string `json:"log"`
	}
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, maxRequestBodyBytes)).Decode(&body); err != nil {
		http.Error(w, `{"error":"invalid_request"}`, http.StatusBadRequest)
		return
	}
	if body.IGDBID == nil {
		http.Error(w, `{"error":"invalid_request","message":"igdb_id is required"}`, http.StatusBadRequest)
		return
	}

	startedAt, endedAt, playedAt, duration, err := resolveConfirmFields(pending, body.DurationSeconds, body.PlayedAt)
	if err != nil {
		http.Error(w, fmt.Sprintf(`{"error":"invalid_request","message":%q}`, err.Error()), http.StatusBadRequest)
		return
	}

	normalizedLog, ok := normalizeLog(body.Log)
	if !ok {
		http.Error(w, `{"error":"invalid_request","message":"log must be at most 400 characters"}`, http.StatusBadRequest)
		return
	}
	if normalizedLog != nil {
		if containsURL(*normalizedLog) {
			http.Error(w, `{"error":"disallowed_content","message":"links are not allowed in journey logs"}`, http.StatusBadRequest)
			return
		}
		if last, err := db.LastJourneyLog(r.Context(), h.pool, userID); err == nil && last != nil && *last == *normalizedLog {
			http.Error(w, `{"error":"duplicate_content","message":"this is identical to your last journey log"}`, http.StatusBadRequest)
			return
		}
	}

	journeyID, err := db.InsertJourney(r.Context(), h.pool, db.Journey{
		UserID:          userID,
		IGDBID:          *body.IGDBID,
		StartedAt:       startedAt,
		EndedAt:         endedAt,
		DurationSeconds: duration,
		Log:             normalizedLog,
		PlayedAt:        playedAt,
	})
	if err != nil {
		log.Printf("journeys/confirm: insert journey: %v", err)
		http.Error(w, `{"error":"internal_error"}`, http.StatusInternalServerError)
		return
	}

	if pending.ExeName != nil {
		pathHash := ""
		if pending.PathHash != nil {
			pathHash = *pending.PathHash
		}
		if err := db.UpsertGameHint(r.Context(), h.pool, userID, *pending.ExeName, pathHash, *body.IGDBID); err != nil {
			log.Printf("journeys/confirm: upsert hint for %s: %v", *pending.ExeName, err)
		}
	}

	if err := db.DeletePendingJourney(r.Context(), h.pool, id, userID); err != nil {
		log.Printf("journeys/confirm: delete pending %s: %v", id, err)
	}

	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(map[string]string{"id": journeyID})
}

func (h *Handler) discard(w http.ResponseWriter, r *http.Request) {
	userID, ok := auth.Authenticate(w, r, h.jwtPriv, h.pool)
	if !ok {
		return
	}

	id := r.PathValue("id")
	if err := db.DeletePendingJourney(r.Context(), h.pool, id, userID); err != nil {
		http.Error(w, `{"error":"not_found"}`, http.StatusNotFound)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (h *Handler) exclude(w http.ResponseWriter, r *http.Request) {
	userID, ok := auth.Authenticate(w, r, h.jwtPriv, h.pool)
	if !ok {
		return
	}

	id := r.PathValue("id")

	pending, err := db.GetPendingJourney(r.Context(), h.pool, id, userID)
	if err != nil {
		http.Error(w, `{"error":"not_found"}`, http.StatusNotFound)
		return
	}

	if pending.ExeName == nil {
		http.Error(w, `{"error":"invalid_request","message":"journey has no associated executable"}`, http.StatusBadRequest)
		return
	}

	pathHash := ""
	if pending.PathHash != nil {
		pathHash = *pending.PathHash
	}

	if err := db.InsertExclusion(r.Context(), h.pool, userID, *pending.ExeName, pathHash); err != nil {
		log.Printf("journeys/exclude: insert exclusion: %v", err)
		http.Error(w, `{"error":"internal_error"}`, http.StatusInternalServerError)
		return
	}

	if err := db.DeletePendingJourneysByExe(r.Context(), h.pool, userID, *pending.ExeName, pathHash); err != nil {
		log.Printf("journeys/exclude: delete pending for %s: %v", *pending.ExeName, err)
	}

	w.WriteHeader(http.StatusNoContent)
}

func (h *Handler) add(w http.ResponseWriter, r *http.Request) {
	userID, ok := auth.Authenticate(w, r, h.jwtPriv, h.pool)
	if !ok {
		return
	}
	if !h.checkVelocity(w, userID) {
		return
	}

	var body struct {
		IGDBID          int     `json:"igdb_id"`
		DurationSeconds int     `json:"duration_seconds"`
		PlayedAt        string  `json:"played_at"`
		Log             *string `json:"log"`
	}
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, maxRequestBodyBytes)).Decode(&body); err != nil {
		http.Error(w, `{"error":"invalid_request"}`, http.StatusBadRequest)
		return
	}
	if body.IGDBID == 0 {
		http.Error(w, `{"error":"invalid_request","message":"igdb_id is required"}`, http.StatusBadRequest)
		return
	}
	if body.DurationSeconds < 60 {
		http.Error(w, `{"error":"invalid_request","message":"duration_seconds must be at least 60"}`, http.StatusBadRequest)
		return
	}

	playedAt, err := parsePlayedAt(body.PlayedAt)
	if err != nil {
		http.Error(w, `{"error":"invalid_request","message":"played_at must be a valid date"}`, http.StatusBadRequest)
		return
	}

	normalizedLog, ok := normalizeLog(body.Log)
	if !ok {
		http.Error(w, `{"error":"invalid_request","message":"log must be at most 400 characters"}`, http.StatusBadRequest)
		return
	}
	if normalizedLog != nil {
		if containsURL(*normalizedLog) {
			http.Error(w, `{"error":"disallowed_content","message":"links are not allowed in journey logs"}`, http.StatusBadRequest)
			return
		}
		if last, err := db.LastJourneyLog(r.Context(), h.pool, userID); err == nil && last != nil && *last == *normalizedLog {
			http.Error(w, `{"error":"duplicate_content","message":"this is identical to your last journey log"}`, http.StatusBadRequest)
			return
		}
	}
	body.Log = normalizedLog

	endedAt := time.Now().UTC()
	startedAt := endedAt.Add(-time.Duration(body.DurationSeconds) * time.Second)
	duration := body.DurationSeconds

	journeyID, err := db.InsertJourney(r.Context(), h.pool, db.Journey{
		UserID:          userID,
		IGDBID:          body.IGDBID,
		StartedAt:       startedAt,
		EndedAt:         endedAt,
		DurationSeconds: duration,
		Log:             body.Log,
		PlayedAt:        playedAt,
	})
	if err != nil {
		log.Printf("journeys/add: %v", err)
		http.Error(w, `{"error":"internal_error"}`, http.StatusInternalServerError)
		return
	}

	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusCreated)
	_ = json.NewEncoder(w).Encode(map[string]string{"id": journeyID})
}

func (h *Handler) update(w http.ResponseWriter, r *http.Request) {
	userID, ok := auth.Authenticate(w, r, h.jwtPriv, h.pool)
	if !ok {
		return
	}
	if !h.checkVelocity(w, userID) {
		return
	}

	id := r.PathValue("id")

	var body struct {
		IGDBID          int     `json:"igdb_id"`
		DurationSeconds int     `json:"duration_seconds"`
		PlayedAt        string  `json:"played_at"`
		Log             *string `json:"log"`
	}
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, maxRequestBodyBytes)).Decode(&body); err != nil {
		http.Error(w, `{"error":"invalid_request"}`, http.StatusBadRequest)
		return
	}
	if body.IGDBID == 0 {
		http.Error(w, `{"error":"invalid_request","message":"igdb_id is required"}`, http.StatusBadRequest)
		return
	}
	if body.DurationSeconds < 60 {
		http.Error(w, `{"error":"invalid_request","message":"duration_seconds must be at least 60"}`, http.StatusBadRequest)
		return
	}

	playedAt, err := parsePlayedAt(body.PlayedAt)
	if err != nil {
		http.Error(w, `{"error":"invalid_request","message":"played_at must be a valid date"}`, http.StatusBadRequest)
		return
	}

	normalizedLog, ok := normalizeLog(body.Log)
	if !ok {
		http.Error(w, `{"error":"invalid_request","message":"log must be at most 400 characters"}`, http.StatusBadRequest)
		return
	}
	if normalizedLog != nil && containsURL(*normalizedLog) {
		http.Error(w, `{"error":"disallowed_content","message":"links are not allowed in journey logs"}`, http.StatusBadRequest)
		return
	}

	endedAt := time.Now().UTC()

	if err := db.UpdateJourney(r.Context(), h.pool, id, userID, body.IGDBID, body.DurationSeconds, endedAt, playedAt, normalizedLog); err != nil {
		log.Printf("journeys/update: %v", err)
		http.Error(w, `{"error":"not_found"}`, http.StatusNotFound)
		return
	}

	w.WriteHeader(http.StatusNoContent)
}

func (h *Handler) delete(w http.ResponseWriter, r *http.Request) {
	userID, ok := auth.Authenticate(w, r, h.jwtPriv, h.pool)
	if !ok {
		return
	}

	id := r.PathValue("id")
	if err := db.DeleteJourney(r.Context(), h.pool, id, userID); err != nil {
		http.Error(w, `{"error":"not_found"}`, http.StatusNotFound)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (h *Handler) listMine(w http.ResponseWriter, r *http.Request) {
	userID, ok := auth.Authenticate(w, r, h.jwtPriv, h.pool)
	if !ok {
		return
	}

	limitStr := r.URL.Query().Get("limit")
	limit := 20
	if limitStr != "" {
		if n, err := strconv.Atoi(limitStr); err == nil && n > 0 && n <= 50 {
			limit = n
		}
	}
	cursor := r.URL.Query().Get("cursor")

	journeys, err := db.ListJourneysByUser(r.Context(), h.pool, userID, limit+1, cursor)
	if err != nil {
		log.Printf("journeys/listMine: %v", err)
		http.Error(w, `{"error":"internal_error"}`, http.StatusInternalServerError)
		return
	}

	var nextCursor string
	if len(journeys) > limit {
		nextCursor = db.EncodeJourneyCursor(journeys[limit].PlayedAt, journeys[limit].CreatedAt)
		journeys = journeys[:limit]
	}

	resp := make([]journeyResponse, 0, len(journeys))
	for _, j := range journeys {
		item := journeyResponse{
			ID:                   j.ID,
			IGDBID:               j.IGDBID,
			GameTitle:            j.GameName,
			CoverURL:             j.CoverURL,
			Genres:               j.Genres,
			ReleaseYear:          j.ReleaseYear,
			StartedAt:            j.StartedAt.UTC().Format(time.RFC3339),
			EndedAt:              j.EndedAt.UTC().Format(time.RFC3339),
			DurationSeconds:      j.DurationSeconds,
			TotalDurationSeconds: j.TotalDurationSeconds,
			Log:                  j.Log,
			PlayedAt:             j.PlayedAt.Format(db.DateFormat),
		}
		resp = append(resp, item)
	}

	result := map[string]any{"journeys": resp}
	if nextCursor != "" {
		result["next_cursor"] = nextCursor
	}

	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(result)
}

func (h *Handler) listByPlayer(w http.ResponseWriter, r *http.Request) {
	value := r.PathValue("id")
	player, err := db.GetUserByHandle(r.Context(), h.pool, value)
	if err != nil {
		http.Error(w, `{"error":"not_found"}`, http.StatusNotFound)
		return
	}
	playerID := player.ID

	limitStr := r.URL.Query().Get("limit")
	limit := 20
	if limitStr != "" {
		if n, err := strconv.Atoi(limitStr); err == nil && n > 0 && n <= 50 {
			limit = n
		}
	}
	cursor := r.URL.Query().Get("cursor")

	journeys, err := db.ListJourneysByUser(r.Context(), h.pool, playerID, limit+1, cursor)
	if err != nil {
		log.Printf("journeys/listByPlayer: %v", err)
		http.Error(w, `{"error":"internal_error"}`, http.StatusInternalServerError)
		return
	}

	var nextCursor string
	if len(journeys) > limit {
		nextCursor = db.EncodeJourneyCursor(journeys[limit].PlayedAt, journeys[limit].CreatedAt)
		journeys = journeys[:limit]
	}

	resp := make([]journeyResponse, 0, len(journeys))
	for _, j := range journeys {
		item := journeyResponse{
			ID:                   j.ID,
			IGDBID:               j.IGDBID,
			GameTitle:            j.GameName,
			CoverURL:             j.CoverURL,
			Genres:               j.Genres,
			ReleaseYear:          j.ReleaseYear,
			StartedAt:            j.StartedAt.UTC().Format(time.RFC3339),
			EndedAt:              j.EndedAt.UTC().Format(time.RFC3339),
			DurationSeconds:      j.DurationSeconds,
			TotalDurationSeconds: j.TotalDurationSeconds,
			Log:                  j.Log,
			PlayedAt:             j.PlayedAt.Format(db.DateFormat),
		}
		resp = append(resp, item)
	}

	result := map[string]any{"journeys": resp}
	if nextCursor != "" {
		result["next_cursor"] = nextCursor
	}

	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(result)
}

// withinMaxTextLength reports whether s is at most maxTextLength characters.
func withinMaxTextLength(s string) bool {
	return utf8.RuneCountInString(s) <= maxTextLength
}

// normalizeLog trims s and returns nil if the result is empty, so a
// whitespace-only log is stored the same as an absent one. ok is false if
// the trimmed text exceeds maxTextLength.
func normalizeLog(s *string) (*string, bool) {
	if s == nil {
		return nil, true
	}
	trimmed := strings.TrimSpace(*s)
	if trimmed == "" {
		return nil, true
	}
	if !withinMaxTextLength(trimmed) {
		return nil, false
	}
	return &trimmed, true
}

// parsePlayedAt parses a played_at date string (db.DateFormat). An empty
// string defaults to today (UTC).
func parsePlayedAt(s string) (time.Time, error) {
	if s == "" {
		now := time.Now().UTC()
		return time.Date(now.Year(), now.Month(), now.Day(), 0, 0, 0, 0, time.UTC), nil
	}
	return time.Parse(db.DateFormat, s)
}

// resolveConfirmFields computes the duration and played date for a journey
// being confirmed from a pending journey, applying the user's overrides if
// given. startedAt/endedAt are bookkeeping derived from the duration the same
// way the manual "add journey" flow derives them — confirm is otherwise just
// add, pre-populated from the pending capture.
func resolveConfirmFields(pending db.PendingJourney, overrideDuration *int, overridePlayedAt *string) (startedAt, endedAt, playedAt time.Time, durationSeconds int, err error) {
	if overrideDuration != nil {
		durationSeconds = *overrideDuration
	} else {
		capturedEnd := time.Now().UTC()
		if pending.EndedAt != nil {
			capturedEnd = *pending.EndedAt
		}
		durationSeconds = int(capturedEnd.Sub(pending.StartedAt).Seconds())
	}
	if durationSeconds < 60 {
		return time.Time{}, time.Time{}, time.Time{}, 0, fmt.Errorf("duration_seconds must be at least 60")
	}

	if overridePlayedAt != nil && *overridePlayedAt != "" {
		playedAt, err = parsePlayedAt(*overridePlayedAt)
		if err != nil {
			return time.Time{}, time.Time{}, time.Time{}, 0, fmt.Errorf("played_at must be a valid date")
		}
	} else {
		s := pending.StartedAt.UTC()
		playedAt = time.Date(s.Year(), s.Month(), s.Day(), 0, 0, 0, 0, time.UTC)
	}

	endedAt = time.Now().UTC()
	startedAt = endedAt.Add(-time.Duration(durationSeconds) * time.Second)
	return startedAt, endedAt, playedAt, durationSeconds, nil
}

func formatDuration(d time.Duration) string {
	h := int(d.Hours())
	m := int(d.Minutes()) % 60
	if h > 0 {
		return strconv.Itoa(h) + "h " + strconv.Itoa(m) + "m"
	}
	return strconv.Itoa(m) + "m"
}
