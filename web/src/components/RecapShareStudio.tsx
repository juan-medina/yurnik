// SPDX-FileCopyrightText: 2026 Juan Medina
// SPDX-License-Identifier: MIT
import { useState } from "react";
import { useTranslation } from "react-i18next";
import { Check, Copy, Download, Share2, Smartphone } from "lucide-react";
import { downloadRecapCard } from "@/services/recap";
import type { RecapCardFormat, RecapTheme } from "@/models/recap";

interface RecapShareStudioProps {
  cardUrl: (format: RecapCardFormat, theme: RecapTheme) => string;
  shareUrl: string;
  filenamePrefix: string;
}

type ThemeKey = "recap_theme_yurnik" | "recap_theme_purple" | "recap_theme_ember" | "recap_theme_emerald";

const THEMES: { id: RecapTheme; labelKey: ThemeKey; swatch: string }[] = [
  { id: "yurnik", labelKey: "recap_theme_yurnik", swatch: "bg-gradient-to-tr from-blue-500 via-primary to-orange-400" },
  { id: "purple", labelKey: "recap_theme_purple", swatch: "bg-gradient-to-tr from-purple-600 to-pink-500" },
  { id: "ember", labelKey: "recap_theme_ember", swatch: "bg-gradient-to-tr from-orange-500 to-red-500" },
  { id: "emerald", labelKey: "recap_theme_emerald", swatch: "bg-gradient-to-tr from-emerald-500 to-cyan-500" },
];

export default function RecapShareStudio({
  cardUrl,
  shareUrl,
  filenamePrefix,
}: RecapShareStudioProps) {
  const { t } = useTranslation();
  const [theme, setTheme] = useState<RecapTheme>("yurnik");
  const [copied, setCopied] = useState(false);
  const [downloading, setDownloading] = useState<RecapCardFormat | null>(null);
  const [previewLoaded, setPreviewLoaded] = useState(false);

  const previewUrl = cardUrl("landscape", theme);

  async function handleDownload(format: RecapCardFormat) {
    if (downloading) return;
    setDownloading(format);
    try {
      const url = cardUrl(format, theme);
      await downloadRecapCard(url, `${filenamePrefix}-${format}.png`);
    } finally {
      setDownloading(null);
    }
  }

  async function handleCopy() {
    try {
      await navigator.clipboard.writeText(shareUrl);
      setCopied(true);
      window.setTimeout(() => setCopied(false), 2000);
    } catch {
      // Clipboard API may be unavailable in restricted contexts; ignore silently.
    }
  }

  return (
    <section className="rounded-xl border border-border bg-card p-5 space-y-4">
      <div className="flex items-start justify-between gap-3">
        <div>
          <h3 className="flex items-center gap-2 text-base font-semibold text-foreground">
            <Share2 size={16} className="text-primary" />
            {t("recap_share_title")}
          </h3>
          <p className="mt-0.5 text-sm text-muted-foreground">{t("recap_share_subtitle")}</p>
        </div>
      </div>

      <div className="flex flex-wrap items-center justify-between gap-4">
        <div className="flex items-center gap-2">
          <span className="text-xs font-medium text-muted-foreground">{t("recap_theme_label")}</span>
          <div className="flex items-center gap-1.5">
            {THEMES.map((item) => (
              <button
                key={item.id}
                type="button"
                aria-label={t(item.labelKey)}
                title={t(item.labelKey)}
                aria-pressed={theme === item.id}
                onClick={() => {
                  setPreviewLoaded(false);
                  setTheme(item.id);
                }}
                className={`h-6 w-6 rounded-full ${item.swatch} transition-transform ${
                  theme === item.id ? "scale-110 ring-2 ring-primary ring-offset-2 ring-offset-card" : "opacity-75 hover:opacity-100"
                }`}
              />
            ))}
          </div>
        </div>
      </div>

      <div className="relative overflow-hidden rounded-lg border border-border bg-muted/40 aspect-[1200/630]">
        {!previewLoaded && (
          <div className="absolute inset-0 animate-pulse bg-muted" />
        )}
        <img
          src={previewUrl}
          alt={t("recap_share_title")}
          onLoad={() => setPreviewLoaded(true)}
          className="h-full w-full object-cover"
        />
      </div>

      <div className="flex flex-wrap gap-2.5">
        <button
          type="button"
          onClick={() => handleDownload("landscape")}
          disabled={downloading !== null}
          className="inline-flex items-center gap-2 rounded-md bg-primary px-4 py-2 text-sm font-semibold text-primary-foreground transition-colors hover:bg-primary/90 disabled:opacity-50"
        >
          <Download size={15} />
          {downloading === "landscape" ? t("recap_downloading") : t("recap_download_landscape")}
        </button>

        <button
          type="button"
          onClick={() => handleDownload("story")}
          disabled={downloading !== null}
          className="inline-flex items-center gap-2 rounded-md border border-border bg-background px-4 py-2 text-sm font-medium text-foreground transition-colors hover:bg-accent disabled:opacity-50"
        >
          <Smartphone size={15} />
          {downloading === "story" ? t("recap_downloading") : t("recap_download_story")}
        </button>

        <button
          type="button"
          onClick={handleCopy}
          className="inline-flex items-center gap-2 rounded-md border border-border bg-background px-4 py-2 text-sm font-medium text-foreground transition-colors hover:bg-accent"
        >
          {copied ? <Check size={15} className="text-emerald-500" /> : <Copy size={15} />}
          {copied ? t("recap_link_copied") : t("recap_copy_link")}
        </button>
      </div>
    </section>
  );
}
