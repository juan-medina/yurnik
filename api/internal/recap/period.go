// SPDX-FileCopyrightText: 2026 Juan Medina
// SPDX-License-Identifier: MIT
package recap

import (
	"fmt"
	"math"
	"regexp"
	"strconv"
	"strings"
	"time"

	"github.com/juan-medina/yurnik/internal/db"
)

const minRecapYear = 2020

var (
	yearPeriodRe  = regexp.MustCompile(`^\d{4}$`)
	monthPeriodRe = regexp.MustCompile(`^\d{4}-\d{2}$`)
)

// Period describes a validated yearly ("YYYY") or monthly ("YYYY-MM") recap window.
type Period struct {
	Raw        string
	Kind       string // "year" | "month"
	Start      time.Time
	End        time.Time
	InProgress bool
	Label      string
}

// ParsePeriod parses a "YYYY" or "YYYY-MM" string relative to now.
// Future periods and years before 2020 are rejected.
func ParsePeriod(raw string, now time.Time) (Period, error) {
	raw = strings.TrimSpace(raw)
	nowUTC := now.UTC()
	curYear, curMonth, _ := nowUTC.Date()

	if yearPeriodRe.MatchString(raw) {
		y, err := strconv.Atoi(raw)
		if err != nil || y < minRecapYear || y > curYear {
			return Period{}, fmt.Errorf("invalid recap year %q", raw)
		}
		start := time.Date(y, 1, 1, 0, 0, 0, 0, time.UTC)
		end := time.Date(y+1, 1, 1, 0, 0, 0, 0, time.UTC)
		return Period{
			Raw:        raw,
			Kind:       "year",
			Start:      start,
			End:        end,
			InProgress: nowUTC.Before(end),
			Label:      raw,
		}, nil
	}

	if monthPeriodRe.MatchString(raw) {
		parts := strings.Split(raw, "-")
		y, errY := strconv.Atoi(parts[0])
		m, errM := strconv.Atoi(parts[1])
		if errY != nil || errM != nil || y < minRecapYear || m < 1 || m > 12 {
			return Period{}, fmt.Errorf("invalid recap month %q", raw)
		}
		if y > curYear || (y == curYear && time.Month(m) > curMonth) {
			return Period{}, fmt.Errorf("future recap month %q", raw)
		}
		start := time.Date(y, time.Month(m), 1, 0, 0, 0, 0, time.UTC)
		end := start.AddDate(0, 1, 0)
		return Period{
			Raw:        raw,
			Kind:       "month",
			Start:      start,
			End:        end,
			InProgress: nowUTC.Before(end),
			Label:      start.Format("Jan 2006"),
		}, nil
	}

	return Period{}, fmt.Errorf("invalid recap period %q", raw)
}

// DefaultPeriod picks the latest available year, or the current year if none exist.
func DefaultPeriod(avail db.RecapAvailablePeriods, now time.Time) Period {
	if len(avail.Years) > 0 {
		if p, err := ParsePeriod(avail.Years[0], now); err == nil {
			return p
		}
	}
	p, _ := ParsePeriod(fmt.Sprintf("%04d", now.UTC().Year()), now)
	return p
}

// SelectArchetype assigns a deterministic player archetype for the period.
func SelectArchetype(data db.PlayerRecapData, period Period, now time.Time) string {
	if data.JourneyCount == 0 {
		return "steady_adventurer"
	}

	avgSeconds := float64(data.TotalSeconds) / float64(data.JourneyCount)
	topShare := 0.0
	if len(data.TopGames) > 0 && data.TotalSeconds > 0 {
		topShare = (float64(data.TopGames[0].TotalSeconds) / float64(data.TotalSeconds)) * 100
	}

	if data.LongestSession != nil && data.LongestSession.DurationSeconds >= 5*3600 && avgSeconds >= 2.5*3600 {
		return "marathoner"
	}
	if len(data.TopGames) > 0 && topShare >= 55 && data.JourneyCount >= 3 {
		return "devotee"
	}
	curYear := now.UTC().Year()
	if (data.OldestGame != nil && data.OldestGame.ReleaseYear <= curYear-15) ||
		(data.AverageReleaseYear != nil && *data.AverageReleaseYear <= curYear-8) {
		return "time_traveler"
	}
	if ((period.Kind == "year" && data.UniqueGames >= 10) ||
		(period.Kind == "month" && data.UniqueGames >= 5)) && topShare < 30 {
		return "explorer"
	}
	return "steady_adventurer"
}

func sharePercent(part, total int) int {
	if total <= 0 || part <= 0 {
		return 0
	}
	return int(math.Round((float64(part) / float64(total)) * 100))
}

func formatDurationShort(seconds int) string {
	if seconds <= 0 {
		return "0m"
	}
	h := seconds / 3600
	m := (seconds % 3600) / 60
	if h > 0 && m > 0 {
		return fmt.Sprintf("%dh %dm", h, m)
	}
	if h > 0 {
		return fmt.Sprintf("%dh", h)
	}
	if m > 0 {
		return fmt.Sprintf("%dm", m)
	}
	return "1m"
}

func archetypeDisplayName(archetype string) string {
	switch archetype {
	case "marathoner":
		return "Marathoner"
	case "devotee":
		return "Devotee"
	case "time_traveler":
		return "Time Traveler"
	case "explorer":
		return "Explorer"
	default:
		return "Steady Adventurer"
	}
}
