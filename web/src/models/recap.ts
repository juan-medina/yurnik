// SPDX-FileCopyrightText: 2026 Juan Medina
// SPDX-License-Identifier: MIT

export type RecapTheme = "yurnik" | "purple" | "ember" | "emerald";
export type RecapCardFormat = "landscape" | "story";
export type RecapPeriodKind = "year" | "month";

export type RecapArchetype =
  | "marathoner"
  | "devotee"
  | "time_traveler"
  | "explorer"
  | "steady_adventurer";

export interface RecapAvailablePeriods {
  years: string[];
  months: string[];
}

export interface RecapTopGame {
  igdbId: number;
  name: string;
  coverUrl?: string;
  releaseYear?: number;
  genres: string[];
  totalSeconds: number;
  journeyCount: number;
  longestSessionSeconds: number;
  sharePercent: number;
}

export interface RecapGlobalTopGame {
  igdbId: number;
  name: string;
  coverUrl?: string;
  releaseYear?: number;
  genres: string[];
  totalSeconds: number;
  journeyCount: number;
  playerCount: number;
}

export interface RecapGenreHours {
  genre: string;
  seconds: number;
}

export interface RecapActivityBucket {
  label: string;
  seconds: number;
  journeyCount: number;
}

export interface RecapSessionRef {
  journeyId: string;
  igdbId: number;
  game: string;
  coverUrl?: string;
  durationSeconds: number;
  playedAt: string;
}

export interface RecapGameRef {
  igdbId: number;
  name: string;
  coverUrl?: string;
  releaseYear: number;
}

export interface PlayerRecap {
  period: string;
  periodKind: RecapPeriodKind;
  periodLabel: string;
  inProgress: boolean;
  player: {
    id: string;
    handle: string;
    name: string;
    avatarUrl?: string;
    color: string;
  };
  archetype: RecapArchetype;
  totals: {
    journeyCount: number;
    totalSeconds: number;
    uniqueGames: number;
    activeDays: number;
    longestStreakDays: number;
    backlogTackled: number;
  };
  topGames: RecapTopGame[];
  genreHours: RecapGenreHours[];
  activityBuckets: RecapActivityBucket[];
  weekdayBuckets?: RecapActivityBucket[];
  longestSession?: RecapSessionRef;
  firstJourney?: RecapSessionRef;
  lastJourney?: RecapSessionRef;
  era: {
    averageReleaseYear?: number;
    oldestGame?: RecapGameRef;
    newestGame?: RecapGameRef;
  };
  availablePeriods: RecapAvailablePeriods;
}

export interface GlobalRecap {
  period: string;
  periodKind: RecapPeriodKind;
  periodLabel: string;
  inProgress: boolean;
  totals: {
    journeyCount: number;
    totalSeconds: number;
    uniqueGames: number;
    activePlayers: number;
  };
  topGamesByHours: RecapGlobalTopGame[];
  topGamesByPlayers: RecapGlobalTopGame[];
  genreHours: RecapGenreHours[];
  activityBuckets: RecapActivityBucket[];
  weekdayBuckets?: RecapActivityBucket[];
  availablePeriods: RecapAvailablePeriods;
}
