// SPDX-FileCopyrightText: 2026 Juan Medina
// SPDX-License-Identifier: MIT

import { botUserAgentRegex } from "./crawler-user-agents";

declare const HTMLRewriter: any;

interface Env {
  ASSETS: {
    fetch: (request: Request) => Promise<Response>;
  };
  VITE_API_URL?: string;
}

export default {
  async fetch(request: Request, env: Env, _ctx: any): Promise<Response> {
    const url = new URL(request.url);
    const userAgent = request.headers.get("user-agent") || "";
    const isBot = botUserAgentRegex.test(userAgent);

    const getAssetResponse = async () => {
      // SPA fallback serves index.html content directly for unmatched paths,
      // unlike an explicit /index.html request which Cloudflare 307-redirects to /
      return env.ASSETS.fetch(request);
    };

    if (url.pathname === "/sitemap.xml") {
      const apiUrl = env.VITE_API_URL || "https://api.yurnik.social";
      return fetch(`${apiUrl}/api/sitemap.xml`, request);
    }

    // 1. Journey Detail (/journey/:id)
    const journeyMatch = url.pathname.match(/^\/journey\/([^/]+)$/);
    if (journeyMatch && isBot) {
      const id = journeyMatch[1];
      const apiUrl = env.VITE_API_URL || "https://api.yurnik.social";
      try {
        const apiRes = await fetch(`${apiUrl}/api/journeys/${id}`);
        if (apiRes.ok) {
          const journey = await apiRes.json() as any;
          const title = `${journey.player.name} played ${journey.game}`;
          const description = journey.log || `A gaming journey of ${journey.game} on Yurnik.`;
          const imageUrl = journey.cover_url || `${url.origin}/logo.png`;

          const jsonLd = {
            "@context": "https://schema.org",
            "@type": "GamePlayMode",
            "name": title,
            "description": description,
            "url": url.href,
            "image": imageUrl
          };
          const ldString = `<script type="application/ld+json">${JSON.stringify(jsonLd)}</script>`;

          const assetRes = await getAssetResponse();
          return new HTMLRewriter()
            .on('head', { element(el: any) { el.append(ldString, { html: true }); } })
            .on('title', { element(el: any) { el.setInnerContent(title); } })
            .on('meta[name="description"]', { element(el: any) { el.setAttribute('content', description); } })
            .on('meta[property="og:title"]', { element(el: any) { el.setAttribute('content', title); } })
            .on('meta[name="twitter:title"]', { element(el: any) { el.setAttribute('content', title); } })
            .on('meta[property="og:description"]', { element(el: any) { el.setAttribute('content', description); } })
            .on('meta[name="twitter:description"]', { element(el: any) { el.setAttribute('content', description); } })
            .on('meta[property="og:image"]', { element(el: any) { el.setAttribute('content', imageUrl); } })
            .on('meta[name="twitter:image"]', { element(el: any) { el.setAttribute('content', imageUrl); } })
            .transform(assetRes);
        }
      } catch (e) {
        console.error("Worker journey fetch error:", e);
      }
    }

    // 2. Game Detail (/game/:igdbId)
    const gameMatch = url.pathname.match(/^\/game\/([^/]+)$/);
    if (gameMatch && isBot) {
      const igdbId = gameMatch[1];
      const apiUrl = env.VITE_API_URL || "https://api.yurnik.social";
      try {
        const apiRes = await fetch(`${apiUrl}/api/games/${igdbId}`);
        if (apiRes.ok) {
          const game = await apiRes.json() as any;
          const title = `${game.name} on Yurnik`;
          const description = game.summary || `Browse game activity and players on Yurnik.`;
          const imageUrl = game.cover_url || `${url.origin}/logo.png`;

          const jsonLd = {
            "@context": "https://schema.org",
            "@type": "VideoGame",
            "name": game.name,
            "description": description,
            "url": url.href,
            "image": imageUrl
          };
          const ldString = `<script type="application/ld+json">${JSON.stringify(jsonLd)}</script>`;

          const assetRes = await getAssetResponse();
          return new HTMLRewriter()
            .on('head', { element(el: any) { el.append(ldString, { html: true }); } })
            .on('title', { element(el: any) { el.setInnerContent(title); } })
            .on('meta[name="description"]', { element(el: any) { el.setAttribute('content', description); } })
            .on('meta[property="og:title"]', { element(el: any) { el.setAttribute('content', title); } })
            .on('meta[name="twitter:title"]', { element(el: any) { el.setAttribute('content', title); } })
            .on('meta[property="og:description"]', { element(el: any) { el.setAttribute('content', description); } })
            .on('meta[name="twitter:description"]', { element(el: any) { el.setAttribute('content', description); } })
            .on('meta[property="og:image"]', { element(el: any) { el.setAttribute('content', imageUrl); } })
            .on('meta[name="twitter:image"]', { element(el: any) { el.setAttribute('content', imageUrl); } })
            .transform(assetRes);
        }
      } catch (e) {
        console.error("Worker game fetch error:", e);
      }
    }

    // 3. Player Profile (/player/:handle)
    const playerMatch = url.pathname.match(/^\/player\/([^/]+)$/);
    if (playerMatch && isBot) {
      const handle = playerMatch[1];
      const apiUrl = env.VITE_API_URL || "https://api.yurnik.social";
      try {
        const apiRes = await fetch(`${apiUrl}/api/players/${handle}`);
        if (apiRes.ok) {
          const player = await apiRes.json() as any;
          const title = `${player.name} (@${player.handle}) on Yurnik`;
          const description = player.bio || `Check out ${player.name}'s gaming journeys on Yurnik.`;
          const imageUrl = player.avatar_url || `${url.origin}/logo.png`;

          const jsonLd = {
            "@context": "https://schema.org",
            "@type": "Person",
            "name": player.name,
            "alternateName": player.handle,
            "description": description,
            "url": url.href,
            "image": imageUrl
          };
          const ldString = `<script type="application/ld+json">${JSON.stringify(jsonLd)}</script>`;

          const assetRes = await getAssetResponse();
          return new HTMLRewriter()
            .on('head', { element(el: any) { el.append(ldString, { html: true }); } })
            .on('title', { element(el: any) { el.setInnerContent(title); } })
            .on('meta[name="description"]', { element(el: any) { el.setAttribute('content', description); } })
            .on('meta[property="og:title"]', { element(el: any) { el.setAttribute('content', title); } })
            .on('meta[name="twitter:title"]', { element(el: any) { el.setAttribute('content', title); } })
            .on('meta[property="og:description"]', { element(el: any) { el.setAttribute('content', description); } })
            .on('meta[name="twitter:description"]', { element(el: any) { el.setAttribute('content', description); } })
            .on('meta[property="og:image"]', { element(el: any) { el.setAttribute('content', imageUrl); } })
            .on('meta[name="twitter:image"]', { element(el: any) { el.setAttribute('content', imageUrl); } })
            .transform(assetRes);
        }
      } catch (e) {
        console.error("Worker player fetch error:", e);
      }
    }

    // 4. Player Recap (/player/:handle/recap or /player/:handle/recap/:period)
    const playerRecapMatch = url.pathname.match(/^\/player\/([^/]+)\/recap(?:\/([^/]+))?$/);
    if (playerRecapMatch && isBot) {
      const handle = playerRecapMatch[1];
      const period = playerRecapMatch[2];
      const apiUrl = env.VITE_API_URL || "https://api.yurnik.social";
      try {
        const query = period ? `?period=${encodeURIComponent(period)}` : "";
        const apiRes = await fetch(`${apiUrl}/api/players/${encodeURIComponent(handle)}/recap${query}`);
        if (apiRes.ok) {
          const recap = await apiRes.json() as any;
          const title = `${recap.player.name}'s ${recap.period_label} Gaming Recap — Yurnik`;
          const hours = formatRecapDuration(recap.totals?.total_seconds || 0);
          const topGame = recap.top_games?.[0]?.name ? ` · #1 ${recap.top_games[0].name}` : "";
          const topGenre = recap.genre_hours?.[0]?.genre ? ` · Top genre: ${recap.genre_hours[0].genre}` : "";
          const description = recap.totals?.journey_count > 0
            ? `${hours} across ${recap.totals.unique_games} games${topGame}${topGenre}. Track all your games on Yurnik.`
            : `Check out ${recap.player.name}'s ${recap.period_label} gaming recap on Yurnik.`;
          const imageUrl = `${apiUrl}/api/players/${encodeURIComponent(handle)}/recap/card.png?period=${encodeURIComponent(recap.period)}&format=landscape`;
          const jsonLd = {
            "@context": "https://schema.org",
            "@type": "WebPage",
            "name": title,
            "description": description,
            "url": url.href,
            "image": imageUrl,
          };
          const extraHead =
            `<meta property="og:image:width" content="1200" />` +
            `<meta property="og:image:height" content="630" />` +
            `<script type="application/ld+json">${JSON.stringify(jsonLd)}</script>`;

          const assetRes = await getAssetResponse();
          return new HTMLRewriter()
            .on('head', { element(el: any) { el.append(extraHead, { html: true }); } })
            .on('title', { element(el: any) { el.setInnerContent(title); } })
            .on('meta[name="description"]', { element(el: any) { el.setAttribute('content', description); } })
            .on('meta[property="og:title"]', { element(el: any) { el.setAttribute('content', title); } })
            .on('meta[name="twitter:title"]', { element(el: any) { el.setAttribute('content', title); } })
            .on('meta[property="og:description"]', { element(el: any) { el.setAttribute('content', description); } })
            .on('meta[name="twitter:description"]', { element(el: any) { el.setAttribute('content', description); } })
            .on('meta[property="og:image"]', { element(el: any) { el.setAttribute('content', imageUrl); } })
            .on('meta[name="twitter:image"]', { element(el: any) { el.setAttribute('content', imageUrl); } })
            .transform(assetRes);
        }
      } catch (e) {
        console.error("Worker player recap fetch error:", e);
      }
    }

    // 5. Global Community Recap (/recap or /recap/:period)
    const globalRecapMatch = url.pathname.match(/^\/recap(?:\/([^/]+))?$/);
    if (globalRecapMatch && isBot) {
      const period = globalRecapMatch[1];
      const apiUrl = env.VITE_API_URL || "https://api.yurnik.social";
      try {
        const query = period ? `?period=${encodeURIComponent(period)}` : "";
        const apiRes = await fetch(`${apiUrl}/api/recap/global${query}`);
        if (apiRes.ok) {
          const recap = await apiRes.json() as any;
          const title = `Yurnik Community Recap · ${recap.period_label}`;
          const hours = formatRecapDuration(recap.totals?.total_seconds || 0);
          const topGame = recap.top_games_by_hours?.[0]?.name ? ` · #1 ${recap.top_games_by_hours[0].name}` : "";
          const description = recap.totals?.journey_count > 0
            ? `${hours} played across ${recap.totals.unique_games} games by ${recap.totals.active_players} players${topGame}.`
            : `Explore the ${recap.period_label} gaming recap from the Yurnik community.`;
          const imageUrl = `${apiUrl}/api/recap/global/card.png?period=${encodeURIComponent(recap.period)}&format=landscape`;
          const jsonLd = {
            "@context": "https://schema.org",
            "@type": "WebPage",
            "name": title,
            "description": description,
            "url": url.href,
            "image": imageUrl,
          };
          const extraHead =
            `<meta property="og:image:width" content="1200" />` +
            `<meta property="og:image:height" content="630" />` +
            `<script type="application/ld+json">${JSON.stringify(jsonLd)}</script>`;

          const assetRes = await getAssetResponse();
          return new HTMLRewriter()
            .on('head', { element(el: any) { el.append(extraHead, { html: true }); } })
            .on('title', { element(el: any) { el.setInnerContent(title); } })
            .on('meta[name="description"]', { element(el: any) { el.setAttribute('content', description); } })
            .on('meta[property="og:title"]', { element(el: any) { el.setAttribute('content', title); } })
            .on('meta[name="twitter:title"]', { element(el: any) { el.setAttribute('content', title); } })
            .on('meta[property="og:description"]', { element(el: any) { el.setAttribute('content', description); } })
            .on('meta[name="twitter:description"]', { element(el: any) { el.setAttribute('content', description); } })
            .on('meta[property="og:image"]', { element(el: any) { el.setAttribute('content', imageUrl); } })
            .on('meta[name="twitter:image"]', { element(el: any) { el.setAttribute('content', imageUrl); } })
            .transform(assetRes);
        }
      } catch (e) {
        console.error("Worker global recap fetch error:", e);
      }
    }

    // Default: serve static asset
    return env.ASSETS.fetch(request);
  }
};

function formatRecapDuration(seconds: number): string {
  const h = Math.floor(seconds / 3600);
  const m = Math.floor((seconds % 3600) / 60);
  if (h > 0 && m > 0) return `${h}h ${m}m`;
  if (h > 0) return `${h}h`;
  return `${m}m`;
}
