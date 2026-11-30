// SPDX-FileCopyrightText: 2026 Juan Medina
// SPDX-License-Identifier: MIT
import { useState } from "react";
import { Link } from "react-router";
import { useTranslation } from "react-i18next";
import { Check, Copy } from "lucide-react";
import GenreChip from "@/components/GenreChip";
import { genreBarColor } from "@/lib/genres";
import { signIn } from "@/services/auth";
import type { RecapActivityBucket, RecapGenreHours, RecapPeriodKind } from "@/models/recap";

export function formatRecapDuration(seconds: number): string {
  if (seconds <= 0) return "0m";
  const h = Math.floor(seconds / 3600);
  const m = Math.floor((seconds % 3600) / 60);
  if (h > 0 && m > 0) return `${h}h ${m}m`;
  if (h > 0) return `${h}h`;
  if (m > 0) return `${m}m`;
  return "1m";
}

export function formatBucketLabel(label: string, kind: "activity" | "weekday", periodKind: RecapPeriodKind, locale: string): string {
  if (kind === "weekday") {
    const idx = Number.parseInt(label, 10);
    // 2026-11-30 is a Monday (idx = 0)
    const d = new Date(Date.UTC(2026, 10, 30 + (Number.isNaN(idx) ? 0 : idx)));
    return new Intl.DateTimeFormat(locale, { weekday: "short", timeZone: "UTC" }).format(d);
  }
  if (periodKind === "year") {
    const m = Number.parseInt(label, 10);
    const d = new Date(Date.UTC(2026, (Number.isNaN(m) ? 1 : m) - 1, 1));
    return new Intl.DateTimeFormat(locale, { month: "short", timeZone: "UTC" }).format(d);
  }
  return String(Number.parseInt(label, 10) || label);
}

export function RecapGenreBars({ genres }: { genres: RecapGenreHours[] }) {
  const maxSeconds = genres[0]?.seconds || 1;
  return (
    <div className="flex flex-col gap-2.5">
      {genres.map((g) => (
        <div key={g.genre} className="flex items-center gap-3">
          <div className="w-32 shrink-0">
            <GenreChip genre={g.genre} size="sm" />
          </div>
          <div className="h-2.5 flex-1 overflow-hidden rounded-full bg-muted">
            <div
              className="h-full rounded-full transition-all"
              style={{
                width: `${Math.max(4, (g.seconds / maxSeconds) * 100)}%`,
                backgroundColor: genreBarColor(g.genre),
              }}
            />
          </div>
          <span className="w-16 shrink-0 text-right text-xs font-medium text-muted-foreground">
            {formatRecapDuration(g.seconds)}
          </span>
        </div>
      ))}
    </div>
  );
}

export function RecapActivityBars({
  buckets,
  kind,
  periodKind,
}: {
  buckets: RecapActivityBucket[];
  kind: "activity" | "weekday";
  periodKind: RecapPeriodKind;
}) {
  const { i18n } = useTranslation();
  const maxSeconds = Math.max(1, ...buckets.map((b) => b.seconds));

  return (
    <div className="flex h-28 items-end gap-1 pt-2">
      {buckets.map((b) => {
        const pct = b.seconds > 0 ? Math.max(8, Math.round((b.seconds / maxSeconds) * 100)) : 3;
        const label = formatBucketLabel(b.label, kind, periodKind, i18n.language);
        const showLabel = kind === "weekday" || periodKind === "year" || Number(b.label) % 5 === 0 || b.label === "01";
        return (
          <div
            key={b.label}
            title={`${label}: ${formatRecapDuration(b.seconds)} (${b.journeyCount})`}
            className="flex flex-1 flex-col items-center gap-1 h-full justify-end"
          >
            <div className="w-full flex-1 flex items-end">
              <div
                className={`w-full rounded-t-sm transition-all ${b.seconds > 0 ? "bg-primary/85 hover:bg-primary" : "bg-muted"}`}
                style={{ height: `${pct}%` }}
              />
            </div>
            <span className="h-4 text-[10px] leading-none text-muted-foreground">
              {showLabel ? label : ""}
            </span>
          </div>
        );
      })}
    </div>
  );
}

export function RecapVisitorCta() {
  const { t } = useTranslation();
  return (
    <section className="rounded-xl border border-primary/30 bg-gradient-to-br from-primary/10 via-card to-orange-500/10 p-6 text-center space-y-3">
      <h3 className="text-lg font-bold text-foreground">{t("recap_cta_title")}</h3>
      <p className="mx-auto max-w-lg text-sm text-muted-foreground">{t("recap_cta_body")}</p>
      <button
        type="button"
        onClick={() => signIn()}
        className="inline-flex items-center justify-center rounded-md bg-primary px-5 py-2.5 text-sm font-semibold text-primary-foreground transition-colors hover:bg-primary/90"
      >
        {t("recap_cta_signin")}
      </button>
    </section>
  );
}

export function RecapCoverTrio({
  games,
}: {
  games: { igdbId: number; name: string; coverUrl?: string }[];
}) {
  const top3 = games.slice(0, 3);
  return (
    <div className="grid grid-cols-3 gap-3">
      {top3.map((g, idx) => (
        <Link
          key={g.igdbId}
          to={`/game/${g.igdbId}`}
          className="group relative block aspect-[3/4] overflow-hidden rounded-lg border border-border bg-muted shadow-md"
        >
          {g.coverUrl ? (
            <img
              src={g.coverUrl}
              alt={g.name}
              className="h-full w-full object-cover transition-transform duration-200 group-hover:scale-105"
            />
          ) : (
            <div className="flex h-full w-full items-center justify-center p-2 text-center text-xs font-medium text-muted-foreground">
              {g.name}
            </div>
          )}
          <span className="absolute left-2 top-2 rounded-full bg-black/75 px-2 py-0.5 text-[11px] font-bold text-white">
            #{idx + 1}
          </span>
        </Link>
      ))}
    </div>
  );
}

export function RecapCopyLinkButton({ url }: { url: string }) {
  const { t } = useTranslation();
  const [copied, setCopied] = useState(false);

  async function handleCopy() {
    try {
      await navigator.clipboard.writeText(url);
      setCopied(true);
      window.setTimeout(() => setCopied(false), 2000);
    } catch {
      // Ignore clipboard failures in restricted environments.
    }
  }

  return (
    <button
      type="button"
      onClick={handleCopy}
      className="inline-flex items-center gap-1.5 rounded-md border border-border bg-background/80 px-3 py-1.5 text-xs font-medium text-foreground transition-colors hover:bg-accent"
    >
      {copied ? <Check size={13} className="text-emerald-500" /> : <Copy size={13} />}
      {copied ? t("recap_link_copied") : t("recap_copy_link")}
    </button>
  );
}
