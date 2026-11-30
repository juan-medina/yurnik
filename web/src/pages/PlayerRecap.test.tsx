// SPDX-FileCopyrightText: 2026 Juan Medina
// SPDX-License-Identifier: MIT
import { screen, waitFor } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { MemoryRouter, Route, Routes } from "react-router";
import { afterEach, describe, expect, it, vi } from "vitest";
import "@/i18n";
import { renderWithProviders } from "@/test/utils";
import PlayerRecap from "./PlayerRecap";

function makeRecapPayload(overrides: Record<string, unknown> = {}) {
  return {
    period: "2026-11",
    period_kind: "month",
    period_label: "Nov 2026",
    in_progress: true,
    player: { id: "u1", handle: "maria", name: "Maria Chen", color: "#7c3aed" },
    archetype: "devotee",
    totals: {
      journey_count: 10,
      total_seconds: 72000,
      unique_games: 3,
      active_days: 7,
      longest_streak_days: 4,
      backlog_tackled: 2,
    },
    top_games: [
      {
        igdb_id: 119388,
        name: "Elden Ring",
        genres: ["RPG", "Action"],
        total_seconds: 54000,
        journey_count: 7,
        longest_session_seconds: 14400,
        share_percent: 75,
      },
      {
        igdb_id: 222,
        name: "Balatro",
        genres: ["Indie"],
        total_seconds: 18000,
        journey_count: 3,
        longest_session_seconds: 7200,
        share_percent: 25,
      },
    ],
    genre_hours: [
      { genre: "RPG", seconds: 54000 },
      { genre: "Indie", seconds: 18000 },
    ],
    activity_buckets: [
      { label: "01", seconds: 3600, journey_count: 1 },
      { label: "02", seconds: 7200, journey_count: 2 },
    ],
    weekday_buckets: [
      { label: "0", seconds: 3600, journey_count: 1 },
      { label: "5", seconds: 14400, journey_count: 3 },
    ],
    longest_session: {
      journey_id: "j-long",
      igdb_id: 119388,
      game: "Elden Ring",
      duration_seconds: 14400,
      played_at: "2026-11-12",
    },
    first_journey: {
      journey_id: "j-first",
      igdb_id: 222,
      game: "Balatro",
      duration_seconds: 3600,
      played_at: "2026-11-01",
    },
    era: {
      average_release_year: 2023,
      oldest_game: { igdb_id: 119388, name: "Elden Ring", release_year: 2022 },
      newest_game: { igdb_id: 222, name: "Balatro", release_year: 2024 },
    },
    available_periods: { years: ["2026"], months: ["2026-11", "2026-10"] },
    ...overrides,
  };
}

function stubFetch({ signedIn = false, payload = makeRecapPayload() } = {}) {
  const fetchMock = vi.fn(async (input: RequestInfo | URL) => {
    const url = input.toString();
    if (url.includes("/api/me")) {
      if (!signedIn) return new Response("unauthorized", { status: 401 });
      return new Response(JSON.stringify({ id: "u1", handle: "maria", name: "Maria Chen", color: "#7c3aed" }), {
        status: 200,
      });
    }
    if (url.includes("/api/players/maria/recap")) {
      return new Response(JSON.stringify(payload), { status: 200 });
    }
    return new Response("not found", { status: 404 });
  });
  vi.stubGlobal("fetch", fetchMock);
  return fetchMock;
}

function renderPlayerRecap(initialPath = "/player/maria/recap/2026-11") {
  return renderWithProviders(
    <MemoryRouter initialEntries={[initialPath]}>
      <Routes>
        <Route path="/player/:handle/recap" element={<PlayerRecap />} />
        <Route path="/player/:handle/recap/:period" element={<PlayerRecap />} />
        <Route path="/recap/:period" element={<div>Community Route</div>} />
      </Routes>
    </MemoryRouter>,
  );
}

afterEach(() => vi.unstubAllGlobals());

describe("PlayerRecap", () => {
  it("loads directly into the Hook Card and full recap sections with visitor CTA when logged out", async () => {
    const user = userEvent.setup();
    stubFetch({ signedIn: false });
    renderPlayerRecap();

    expect(await screen.findByText("20h")).toBeInTheDocument();
    expect(screen.getAllByText("Devotee").length).toBeGreaterThan(0);
    expect(screen.getAllByRole("link", { name: /Elden Ring/i }).length).toBeGreaterThan(0);
    expect(screen.getByText("#1 Obsession")).toBeInTheDocument();
    expect(screen.getByText("Taste & Era")).toBeInTheDocument();
    expect(screen.getByText("Play rhythm & milestones")).toBeInTheDocument();
    expect(screen.getByText("Your Yurnik Signature")).toBeInTheDocument();
    expect(screen.getByText("Share your Recap")).toBeInTheDocument();
    expect(screen.getByRole("button", { name: /Sign in with Discord/i })).toBeInTheDocument();
    expect(screen.queryByRole("button", { name: /Play Story/i })).not.toBeInTheDocument();

    // Theme swatch updates preview card URL
    await user.click(screen.getByRole("button", { name: "Ember" }));
    const img = screen.getByRole("img", { name: /Share your Recap/i });
    expect(img.getAttribute("src")).toContain("theme=ember");
  });

  it("hides visitor CTA when signed in", async () => {
    stubFetch({ signedIn: true });
    renderPlayerRecap();

    expect(await screen.findByText("20h")).toBeInTheDocument();
    expect(screen.getByText("Share your Recap")).toBeInTheDocument();
    expect(screen.queryByRole("button", { name: /Sign in with Discord/i })).not.toBeInTheDocument();
  });

  it("navigates when period select changes", async () => {
    const user = userEvent.setup();
    const fetchMock = stubFetch({ signedIn: false });
    renderPlayerRecap();

    const select = await screen.findByRole("combobox");
    await user.selectOptions(select, "2026");

    await waitFor(() => {
      expect(fetchMock.mock.calls.some((c) => c[0].toString().includes("period=2026"))).toBe(true);
    });
  });

  it("renders empty state when journey_count is 0", async () => {
    stubFetch({
      signedIn: false,
      payload: makeRecapPayload({
        totals: {
          journey_count: 0,
          total_seconds: 0,
          unique_games: 0,
          active_days: 0,
          longest_streak_days: 0,
          backlog_tackled: 0,
        },
        top_games: [],
        genre_hours: [],
      }),
    });
    renderPlayerRecap();

    expect(await screen.findByText(/No journeys logged in/i)).toBeInTheDocument();
    expect(screen.getByRole("link", { name: "2026" })).toBeInTheDocument();
  });
});
