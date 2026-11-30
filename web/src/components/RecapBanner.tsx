// SPDX-FileCopyrightText: 2026 Juan Medina
// SPDX-License-Identifier: MIT
import { useState } from "react";
import { Link } from "react-router";
import { useQuery } from "@tanstack/react-query";
import { useTranslation } from "react-i18next";
import { Sparkles, X } from "lucide-react";
import { getPlayerRecap } from "@/services/recap";
import { formatRecapPeriodOption } from "@/components/RecapPeriodSelect";

export function latestCompletedRecapPeriod(now = new Date()): string {
  const y = now.getUTCFullYear();
  const m = now.getUTCMonth() + 1; // 1..12
  if (m === 12) return `${y}`;
  if (m === 1) return `${y - 1}`;
  return `${y}-${String(m - 1).padStart(2, "0")}`;
}

export default function RecapBanner({ handle }: { handle: string }) {
  const { t, i18n } = useTranslation();
  const targetPeriod = latestCompletedRecapPeriod();
  const dismissKey = `yurnik_recap_banner_dismissed_${targetPeriod}`;

  const [dismissed, setDismissed] = useState<boolean>(() => {
    try {
      return localStorage.getItem(dismissKey) === "1";
    } catch {
      return false;
    }
  });

  const { data: recap } = useQuery({
    queryKey: ["recap-banner", handle, targetPeriod],
    queryFn: () => getPlayerRecap(handle, targetPeriod),
    enabled: !!handle && !dismissed,
    retry: false,
    staleTime: 5 * 60_000,
  });

  if (dismissed || !recap || recap.totals.journeyCount === 0) {
    return null;
  }

  const label = formatRecapPeriodOption(targetPeriod, i18n.language);

  return (
    <div className="mb-4 flex items-center justify-between gap-3 rounded-lg border border-primary/30 bg-gradient-to-r from-primary/10 via-card to-orange-500/10 px-4 py-3">
      <div className="flex items-center gap-3 min-w-0">
        <Sparkles size={18} className="shrink-0 text-primary" />
        <p className="truncate text-sm font-medium text-foreground">
          {t("recap_banner_ready", { period: label })}
        </p>
      </div>
      <div className="flex items-center gap-2 shrink-0">
        <Link
          to={`/player/${handle}/recap/${targetPeriod}`}
          className="rounded-md bg-primary px-3 py-1.5 text-xs font-semibold text-primary-foreground transition-colors hover:bg-primary/90"
        >
          {t("recap_banner_cta")}
        </Link>
        <button
          type="button"
          aria-label={t("recap_banner_dismiss")}
          onClick={() => {
            try {
              localStorage.setItem(dismissKey, "1");
            } catch {
              // ignore storage errors
            }
            setDismissed(true);
          }}
          className="rounded-md p-1 text-muted-foreground transition-colors hover:bg-accent hover:text-foreground"
        >
          <X size={15} />
        </button>
      </div>
    </div>
  );
}
