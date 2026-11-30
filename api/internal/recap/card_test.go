// SPDX-FileCopyrightText: 2026 Juan Medina
// SPDX-License-Identifier: MIT
package recap

import (
	"bytes"
	"context"
	"image/png"
	"testing"
	"time"

	"github.com/juan-medina/yurnik/internal/db"
)

func TestIsAllowedImageURL(t *testing.T) {
	r2Pub := "https://assets.yurnik.social"
	tests := []struct {
		url  string
		want bool
	}{
		{"https://images.igdb.com/igdb/image/upload/t_cover_big/co1234.jpg", true},
		{"https://cdn.discordapp.com/avatars/123/abc.png", true},
		{"https://assets.yurnik.social/avatars/u1?v=1", true},
		{"http://images.igdb.com/igdb/image/upload/t_cover_big/co1234.jpg", false},
		{"https://127.0.0.1/secret.png", false},
		{"https://169.254.169.254/latest/meta-data", false},
		{"https://evil.example.com/pic.png", false},
		{"", false},
	}

	for _, tc := range tests {
		if got := isAllowedImageURL(tc.url, r2Pub); got != tc.want {
			t.Errorf("isAllowedImageURL(%q) = %v, want %v", tc.url, got, tc.want)
		}
	}
}

func TestRenderPlayerAndGlobalCards(t *testing.T) {
	now := time.Date(2026, 11, 30, 0, 0, 0, 0, time.UTC)
	period, err := ParsePeriod("2026-11", now)
	if err != nil {
		t.Fatalf("ParsePeriod: %v", err)
	}
	renderer := NewCardRenderer("https://assets.yurnik.social", nil)

	playerIn := PlayerCardInput{
		Period:      period,
		FrontendURL: "https://yurnik.social",
		Archetype:   "devotee",
		Player: db.User{
			ID:     "u1",
			Handle: "maria",
			Name:   "Maria Chen",
			Color:  "#7c3aed",
		},
		Data: db.PlayerRecapData{
			JourneyCount: 12,
			TotalSeconds: 120000,
			UniqueGames:  4,
			ActiveDays:   9,
			TopGames: []db.RecapTopGame{
				{IGDBID: 1, Name: "Elden Ring", TotalSeconds: 80000, JourneyCount: 7},
				{IGDBID: 2, Name: "Balatro", TotalSeconds: 25000, JourneyCount: 3},
				{IGDBID: 3, Name: "Hades II", TotalSeconds: 15000, JourneyCount: 2},
			},
			GenreHours: []db.ProfileGenreHours{
				{Genre: "RPG", Seconds: 80000},
				{Genre: "Action", Seconds: 95000},
				{Genre: "Indie", Seconds: 40000},
			},
		},
	}

	themes := []string{ThemeYurnik, ThemePurple, ThemeEmber, ThemeEmerald}
	formats := []struct {
		name string
		w, h int
	}{
		{FormatLandscape, 1200, 630},
		{FormatStory, 1080, 1920},
	}

	for _, theme := range themes {
		for _, f := range formats {
			opts := NormalizeCardOptions(f.name, theme)
			data, err := renderer.RenderPlayerCard(context.Background(), playerIn, opts)
			if err != nil {
				t.Fatalf("RenderPlayerCard(%s, %s): %v", theme, f.name, err)
			}
			img, err := png.Decode(bytes.NewReader(data))
			if err != nil {
				t.Fatalf("decode player png (%s, %s): %v", theme, f.name, err)
			}
			if img.Bounds().Dx() != f.w || img.Bounds().Dy() != f.h {
				t.Errorf("player png bounds = %dx%d, want %dx%d", img.Bounds().Dx(), img.Bounds().Dy(), f.w, f.h)
			}
		}
	}

	globalIn := GlobalCardInput{
		Period:      period,
		FrontendURL: "https://yurnik.social",
		Data: db.GlobalRecapData{
			JourneyCount:  240,
			TotalSeconds:  900000,
			UniqueGames:   45,
			ActivePlayers: 18,
			TopGamesByHours: []db.RecapGlobalTopGame{
				{IGDBID: 1, Name: "Elden Ring", TotalSeconds: 300000, PlayerCount: 9},
				{IGDBID: 2, Name: "Balatro", TotalSeconds: 200000, PlayerCount: 12},
			},
			GenreHours: []db.ProfileGenreHours{
				{Genre: "RPG", Seconds: 400000},
				{Genre: "Indie", Seconds: 250000},
			},
		},
	}

	for _, f := range formats {
		opts := NormalizeCardOptions(f.name, ThemeYurnik)
		data, err := renderer.RenderGlobalCard(context.Background(), globalIn, opts)
		if err != nil {
			t.Fatalf("RenderGlobalCard(%s): %v", f.name, err)
		}
		img, err := png.Decode(bytes.NewReader(data))
		if err != nil {
			t.Fatalf("decode global png (%s): %v", f.name, err)
		}
		if img.Bounds().Dx() != f.w || img.Bounds().Dy() != f.h {
			t.Errorf("global png bounds = %dx%d, want %dx%d", img.Bounds().Dx(), img.Bounds().Dy(), f.w, f.h)
		}
	}
}
