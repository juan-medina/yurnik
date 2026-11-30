// SPDX-FileCopyrightText: 2026 Juan Medina
// SPDX-License-Identifier: MIT
import { Link, useNavigate, useParams } from "react-router";
import { useQuery } from "@tanstack/react-query";
import { useTranslation } from "react-i18next";
import { Download, Globe, Sparkles } from "lucide-react";
import RecapPeriodSelect, { formatRecapPeriodOption } from "@/components/RecapPeriodSelect";
import RecapShareStudio from "@/components/RecapShareStudio";
import {
  RecapActivityBars,
  RecapCopyLinkButton,
  RecapCoverTrio,
  RecapGenreBars,
  RecapVisitorCta,
  formatRecapDuration,
} from "@/components/RecapCharts";
import { usePageTitle } from "@/hooks/usePageTitle";
import { getCurrentPlayer } from "@/services/auth";
import { getGlobalRecap, getGlobalRecapCardUrl } from "@/services/recap";
import type { RecapCardFormat, RecapTheme } from "@/models/recap";

export default function GlobalRecap() {
  const { t, i18n } = useTranslation();
  const { period } = useParams<{ period?: string }>();
  const navigate = useNavigate();

  const { data: currentPlayer } = useQuery({
    queryKey: ["auth", "me"],
    queryFn: getCurrentPlayer,
    retry: false,
  });

  const { data: recap, isLoading, isError } = useQuery({
    queryKey: ["global-recap", period ?? "latest"],
    queryFn: () => getGlobalRecap(period),
    retry: false,
  });

  const formattedPeriod = recap ? formatRecapPeriodOption(recap.period, i18n.language) : "";
  usePageTitle(recap ? t("recap_community_heading", { period: formattedPeriod }) : t("recap_community_title"));

  if (isLoading) return null;

  if (isError || !recap) {
    return (
      <div className="mx-auto max-w-2xl py-16 text-center text-muted-foreground">
        {t("recap_not_found")}
      </div>
    );
  }

  const shareUrl = `${window.location.origin}/recap/${recap.period}`;
  const cardUrlFn = (format: RecapCardFormat, theme: RecapTheme) =>
    getGlobalRecapCardUrl(recap.period, { format, theme });

  const stats = [
    { label: t("recap_stat_hours"), value: formatRecapDuration(recap.totals.totalSeconds) },
    { label: t("recap_stat_journeys"), value: String(recap.totals.journeyCount) },
    { label: t("recap_stat_games"), value: String(recap.totals.uniqueGames) },
    { label: t("recap_stat_active_players"), value: String(recap.totals.activePlayers) },
  ];

  const maxHours = recap.topGamesByHours[0]?.totalSeconds || 1;

  return (
    <div className="mx-auto max-w-4xl space-y-6 pb-12">
      {/* Header */}
      <header className="flex flex-wrap items-center justify-between gap-3 rounded-xl border border-border bg-card p-4">
        <div className="flex items-center gap-3">
          <div className="flex h-10 w-10 items-center justify-center rounded-full bg-primary/15 text-primary">
            <Globe size={20} />
          </div>
          <div>
            <div className="flex items-center gap-2">
              <h1 className="text-lg font-bold text-foreground">
                {t("recap_community_heading", { period: formattedPeriod })}
              </h1>
              {recap.inProgress && (
                <span className="rounded-full bg-primary/15 px-2 py-0.5 text-[11px] font-semibold text-primary">
                  {t("recap_in_progress")}
                </span>
              )}
            </div>
            <p className="text-xs text-muted-foreground">{t("recap_hero_subtitle_global")}</p>
          </div>
        </div>

        <div className="flex flex-wrap items-center gap-2">
          <RecapPeriodSelect
            period={recap.period}
            availablePeriods={recap.availablePeriods}
            onChange={(next) => navigate(`/recap/${next}`)}
          />
          {currentPlayer && (
            <Link
              to={`/player/${currentPlayer.handle}/recap/${recap.period}`}
              className="rounded-md bg-primary px-3 py-1.5 text-xs font-semibold text-primary-foreground transition-colors hover:bg-primary/90"
            >
              {t("recap_view_yours")}
            </Link>
          )}
        </div>
      </header>

      {recap.totals.journeyCount === 0 ? (
        <section className="rounded-xl border border-border bg-card p-8 text-center space-y-3">
          <h2 className="text-lg font-bold text-foreground">
            {t("recap_empty_title", { period: formattedPeriod })}
          </h2>
          <p className="text-sm text-muted-foreground">{t("recap_empty_body")}</p>
        </section>
      ) : (
        <>
          {/* Community Hook Card mirroring the shareable PNG */}
          <section className="relative overflow-hidden rounded-2xl border border-primary/30 bg-gradient-to-br from-primary/15 via-card to-orange-500/10 p-6 shadow-xl space-y-5">
            <div className="flex items-center gap-2 text-xs font-bold uppercase tracking-widest text-primary">
              <Sparkles size={14} />
              <span>{t("recap_community_title")} · {formattedPeriod}</span>
            </div>

            <div className="grid grid-cols-2 gap-3 sm:grid-cols-4">
              {stats.map((st) => (
                <div key={st.label} className="rounded-xl border border-border/80 bg-card/85 px-4 py-3">
                  <p className="text-2xl font-extrabold text-foreground">{st.value}</p>
                  <p className="text-[11px] font-semibold uppercase tracking-wider text-muted-foreground">{st.label}</p>
                </div>
              ))}
            </div>

            <div className="grid grid-cols-1 gap-5 lg:grid-cols-12">
              <div className="rounded-xl border border-border/80 bg-card/85 p-4 space-y-4 lg:col-span-7">
                <p className="text-xs font-semibold uppercase tracking-wider text-muted-foreground">
                  {t("recap_global_by_hours")}
                </p>
                <RecapCoverTrio games={recap.topGamesByHours} />
                <div className="space-y-2 pt-1">
                  {recap.topGamesByHours.slice(0, 4).map((g, idx) => (
                    <Link
                      key={g.igdbId}
                      to={`/game/${g.igdbId}`}
                      className="flex items-center justify-between gap-3 rounded-md px-2 py-1 text-sm transition-colors hover:bg-accent/60"
                    >
                      <span className="truncate font-medium text-foreground">
                        <span className="mr-2 font-bold text-primary">{idx + 1}.</span>
                        {g.name}
                      </span>
                      <span className="shrink-0 text-xs font-semibold text-muted-foreground">
                        {formatRecapDuration(g.totalSeconds)} · {t("recap_players_count", { count: g.playerCount })}
                      </span>
                    </Link>
                  ))}
                </div>
              </div>

              <div className="rounded-xl border border-border/80 bg-card/85 p-4 space-y-3 lg:col-span-5">
                <p className="text-xs font-semibold uppercase tracking-wider text-muted-foreground">
                  {t("recap_genres_title")}
                </p>
                {recap.genreHours.length > 0 && <RecapGenreBars genres={recap.genreHours.slice(0, 5)} />}
              </div>
            </div>

            <div className="flex flex-wrap items-center gap-2 pt-1">
              <RecapCopyLinkButton url={shareUrl} />
              <a
                href="#share-studio"
                className="inline-flex items-center gap-1.5 rounded-md border border-border bg-background/80 px-3 py-1.5 text-xs font-medium text-foreground transition-colors hover:bg-accent"
              >
                <Download size={13} />
                {t("recap_jump_share")}
              </a>
            </div>
          </section>

          {/* Most Played by Hours (Full Top 10) */}
          <section className="rounded-xl border border-border bg-card p-6 space-y-4">
            <h2 className="text-sm font-semibold uppercase tracking-wider text-muted-foreground">
              {t("recap_global_by_hours")}
            </h2>
            <div className="space-y-3">
              {recap.topGamesByHours.map((g, idx) => (
                <Link
                  key={g.igdbId}
                  to={`/game/${g.igdbId}`}
                  className="flex items-center gap-4 rounded-lg border border-border/60 bg-background/50 p-3 transition-colors hover:border-primary/50 hover:bg-accent/40"
                >
                  <span className="w-6 text-center text-sm font-extrabold text-primary">#{idx + 1}</span>
                  {g.coverUrl ? (
                    <img src={g.coverUrl} alt={g.name} className="h-12 w-9 shrink-0 rounded object-cover" />
                  ) : (
                    <div className="flex h-12 w-9 shrink-0 items-center justify-center rounded bg-muted text-[10px] text-muted-foreground">
                      {g.name.slice(0, 2)}
                    </div>
                  )}
                  <div className="min-w-0 flex-1 space-y-1">
                    <div className="flex items-baseline justify-between gap-2">
                      <p className="truncate text-sm font-semibold text-foreground">{g.name}</p>
                      <span className="shrink-0 text-sm font-bold text-foreground">
                        {formatRecapDuration(g.totalSeconds)}
                      </span>
                    </div>
                    <div className="h-1.5 overflow-hidden rounded-full bg-muted">
                      <div
                        className="h-full rounded-full bg-primary"
                        style={{ width: `${Math.max(6, (g.totalSeconds / maxHours) * 100)}%` }}
                      />
                    </div>
                    <p className="text-xs text-muted-foreground">
                      {t("recap_players_count", { count: g.playerCount })} · {t("recap_sessions_count", { count: g.journeyCount })}
                    </p>
                  </div>
                </Link>
              ))}
            </div>
          </section>

          {/* Most Popular by Players + Genres */}
          <div className="grid grid-cols-1 gap-6 md:grid-cols-2">
            {recap.topGamesByPlayers.length > 0 && (
              <section className="rounded-xl border border-border bg-card p-6 space-y-3">
                <h2 className="text-sm font-semibold uppercase tracking-wider text-muted-foreground">
                  {t("recap_global_by_players")}
                </h2>
                <div className="space-y-2.5">
                  {recap.topGamesByPlayers.map((g, idx) => (
                    <Link
                      key={g.igdbId}
                      to={`/game/${g.igdbId}`}
                      className="flex items-center justify-between gap-2 rounded-md border border-border/50 px-3 py-2 text-sm hover:border-primary/50 hover:bg-accent/40"
                    >
                      <span className="truncate font-medium text-foreground">
                        <span className="mr-2 font-bold text-primary">#{idx + 1}</span>
                        {g.name}
                      </span>
                      <span className="shrink-0 text-xs text-muted-foreground">
                        {t("recap_players_count", { count: g.playerCount })}
                      </span>
                    </Link>
                  ))}
                </div>
              </section>
            )}

            {recap.genreHours.length > 0 && (
              <section className="rounded-xl border border-border bg-card p-6 space-y-3">
                <h2 className="text-sm font-semibold uppercase tracking-wider text-muted-foreground">
                  {t("recap_genres_title")}
                </h2>
                <RecapGenreBars genres={recap.genreHours} />
              </section>
            )}
          </div>

          {/* Activity Rhythm */}
          {recap.activityBuckets.length > 0 && (
            <section className="rounded-xl border border-border bg-card p-6 space-y-3">
              <h2 className="text-sm font-semibold uppercase tracking-wider text-muted-foreground">
                {recap.periodKind === "year" ? t("recap_rhythm_by_month") : t("recap_rhythm_by_day")}
              </h2>
              <RecapActivityBars buckets={recap.activityBuckets} kind="activity" periodKind={recap.periodKind} />
            </section>
          )}

          {/* Share Studio */}
          <div id="share-studio">
            <RecapShareStudio
              cardUrl={cardUrlFn}
              shareUrl={shareUrl}
              filenamePrefix={`yurnik-community-recap-${recap.period}`}
            />
          </div>
        </>
      )}

      {!currentPlayer && <RecapVisitorCta />}
    </div>
  );
}
