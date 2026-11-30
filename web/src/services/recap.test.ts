// SPDX-FileCopyrightText: 2026 Juan Medina
// SPDX-License-Identifier: MIT
import { afterEach, describe, expect, it, vi } from "vitest";
import {
  getGlobalRecap,
  getGlobalRecapCardUrl,
  getPlayerRecap,
  getPlayerRecapCardUrl,
} from "@/services/recap";

afterEach(() => vi.unstubAllGlobals());

describe("recap service", () => {
  it("maps player recap response to camelCase model", async () => {
    vi.stubGlobal(
      "fetch",
      vi.fn().mockResolvedValue(
        new Response(
          JSON.stringify({
            period: "2026-11",
            period_kind: "month",
            period_label: "Nov 2026",
            in_progress: true,
            player: { id: "u1", handle: "maria", name: "Maria", color: "#7c3aed" },
            archetype: "devotee",
            totals: {
              journey_count: 4,
              total_seconds: 14400,
              unique_games: 2,
              active_days: 3,
              longest_streak_days: 2,
              backlog_tackled: 1,
            },
            top_games: [
              {
                igdb_id: 119388,
                name: "Elden Ring",
                genres: ["RPG"],
                total_seconds: 10800,
                journey_count: 3,
                longest_session_seconds: 5400,
                share_percent: 75,
              },
            ],
            genre_hours: [{ genre: "RPG", seconds: 10800 }],
            activity_buckets: [{ label: "01", seconds: 3600, journey_count: 1 }],
            era: { average_release_year: 2022 },
            available_periods: { years: ["2026"], months: ["2026-11"] },
          }),
          { status: 200 },
        ),
      ),
    );

    const recap = await getPlayerRecap("maria", "2026-11");
    expect(recap.periodKind).toBe("month");
    expect(recap.inProgress).toBe(true);
    expect(recap.totals.journeyCount).toBe(4);
    expect(recap.topGames[0].sharePercent).toBe(75);
    expect(recap.availablePeriods.months).toEqual(["2026-11"]);
  });

  it("maps global recap response", async () => {
    vi.stubGlobal(
      "fetch",
      vi.fn().mockResolvedValue(
        new Response(
          JSON.stringify({
            period: "2026",
            period_kind: "year",
            period_label: "2026",
            in_progress: true,
            totals: {
              journey_count: 50,
              total_seconds: 100000,
              unique_games: 12,
              active_players: 6,
            },
            top_games_by_hours: [
              {
                igdb_id: 1,
                name: "Balatro",
                genres: ["Indie"],
                total_seconds: 50000,
                journey_count: 20,
                player_count: 5,
              },
            ],
            top_games_by_players: [],
            genre_hours: [{ genre: "Indie", seconds: 50000 }],
            activity_buckets: [],
            available_periods: { years: ["2026"], months: ["2026-11"] },
          }),
          { status: 200 },
        ),
      ),
    );

    const global = await getGlobalRecap("2026");
    expect(global.totals.activePlayers).toBe(6);
    expect(global.topGamesByHours[0].playerCount).toBe(5);
  });

  it("builds player and global card image URLs with query params", () => {
    const pUrl = getPlayerRecapCardUrl("maria", "2026-11", {
      format: "story",
      theme: "ember",
    });
    expect(pUrl).toContain("/api/players/maria/recap/card.png");
    expect(pUrl).toContain("period=2026-11");
    expect(pUrl).toContain("format=story");
    expect(pUrl).toContain("theme=ember");

    const gUrl = getGlobalRecapCardUrl("2026", { format: "landscape", theme: "emerald" });
    expect(gUrl).toContain("/api/recap/global/card.png");
    expect(gUrl).toContain("period=2026");
    expect(gUrl).toContain("format=landscape");
    expect(gUrl).toContain("theme=emerald");
  });
});
