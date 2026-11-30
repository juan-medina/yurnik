// SPDX-FileCopyrightText: 2026 Juan Medina
// SPDX-License-Identifier: MIT
package recap

import (
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/juan-medina/yurnik/internal/db"
)

func TestParsePeriod(t *testing.T) {
	now := time.Date(2026, 11, 30, 12, 0, 0, 0, time.UTC)

	tests := []struct {
		name           string
		raw            string
		wantErr        bool
		wantKind       string
		wantInProgress bool
		wantLabel      string
	}{
		{name: "past year", raw: "2025", wantKind: "year", wantInProgress: false, wantLabel: "2025"},
		{name: "current year", raw: "2026", wantKind: "year", wantInProgress: true, wantLabel: "2026"},
		{name: "past month", raw: "2026-10", wantKind: "month", wantInProgress: false, wantLabel: "Oct 2026"},
		{name: "current month", raw: "2026-11", wantKind: "month", wantInProgress: true, wantLabel: "Nov 2026"},
		{name: "future month", raw: "2026-12", wantErr: true},
		{name: "future year", raw: "2027", wantErr: true},
		{name: "too old year", raw: "2019", wantErr: true},
		{name: "invalid month 13", raw: "2026-13", wantErr: true},
		{name: "invalid month 00", raw: "2026-00", wantErr: true},
		{name: "bad format", raw: "2026-nov", wantErr: true},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			p, err := ParsePeriod(tc.raw, now)
			if tc.wantErr {
				if err == nil {
					t.Fatalf("expected error for %q, got %+v", tc.raw, p)
				}
				return
			}
			if err != nil {
				t.Fatalf("unexpected error for %q: %v", tc.raw, err)
			}
			if p.Kind != tc.wantKind {
				t.Errorf("Kind = %q, want %q", p.Kind, tc.wantKind)
			}
			if p.InProgress != tc.wantInProgress {
				t.Errorf("InProgress = %v, want %v", p.InProgress, tc.wantInProgress)
			}
			if p.Label != tc.wantLabel {
				t.Errorf("Label = %q, want %q", p.Label, tc.wantLabel)
			}
		})
	}
}

func TestSelectArchetype(t *testing.T) {
	now := time.Date(2026, 11, 30, 0, 0, 0, 0, time.UTC)
	yr, _ := ParsePeriod("2026", now)
	mo, _ := ParsePeriod("2026-11", now)

	t.Run("marathoner", func(t *testing.T) {
		data := db.PlayerRecapData{
			JourneyCount:   4,
			TotalSeconds:   4 * 3 * 3600,
			LongestSession: &db.RecapSessionRef{DurationSeconds: 5 * 3600},
		}
		if got := SelectArchetype(data, yr, now); got != "marathoner" {
			t.Errorf("got %q, want marathoner", got)
		}
	})

	t.Run("devotee", func(t *testing.T) {
		data := db.PlayerRecapData{
			JourneyCount: 5,
			TotalSeconds: 10000,
			TopGames:     []db.RecapTopGame{{TotalSeconds: 6000}},
		}
		if got := SelectArchetype(data, yr, now); got != "devotee" {
			t.Errorf("got %q, want devotee", got)
		}
	})

	t.Run("time_traveler", func(t *testing.T) {
		data := db.PlayerRecapData{
			JourneyCount: 2,
			TotalSeconds: 7200,
			OldestGame:   &db.RecapGameRef{ReleaseYear: 1998},
		}
		if got := SelectArchetype(data, yr, now); got != "time_traveler" {
			t.Errorf("got %q, want time_traveler", got)
		}
	})

	t.Run("explorer monthly", func(t *testing.T) {
		data := db.PlayerRecapData{
			JourneyCount: 6,
			UniqueGames:  5,
			TotalSeconds: 10000,
			TopGames:     []db.RecapTopGame{{TotalSeconds: 2000}},
		}
		if got := SelectArchetype(data, mo, now); got != "explorer" {
			t.Errorf("got %q, want explorer", got)
		}
	})

	t.Run("steady_adventurer fallback", func(t *testing.T) {
		data := db.PlayerRecapData{
			JourneyCount: 2,
			UniqueGames:  2,
			TotalSeconds: 3600,
		}
		if got := SelectArchetype(data, yr, now); got != "steady_adventurer" {
			t.Errorf("got %q, want steady_adventurer", got)
		}
	})
}

func TestGlobalHandlers_RejectInvalidPeriod(t *testing.T) {
	h := NewHandler(nil, nil, "https://yurnik.social")
	h.now = func() time.Time { return time.Date(2026, 11, 30, 0, 0, 0, 0, time.UTC) }
	mux := http.NewServeMux()
	h.Register(mux)

	for _, path := range []string{
		"/api/recap/global?period=2027",
		"/api/recap/global?period=bad",
		"/api/recap/global/card.png?period=2026-12",
	} {
		r := httptest.NewRequest(http.MethodGet, path, nil)
		w := httptest.NewRecorder()
		mux.ServeHTTP(w, r)
		if w.Code != http.StatusBadRequest {
			t.Errorf("GET %s status = %d, want 400", path, w.Code)
		}
	}
}
