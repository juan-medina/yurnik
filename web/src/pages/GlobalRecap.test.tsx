// SPDX-FileCopyrightText: 2026 Juan Medina
// SPDX-License-Identifier: MIT
import { screen, waitFor } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { MemoryRouter, Route, Routes } from "react-router";
import { afterEach, describe, expect, it, vi } from "vitest";
import "@/i18n";
import { renderWithProviders } from "@/test/utils";
import GlobalRecap from "./GlobalRecap";

function makeGlobalPayload() {
  return {
    period: "2026",
    period_kind: "year",
    period_label: "2026",
    in_progress: true,
    totals: {
      journey_count: 150,
      total_seconds: 360000,
      unique_games: 28,
      active_players: 14,
    },
    top_games_by_hours: [
      {
        igdb_id: 119388,
        name: "Elden Ring",
        genres: ["RPG"],
        total_seconds: 180000,
        journey_count: 45,
        player_count: 8,
      },
    ],
    top_games_by_players: [
      {
        igdb_id: 222,
        name: "Balatro",
        genres: ["Indie"],
        total_seconds: 90000,
        journey_count: 30,
        player_count: 11,
      },
    ],
    genre_hours: [{ genre: "RPG", seconds: 180000 }],
    activity_buckets: [
      { label: "01", seconds: 18000, journey_count: 4 },
      { label: "11", seconds: 72000, journey_count: 20 },
    ],
    available_periods: { years: ["2026"], months: ["2026-11"] },
  };
}

function stubFetch(signedIn: boolean) {
  const fetchMock = vi.fn(async (input: RequestInfo | URL) => {
    const url = input.toString();
    if (url.includes("/api/me")) {
      if (!signedIn) return new Response("unauthorized", { status: 401 });
      return new Response(JSON.stringify({ id: "u1", handle: "maria", name: "Maria", color: "#7c3aed" }), {
        status: 200,
      });
    }
    if (url.includes("/api/recap/global")) {
      return new Response(JSON.stringify(makeGlobalPayload()), { status: 200 });
    }
    return new Response("not found", { status: 404 });
  });
  vi.stubGlobal("fetch", fetchMock);
  return fetchMock;
}

function renderGlobal(path = "/recap/2026") {
  return renderWithProviders(
    <MemoryRouter initialEntries={[path]}>
      <Routes>
        <Route path="/recap" element={<GlobalRecap />} />
        <Route path="/recap/:period" element={<GlobalRecap />} />
      </Routes>
    </MemoryRouter>,
  );
}

afterEach(() => vi.unstubAllGlobals());

describe("GlobalRecap", () => {
  it("renders community stats, games, and Discord CTA when logged out", async () => {
    stubFetch(false);
    renderGlobal();

    expect(await screen.findByText("100h")).toBeInTheDocument();
    expect(screen.getByText("14")).toBeInTheDocument();
    expect(screen.getAllByRole("link", { name: /Elden Ring/i })[0]).toHaveAttribute("href", "/game/119388");
    expect(screen.getByRole("link", { name: /Balatro/i })).toHaveAttribute("href", "/game/222");
    expect(screen.getByRole("button", { name: /Sign in with Discord/i })).toBeInTheDocument();
  });

  it("shows View your own Recap link when signed in and switches period", async () => {
    const user = userEvent.setup();
    const fetchMock = stubFetch(true);
    renderGlobal();

    const ownLink = await screen.findByRole("link", { name: /View your own Recap/i });
    expect(ownLink).toHaveAttribute("href", "/player/maria/recap/2026");

    const select = screen.getByRole("combobox");
    await user.selectOptions(select, "2026-11");

    await waitFor(() => {
      expect(fetchMock.mock.calls.some((c) => c[0].toString().includes("period=2026-11"))).toBe(true);
    });
  });
});
