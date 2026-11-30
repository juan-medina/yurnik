// SPDX-FileCopyrightText: 2026 Juan Medina
// SPDX-License-Identifier: MIT

import { API_BASE, apiFetch } from "@/lib/api";
import type {
  GlobalRecap,
  PlayerRecap,
  RecapArchetype,
  RecapCardFormat,
  RecapGlobalTopGame,
  RecapSessionRef,
  RecapTheme,
} from "@/models/recap";

type RawTopGame = {
  igdb_id: number;
  name: string;
  cover_url?: string;
  release_year?: number;
  genres: string[];
  total_seconds: number;
  journey_count: number;
  longest_session_seconds: number;
  share_percent: number;
};

type RawGlobalTopGame = {
  igdb_id: number;
  name: string;
  cover_url?: string;
  release_year?: number;
  genres: string[];
  total_seconds: number;
  journey_count: number;
  player_count: number;
};

type RawSessionRef = {
  journey_id: string;
  igdb_id: number;
  game: string;
  cover_url?: string;
  duration_seconds: number;
  played_at: string;
};

type RawGameRef = {
  igdb_id: number;
  name: string;
  cover_url?: string;
  release_year: number;
};

type RawBucket = {
  label: string;
  seconds: number;
  journey_count: number;
};

type RawPlayerRecap = {
  period: string;
  period_kind: "year" | "month";
  period_label: string;
  in_progress: boolean;
  player: {
    id: string;
    handle: string;
    name: string;
    avatar_url?: string;
    color: string;
  };
  archetype: RecapArchetype;
  totals: {
    journey_count: number;
    total_seconds: number;
    unique_games: number;
    active_days: number;
    longest_streak_days: number;
    backlog_tackled: number;
  };
  top_games: RawTopGame[];
  genre_hours: { genre: string; seconds: number }[];
  activity_buckets: RawBucket[];
  weekday_buckets?: RawBucket[];
  longest_session?: RawSessionRef;
  first_journey?: RawSessionRef;
  last_journey?: RawSessionRef;
  era: {
    average_release_year?: number;
    oldest_game?: RawGameRef;
    newest_game?: RawGameRef;
  };
  available_periods: {
    years: string[];
    months: string[];
  };
};

type RawGlobalRecap = {
  period: string;
  period_kind: "year" | "month";
  period_label: string;
  in_progress: boolean;
  totals: {
    journey_count: number;
    total_seconds: number;
    unique_games: number;
    active_players: number;
  };
  top_games_by_hours: RawGlobalTopGame[];
  top_games_by_players: RawGlobalTopGame[];
  genre_hours: { genre: string; seconds: number }[];
  activity_buckets: RawBucket[];
  weekday_buckets?: RawBucket[];
  available_periods: {
    years: string[];
    months: string[];
  };
};

function mapSessionRef(r?: RawSessionRef): RecapSessionRef | undefined {
  if (!r) return undefined;
  return {
    journeyId: r.journey_id,
    igdbId: r.igdb_id,
    game: r.game,
    coverUrl: r.cover_url,
    durationSeconds: r.duration_seconds,
    playedAt: r.played_at,
  };
}

function mapGlobalGames(list?: RawGlobalTopGame[]): RecapGlobalTopGame[] {
  return (list ?? []).map((g) => ({
    igdbId: g.igdb_id,
    name: g.name,
    coverUrl: g.cover_url,
    releaseYear: g.release_year,
    genres: g.genres ?? [],
    totalSeconds: g.total_seconds,
    journeyCount: g.journey_count,
    playerCount: g.player_count,
  }));
}

export async function getPlayerRecap(handle: string, period?: string): Promise<PlayerRecap> {
  const url = new URL(`${API_BASE}/api/players/${encodeURIComponent(handle)}/recap`);
  if (period) url.searchParams.set("period", period);
  const resp = await apiFetch(url.toString());
  if (!resp.ok) throw new Error(`get player recap: ${resp.status}`);
  const r: RawPlayerRecap = await resp.json();

  return {
    period: r.period,
    periodKind: r.period_kind,
    periodLabel: r.period_label,
    inProgress: r.in_progress,
    player: {
      id: r.player.id,
      handle: r.player.handle,
      name: r.player.name,
      avatarUrl: r.player.avatar_url,
      color: r.player.color,
    },
    archetype: r.archetype,
    totals: {
      journeyCount: r.totals.journey_count,
      totalSeconds: r.totals.total_seconds,
      uniqueGames: r.totals.unique_games,
      activeDays: r.totals.active_days,
      longestStreakDays: r.totals.longest_streak_days,
      backlogTackled: r.totals.backlog_tackled,
    },
    topGames: (r.top_games ?? []).map((g) => ({
      igdbId: g.igdb_id,
      name: g.name,
      coverUrl: g.cover_url,
      releaseYear: g.release_year,
      genres: g.genres ?? [],
      totalSeconds: g.total_seconds,
      journeyCount: g.journey_count,
      longestSessionSeconds: g.longest_session_seconds,
      sharePercent: g.share_percent,
    })),
    genreHours: r.genre_hours ?? [],
    activityBuckets: (r.activity_buckets ?? []).map((b) => ({
      label: b.label,
      seconds: b.seconds,
      journeyCount: b.journey_count,
    })),
    weekdayBuckets: r.weekday_buckets?.map((b) => ({
      label: b.label,
      seconds: b.seconds,
      journeyCount: b.journey_count,
    })),
    longestSession: mapSessionRef(r.longest_session),
    firstJourney: mapSessionRef(r.first_journey),
    lastJourney: mapSessionRef(r.last_journey),
    era: {
      averageReleaseYear: r.era?.average_release_year,
      oldestGame: r.era?.oldest_game
        ? {
            igdbId: r.era.oldest_game.igdb_id,
            name: r.era.oldest_game.name,
            coverUrl: r.era.oldest_game.cover_url,
            releaseYear: r.era.oldest_game.release_year,
          }
        : undefined,
      newestGame: r.era?.newest_game
        ? {
            igdbId: r.era.newest_game.igdb_id,
            name: r.era.newest_game.name,
            coverUrl: r.era.newest_game.cover_url,
            releaseYear: r.era.newest_game.release_year,
          }
        : undefined,
    },
    availablePeriods: {
      years: r.available_periods?.years ?? [],
      months: r.available_periods?.months ?? [],
    },
  };
}

export async function getGlobalRecap(period?: string): Promise<GlobalRecap> {
  const url = new URL(`${API_BASE}/api/recap/global`);
  if (period) url.searchParams.set("period", period);
  const resp = await apiFetch(url.toString());
  if (!resp.ok) throw new Error(`get global recap: ${resp.status}`);
  const r: RawGlobalRecap = await resp.json();

  return {
    period: r.period,
    periodKind: r.period_kind,
    periodLabel: r.period_label,
    inProgress: r.in_progress,
    totals: {
      journeyCount: r.totals.journey_count,
      totalSeconds: r.totals.total_seconds,
      uniqueGames: r.totals.unique_games,
      activePlayers: r.totals.active_players,
    },
    topGamesByHours: mapGlobalGames(r.top_games_by_hours),
    topGamesByPlayers: mapGlobalGames(r.top_games_by_players),
    genreHours: r.genre_hours ?? [],
    activityBuckets: (r.activity_buckets ?? []).map((b) => ({
      label: b.label,
      seconds: b.seconds,
      journeyCount: b.journey_count,
    })),
    weekdayBuckets: r.weekday_buckets?.map((b) => ({
      label: b.label,
      seconds: b.seconds,
      journeyCount: b.journey_count,
    })),
    availablePeriods: {
      years: r.available_periods?.years ?? [],
      months: r.available_periods?.months ?? [],
    },
  };
}

export function getPlayerRecapCardUrl(
  handle: string,
  period: string,
  opts: { format: RecapCardFormat; theme: RecapTheme },
): string {
  const url = new URL(`${API_BASE}/api/players/${encodeURIComponent(handle)}/recap/card.png`);
  url.searchParams.set("period", period);
  url.searchParams.set("format", opts.format);
  url.searchParams.set("theme", opts.theme);
  return url.toString();
}

export function getGlobalRecapCardUrl(
  period: string,
  opts: { format: RecapCardFormat; theme: RecapTheme },
): string {
  const url = new URL(`${API_BASE}/api/recap/global/card.png`);
  url.searchParams.set("period", period);
  url.searchParams.set("format", opts.format);
  url.searchParams.set("theme", opts.theme);
  return url.toString();
}

export async function downloadRecapCard(url: string, filename: string): Promise<void> {
  const resp = await apiFetch(url);
  if (!resp.ok) throw new Error(`download recap card: ${resp.status}`);
  const blob = await resp.blob();
  const objectUrl = URL.createObjectURL(blob);
  const a = document.createElement("a");
  a.href = objectUrl;
  a.download = filename;
  document.body.appendChild(a);
  a.click();
  a.remove();
  URL.revokeObjectURL(objectUrl);
}
