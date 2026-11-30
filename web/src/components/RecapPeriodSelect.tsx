// SPDX-FileCopyrightText: 2026 Juan Medina
// SPDX-License-Identifier: MIT
import { useTranslation } from "react-i18next";
import type { RecapAvailablePeriods } from "@/models/recap";

interface RecapPeriodSelectProps {
  period: string;
  availablePeriods: RecapAvailablePeriods;
  onChange: (nextPeriod: string) => void;
}

export function formatRecapPeriodOption(raw: string, locale: string): string {
  if (/^\d{4}-\d{2}$/.test(raw)) {
    const [y, m] = raw.split("-").map(Number);
    const d = new Date(Date.UTC(y, m - 1, 1));
    return new Intl.DateTimeFormat(locale, { month: "short", year: "numeric", timeZone: "UTC" }).format(d);
  }
  return raw;
}

export default function RecapPeriodSelect({ period, availablePeriods, onChange }: RecapPeriodSelectProps) {
  const { t, i18n } = useTranslation();

  const years = availablePeriods.years.includes(period) || !/^\d{4}$/.test(period)
    ? availablePeriods.years
    : [period, ...availablePeriods.years];
  const months = availablePeriods.months.includes(period) || !/^\d{4}-\d{2}$/.test(period)
    ? availablePeriods.months
    : [period, ...availablePeriods.months];

  return (
    <select
      aria-label={t("recap_title")}
      value={period}
      onChange={(e) => onChange(e.target.value)}
      className="rounded-md border border-border bg-card px-3 py-1.5 text-sm font-medium text-foreground focus:outline-none focus:ring-2 focus:ring-primary"
    >
      {years.length > 0 && (
        <optgroup label={t("recap_period_years")}>
          {years.map((y) => (
            <option key={y} value={y}>
              {y}
            </option>
          ))}
        </optgroup>
      )}
      {months.length > 0 && (
        <optgroup label={t("recap_period_months")}>
          {months.map((m) => (
            <option key={m} value={m}>
              {formatRecapPeriodOption(m, i18n.language)}
            </option>
          ))}
        </optgroup>
      )}
    </select>
  );
}
