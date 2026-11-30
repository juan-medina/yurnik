// SPDX-FileCopyrightText: 2026 Juan Medina
// SPDX-License-Identifier: MIT
import { Link, useNavigate, useParams } from "react-router";
import { useQuery } from "@tanstack/react-query";
import { useTranslation } from "react-i18next";
import {
  Award,
  Download,
  Flame,
  Gamepad2,
  Globe,
  History,
  Sparkles,
} from "lucide-react";
import PlayerAvatar from "@/components/PlayerAvatar";
import RecapPeriodSelect, { formatRecapPeriodOption } from "@/components/RecapPeriodSelect";
import RecapShareStudio from "@/components/RecapShareStudio";
import {
  RecapActivityBars,
  RecapCopyLinkButton,
  RecapCoverTrio,
  RecapGenreBars,
  RecapVisitorCta,
  formatBucketLabel,
  formatRecapDuration,
} from "@/components/RecapCharts";
import { usePageTitle } from "@/hooks/usePageTitle";
import { getCurrentPlayer } from "@/services/auth";
import { getPlayerRecap, getPlayerRecapCardUrl } from "@/services/recap";
import type { PlayerRecap as PlayerRecapModel, RecapCardFormat, RecapTheme } from "@/models/recap";

export default function PlayerRecap() {
  const { t, i18n } = useTranslation();
  const { handle, period } = useParams<{ handle: string; period?: string }>();
  const navigate = useNavigate();

  const { data: currentPlayer } = useQuery({
    queryKey: ["auth", "me"],
    queryFn: getCurrentPlayer,
    retry: false,
  });

  const { data: recap, isLoading, isError } = useQuery({
    queryKey: ["player-recap", handle, period ?? "latest"],
    queryFn: () => getPlayerRecap(handle!, period),
    enabled: !!handle,
    retry: false,
  });

  const formattedPeriod = recap ? formatRecapPeriodOption(recap.period, i18n.language) : "";
  usePageTitle(recap ? t("recap_player_heading", { name: recap.player.name, period: formattedPeriod }) : t("recap_title"));

  if (isLoading) return null;

  if (isError || !recap) {
    return (
      <div className="mx-auto max-w-2xl py-16 text-center space-y-4">
        <p className="text-muted-foreground">{t("recap_not_found")}</p>
        <Link to="/recap" className="inline-flex items-center gap-2 rounded-md border border-border px-4 py-2 text-sm hover:bg-accent">
          <Globe size={15} />
          {t("recap_view_community")}
        </Link>
      </div>
    );
  }

  const shareUrl = `${window.location.origin}/player/${recap.player.handle}/recap/${recap.period}`;
  const cardUrlFn = (format: RecapCardFormat, theme: RecapTheme) =>
    getPlayerRecapCardUrl(recap.player.handle, recap.period, { format, theme });

  const busiestBucket = recap.activityBuckets.reduce(
    (best, cur) => (cur.seconds > best.seconds ? cur : best),
    recap.activityBuckets[0] ?? { label: "", seconds: 0, journeyCount: 0 },
  );

  return (
    <div className="mx-auto max-w-4xl space-y-6 pb-12">
      {/* Top Bar */}
      <header className="flex flex-wrap items-center justify-between gap-3 rounded-xl border border-border bg-card p-4">
        <div className="flex items-center gap-3 min-w-0">
          <Link to={`/player/${recap.player.handle}`} className="shrink-0">
            <PlayerAvatar player={recap.player} className="h-11 w-11 text-base" />
          </Link>
          <div className="min-w-0">
            <div className="flex items-center gap-2">
              <h1 className="truncate text-lg font-bold text-foreground">
                {t("recap_player_heading", { name: recap.player.name, period: formattedPeriod })}
              </h1>
              {recap.inProgress && (
                <span className="shrink-0 rounded-full bg-primary/15 px-2 py-0.5 text-[11px] font-semibold text-primary">
                  {t("recap_in_progress")}
                </span>
              )}
            </div>
            <Link
              to={`/player/${recap.player.handle}`}
              className="text-xs text-muted-foreground hover:underline"
            >
              @{recap.player.handle} · {t("recap_view_profile")}
            </Link>
          </div>
        </div>

        <div className="flex flex-wrap items-center gap-2">
          <RecapPeriodSelect
            period={recap.period}
            availablePeriods={recap.availablePeriods}
            onChange={(next) => navigate(`/player/${recap.player.handle}/recap/${next}`)}
          />

          <Link
            to={`/recap/${recap.period}`}
            className="inline-flex items-center gap-1.5 rounded-md border border-border px-3 py-1.5 text-xs font-medium text-muted-foreground transition-colors hover:bg-accent hover:text-foreground"
          >
            <Globe size={14} />
            {t("recap_view_community")}
          </Link>
        </div>
      </header>

      {/* Empty State */}
      {recap.totals.journeyCount === 0 ? (
        <div className="space-y-6">
          <section className="rounded-xl border border-border bg-card p-8 text-center space-y-4">
            <Gamepad2 size={36} className="mx-auto text-primary/70" />
            <h2 className="text-xl font-bold text-foreground">
              {t("recap_empty_title", { period: formattedPeriod })}
            </h2>
            <p className="mx-auto max-w-md text-sm text-muted-foreground">{t("recap_empty_body")}</p>
            {(recap.availablePeriods.years.length > 0 || recap.availablePeriods.months.length > 0) && (
              <div className="flex flex-wrap justify-center gap-2 pt-2">
                {recap.availablePeriods.years.map((y) => (
                  <Link
                    key={y}
                    to={`/player/${recap.player.handle}/recap/${y}`}
                    className="rounded-full border border-border bg-background px-3 py-1 text-xs font-medium hover:border-primary hover:text-primary"
                  >
                    {y}
                  </Link>
                ))}
                {recap.availablePeriods.months.slice(0, 6).map((m) => (
                  <Link
                    key={m}
                    to={`/player/${recap.player.handle}/recap/${m}`}
                    className="rounded-full border border-border bg-background px-3 py-1 text-xs font-medium hover:border-primary hover:text-primary"
                  >
                    {formatRecapPeriodOption(m, i18n.language)}
                  </Link>
                ))}
              </div>
            )}
          </section>
          {!currentPlayer && <RecapVisitorCta />}
        </div>
      ) : (
        <div className="space-y-6">
          <PlayerHookCard
            recap={recap}
            formattedPeriod={formattedPeriod}
            shareUrl={shareUrl}
          />

          <TopObsessionSection recap={recap} formattedPeriod={formattedPeriod} />

          {recap.topGames.length > 3 && <TopGamesSection recap={recap} />}

          <TasteEraSection recap={recap} />

          <RhythmSection
            recap={recap}
            busiestLabel={
              busiestBucket.seconds > 0
                ? formatBucketLabel(busiestBucket.label, "activity", recap.periodKind, i18n.language)
                : undefined
            }
            busiestSeconds={busiestBucket.seconds}
          />

          <SignatureSection recap={recap} />

          <div id="share-studio">
            <RecapShareStudio
              cardUrl={cardUrlFn}
              shareUrl={shareUrl}
              filenamePrefix={`yurnik-recap-${recap.player.handle}-${recap.period}`}
            />
          </div>

          {!currentPlayer && <RecapVisitorCta />}
        </div>
      )}
    </div>
  );
}

function PlayerHookCard({
  recap,
  formattedPeriod,
  shareUrl,
}: {
  recap: PlayerRecapModel;
  formattedPeriod: string;
  shareUrl: string;
}) {
  const { t } = useTranslation();
  const stats = [
    { label: t("recap_stat_hours"), value: formatRecapDuration(recap.totals.totalSeconds) },
    { label: t("recap_stat_journeys"), value: String(recap.totals.journeyCount) },
    { label: t("recap_stat_games"), value: String(recap.totals.uniqueGames) },
    { label: t("recap_stat_active_days"), value: String(recap.totals.activeDays) },
  ];

  return (
    <section className="relative overflow-hidden rounded-2xl border border-primary/30 bg-gradient-to-br from-primary/15 via-card to-orange-500/10 p-6 shadow-xl space-y-5">
      <div className="flex flex-wrap items-center justify-between gap-3">
        <div className="flex items-center gap-2 text-xs font-bold uppercase tracking-widest text-primary">
          <Sparkles size={14} />
          <span>{t("recap_title")} · {formattedPeriod}</span>
        </div>
        <span className="inline-flex items-center gap-1.5 rounded-full border border-primary/40 bg-primary/15 px-3 py-1 text-xs font-bold uppercase tracking-wide text-primary">
          <Award size={13} />
          {t(`recap_archetype_${recap.archetype}_title`)}
        </span>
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
            {t("recap_top_games_title")}
          </p>
          <RecapCoverTrio games={recap.topGames} />
          <div className="space-y-2 pt-1">
            {recap.topGames.slice(0, 4).map((g, idx) => (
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
                  {formatRecapDuration(g.totalSeconds)} · {g.sharePercent}%
                </span>
              </Link>
            ))}
          </div>
        </div>

        <div className="flex flex-col justify-between rounded-xl border border-border/80 bg-card/85 p-4 space-y-4 lg:col-span-5">
          <div className="space-y-3">
            <p className="text-xs font-semibold uppercase tracking-wider text-muted-foreground">
              {t("recap_genres_title")}
            </p>
            {recap.genreHours.length > 0 && <RecapGenreBars genres={recap.genreHours.slice(0, 5)} />}
          </div>

          <div className="flex flex-wrap gap-2 border-t border-border/70 pt-3 text-xs text-muted-foreground">
            <span className="inline-flex items-center gap-1 rounded-md bg-background/70 px-2.5 py-1">
              <Flame size={12} className="text-orange-400" />
              {t("recap_stat_streak")}: <strong className="text-foreground">{t("recap_days_count", { count: recap.totals.longestStreakDays })}</strong>
            </span>
            {recap.totals.backlogTackled > 0 && (
              <span className="rounded-md bg-background/70 px-2.5 py-1">
                {t("recap_stat_backlog")}: <strong className="text-foreground">{recap.totals.backlogTackled}</strong>
              </span>
            )}
            {recap.era.averageReleaseYear && (
              <span className="rounded-md bg-background/70 px-2.5 py-1">
                {t("recap_era_avg")}: <strong className="text-foreground">{recap.era.averageReleaseYear}</strong>
              </span>
            )}
          </div>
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
  );
}

function TopObsessionSection({ recap, formattedPeriod }: { recap: PlayerRecapModel; formattedPeriod: string }) {
  const { t } = useTranslation();
  const top = recap.topGames[0];
  if (!top) return null;

  return (
    <section className="rounded-xl border border-border bg-card p-6 sm:p-8 space-y-5">
      <p className="text-xs font-semibold uppercase tracking-widest text-primary">{t("recap_top_obsession")}</p>
      <div className="flex flex-col sm:flex-row items-center gap-6">
        <Link to={`/game/${top.igdbId}`} className="relative shrink-0 group">
          <div className="absolute -inset-2 rounded-xl bg-primary/25 blur-xl" />
          {top.coverUrl ? (
            <img
              src={top.coverUrl}
              alt={top.name}
              className="relative h-52 w-40 rounded-lg object-cover shadow-xl transition-transform group-hover:scale-[1.02]"
            />
          ) : (
            <div className="relative flex h-52 w-40 items-center justify-center rounded-lg bg-muted p-3 text-center text-sm font-medium">
              {top.name}
            </div>
          )}
        </Link>
        <div className="flex-1 space-y-3 text-center sm:text-left">
          <Link to={`/game/${top.igdbId}`} className="text-2xl sm:text-3xl font-extrabold text-foreground hover:underline">
            {top.name}
          </Link>
          <p className="text-sm text-muted-foreground">
            {t("recap_top_obsession_sub", { share: top.sharePercent, period: formattedPeriod })}
          </p>
          <div className="flex flex-wrap justify-center sm:justify-start gap-2 pt-1">
            <span className="rounded-md bg-primary/15 px-3 py-1.5 text-sm font-bold text-primary">
              {formatRecapDuration(top.totalSeconds)}
            </span>
            <span className="rounded-md border border-border px-3 py-1.5 text-sm text-muted-foreground">
              {t("recap_sessions_count", { count: top.journeyCount })}
            </span>
          </div>
          {recap.longestSession && (
            <div className="pt-2 text-xs text-muted-foreground">
              {t("recap_longest_session")}:{" "}
              <Link to={`/game/${recap.longestSession.igdbId}`} className="font-medium text-foreground hover:underline">
                {recap.longestSession.game} ({formatRecapDuration(recap.longestSession.durationSeconds)})
              </Link>
            </div>
          )}
        </div>
      </div>
    </section>
  );
}

function TopGamesSection({ recap }: { recap: PlayerRecapModel }) {
  const { t } = useTranslation();
  const maxSecs = recap.topGames[0]?.totalSeconds || 1;

  return (
    <section className="rounded-xl border border-border bg-card p-6 space-y-4">
      <h2 className="text-base font-semibold uppercase tracking-wider text-muted-foreground">
        {t("recap_top_games_title")}
      </h2>
      <div className="space-y-3">
        {recap.topGames.map((g, idx) => (
          <Link
            key={g.igdbId}
            to={`/game/${g.igdbId}`}
            className="flex items-center gap-4 rounded-lg border border-border/60 bg-background/50 p-3 transition-colors hover:border-primary/50 hover:bg-accent/40"
          >
            <span className="w-6 text-center text-base font-extrabold text-primary">#{idx + 1}</span>
            {g.coverUrl ? (
              <img src={g.coverUrl} alt={g.name} className="h-14 w-11 shrink-0 rounded object-cover" />
            ) : (
              <div className="flex h-14 w-11 shrink-0 items-center justify-center rounded bg-muted text-[10px] text-muted-foreground">
                {g.name.slice(0, 2)}
              </div>
            )}
            <div className="min-w-0 flex-1 space-y-1.5">
              <div className="flex items-baseline justify-between gap-2">
                <p className="truncate font-semibold text-foreground">{g.name}</p>
                <span className="shrink-0 text-sm font-bold text-foreground">
                  {formatRecapDuration(g.totalSeconds)}
                </span>
              </div>
              <div className="h-1.5 overflow-hidden rounded-full bg-muted">
                <div
                  className="h-full rounded-full bg-primary"
                  style={{ width: `${Math.max(6, (g.totalSeconds / maxSecs) * 100)}%` }}
                />
              </div>
              <p className="text-xs text-muted-foreground">
                {t("recap_sessions_count", { count: g.journeyCount })} · {g.sharePercent}%
              </p>
            </div>
          </Link>
        ))}
      </div>
    </section>
  );
}

function TasteEraSection({ recap }: { recap: PlayerRecapModel }) {
  const { t } = useTranslation();
  const { era, genreHours } = recap;
  const showOldNew =
    era.oldestGame && era.newestGame && era.oldestGame.igdbId !== era.newestGame.igdbId;

  return (
    <section className="rounded-xl border border-border bg-card p-6 space-y-6">
      <h2 className="text-base font-semibold uppercase tracking-wider text-muted-foreground">
        {t("recap_taste_era_title")}
      </h2>

      {genreHours.length > 0 && (
        <div className="space-y-3">
          <h3 className="text-sm font-semibold text-foreground">{t("recap_genres_title")}</h3>
          <RecapGenreBars genres={genreHours} />
        </div>
      )}

      {(era.averageReleaseYear || showOldNew) && (
        <div className="grid grid-cols-1 gap-3 sm:grid-cols-3 pt-2 border-t border-border">
          {era.averageReleaseYear && (
            <div className="rounded-lg border border-border bg-background/50 p-3">
              <p className="flex items-center gap-1.5 text-xs text-muted-foreground">
                <History size={13} />
                {t("recap_era_avg")}
              </p>
              <p className="mt-1 text-xl font-bold text-foreground">{era.averageReleaseYear}</p>
            </div>
          )}
          {showOldNew && era.oldestGame && (
            <Link to={`/game/${era.oldestGame.igdbId}`} className="rounded-lg border border-border bg-background/50 p-3 hover:border-primary/50">
              <p className="text-xs text-muted-foreground">{t("recap_era_oldest")}</p>
              <p className="mt-1 truncate text-sm font-semibold text-foreground">{era.oldestGame.name}</p>
              <p className="text-xs text-primary">{era.oldestGame.releaseYear}</p>
            </Link>
          )}
          {showOldNew && era.newestGame && (
            <Link to={`/game/${era.newestGame.igdbId}`} className="rounded-lg border border-border bg-background/50 p-3 hover:border-primary/50">
              <p className="text-xs text-muted-foreground">{t("recap_era_newest")}</p>
              <p className="mt-1 truncate text-sm font-semibold text-foreground">{era.newestGame.name}</p>
              <p className="text-xs text-primary">{era.newestGame.releaseYear}</p>
            </Link>
          )}
        </div>
      )}
    </section>
  );
}

function RhythmSection({
  recap,
  busiestLabel,
  busiestSeconds,
}: {
  recap: PlayerRecapModel;
  busiestLabel?: string;
  busiestSeconds: number;
}) {
  const { t } = useTranslation();

  return (
    <section className="rounded-xl border border-border bg-card p-6 space-y-5">
      <h2 className="text-base font-semibold uppercase tracking-wider text-muted-foreground">
        {t("recap_rhythm_title")}
      </h2>

      <div className="space-y-2">
        <p className="text-sm font-medium text-foreground">
          {recap.periodKind === "year" ? t("recap_rhythm_by_month") : t("recap_rhythm_by_day")}
        </p>
        <RecapActivityBars buckets={recap.activityBuckets} kind="activity" periodKind={recap.periodKind} />
      </div>

      {recap.weekdayBuckets && recap.weekdayBuckets.length > 0 && (
        <div className="space-y-2 pt-2 border-t border-border">
          <p className="text-sm font-medium text-foreground">{t("recap_rhythm_by_weekday")}</p>
          <RecapActivityBars buckets={recap.weekdayBuckets} kind="weekday" periodKind={recap.periodKind} />
        </div>
      )}

      <div className="grid grid-cols-1 gap-3 sm:grid-cols-3 pt-2 border-t border-border">
        <div className="rounded-lg border border-border bg-background/50 p-3">
          <p className="flex items-center gap-1.5 text-xs text-muted-foreground">
            <Flame size={13} className="text-orange-400" />
            {t("recap_stat_streak")}
          </p>
          <p className="mt-1 text-lg font-bold text-foreground">
            {t("recap_days_count", { count: recap.totals.longestStreakDays })}
          </p>
        </div>

        {busiestLabel && (
          <div className="rounded-lg border border-border bg-background/50 p-3">
            <p className="text-xs text-muted-foreground">{t("recap_busiest_bucket")}</p>
            <p className="mt-1 text-lg font-bold text-foreground">
              {busiestLabel} · {formatRecapDuration(busiestSeconds)}
            </p>
          </div>
        )}

        {recap.firstJourney && (
          <Link to={`/game/${recap.firstJourney.igdbId}`} className="rounded-lg border border-border bg-background/50 p-3 hover:border-primary/50">
            <p className="text-xs text-muted-foreground">{t("recap_first_journey")}</p>
            <p className="mt-1 truncate text-sm font-semibold text-foreground">{recap.firstJourney.game}</p>
            <p className="text-xs text-muted-foreground">{recap.firstJourney.playedAt}</p>
          </Link>
        )}
      </div>
    </section>
  );
}

function SignatureSection({ recap }: { recap: PlayerRecapModel }) {
  const { t } = useTranslation();

  return (
    <section className="rounded-xl border border-border bg-card p-6 space-y-5">
      <div className="space-y-1">
        <p className="text-xs font-semibold uppercase tracking-widest text-primary">
          {t("recap_signature_title")}
        </p>
        <h2 className="flex items-center gap-2 text-2xl font-extrabold text-foreground">
          <Award size={22} className="text-primary" />
          {t(`recap_archetype_${recap.archetype}_title`)}
        </h2>
        <p className="text-sm text-muted-foreground">
          {t(`recap_archetype_${recap.archetype}_desc`)}
        </p>
      </div>

      <div className="grid grid-cols-2 gap-3 sm:grid-cols-3">
        <div className="rounded-lg border border-border bg-background/50 p-3 text-center">
          <p className="text-lg font-bold text-foreground">
            {t("recap_days_count", { count: recap.totals.longestStreakDays })}
          </p>
          <p className="text-xs text-muted-foreground">{t("recap_stat_streak")}</p>
        </div>
        <div className="rounded-lg border border-border bg-background/50 p-3 text-center">
          <p className="text-lg font-bold text-foreground">{recap.totals.backlogTackled}</p>
          <p className="text-xs text-muted-foreground">{t("recap_stat_backlog")}</p>
        </div>
        <div className="rounded-lg border border-border bg-background/50 p-3 text-center col-span-2 sm:col-span-1">
          <p className="text-lg font-bold text-foreground">{recap.totals.activeDays}</p>
          <p className="text-xs text-muted-foreground">{t("recap_stat_active_days")}</p>
        </div>
      </div>
    </section>
  );
}
