"use client";

import { type ReactNode, useState } from "react";
import { Trans, useTranslation } from "react-i18next";
import { IconArrowUpCircle, IconCheck, IconStar } from "@tabler/icons-react";
import { Badge } from "@kandev/ui/badge";
import { Button } from "@kandev/ui/button";
import { formatNumber } from "@/lib/i18n/formats";
import type { MarketplaceEntry } from "@/lib/types/plugins";
import { SETTINGS_TYPOGRAPHY } from "@/components/settings/settings-typography";
import { PluginRepoLink } from "./plugin-repo-link";
import { MarketplacePreviewGallery } from "./marketplace-preview-gallery";

// Id of the built-in official source (marketplace.officialSourceID). Entries
// from any other source get a source badge; the official one does not.
const OFFICIAL_SOURCE_ID = "official";

type MarketplaceEntryRowProps = {
  entry: MarketplaceEntry;
  busy: boolean;
  onInstall: (entry: MarketplaceEntry) => void;
  canManage?: boolean;
};

/** One catalog card: a neutral tile, metadata, stars, and an install-state action. */
export function MarketplaceEntryRow(
  props: MarketplaceEntryRowProps | { entry: MarketplaceEntry; action: ReactNode; error?: string },
) {
  const { entry } = props;
  const theme = entry.kind === "theme";
  return (
    <div
      data-testid={`marketplace-entry-${entry.id}`}
      className="group flex min-w-0 flex-col gap-3 rounded-xl border border-border/60 bg-card p-4 transition-colors hover:border-border"
    >
      <div className="flex flex-wrap items-start gap-3">
        <PluginTile entry={entry} />

        <MarketplaceEntryDetails entry={entry} />
        {"action" in props ? props.action : <MarketplaceEntryAction {...props} />}
      </div>

      {entry.previews?.length ? <MarketplacePreviewGallery previews={entry.previews} /> : null}

      <div className="mt-auto flex flex-wrap items-center gap-x-3 gap-y-1 text-xs text-muted-foreground [overflow-wrap:anywhere]">
        <span className="inline-flex items-center gap-1">
          <IconStar className="h-3.5 w-3.5" />
          {entry.stars === null ? "-" : formatNumber(entry.stars)}
        </span>
        {/* The name, description, author and categories all come from the
            catalog's index.json — third-party data, not our copy. */}
        {entry.author && (
          <span>
            <Trans i18nKey="plugins:byAuthor" values={{ author: entry.author }}>
              by {entry.author}
            </Trans>
          </span>
        )}
        {theme && entry.license && <span className="break-all">{entry.license}</span>}
        {[
          ...entry.categories.filter((cat) => !theme || cat !== "theme"),
          ...(entry.file_extensions ?? []).map((ext) => `.${ext}`),
        ].map((cat) => (
          <Badge key={cat} variant="secondary" className={SETTINGS_TYPOGRAPHY.meta}>
            {cat}
          </Badge>
        ))}
        <PluginRepoLink url={entry.repo_url} className="ml-auto" />
      </div>
      {"error" in props && props.error && (
        <p role="alert" className="break-words text-sm text-destructive">
          {props.error}
        </p>
      )}
    </div>
  );
}

/**
 * The plugin's icon when it ships one, falling back to a neutral letter tile
 * (also used when the icon URL fails to load).
 */
function PluginTile({ entry }: { entry: MarketplaceEntry }) {
  const [failed, setFailed] = useState(false);
  const tileClass =
    "flex h-10 w-10 shrink-0 items-center justify-center overflow-hidden rounded-lg border border-border/60 bg-muted";

  if (entry.icon_url && !failed) {
    return (
      <div className={tileClass}>
        <img
          src={entry.icon_url}
          alt=""
          className="h-full w-full object-contain"
          loading="lazy"
          onError={() => setFailed(true)}
        />
      </div>
    );
  }
  return (
    <div className={`${tileClass} text-base font-medium text-muted-foreground`} aria-hidden>
      {(entry.name || entry.id).charAt(0).toUpperCase()}
    </div>
  );
}

function MarketplaceEntryAction({
  entry,
  busy,
  onInstall,
  canManage = true,
}: MarketplaceEntryRowProps) {
  const { t } = useTranslation();
  if (entry.install_state === "installed") {
    return (
      <Badge
        variant="secondary"
        data-testid={`marketplace-installed-${entry.id}`}
        className="shrink-0 gap-1 text-muted-foreground"
      >
        <IconCheck className="h-3.5 w-3.5" />
        {t("plugins:installed")}
      </Badge>
    );
  }
  if (!canManage) return null;
  if (entry.install_state === "update_available") {
    return (
      <Button
        size="sm"
        variant="outline"
        disabled={busy}
        onClick={() => onInstall(entry)}
        data-testid={`marketplace-install-${entry.id}`}
        className="shrink-0 gap-1 cursor-pointer"
      >
        <IconArrowUpCircle className="h-4 w-4" />
        {busy ? t("plugins:updating") : t("plugins:update")}
      </Button>
    );
  }
  return (
    <Button
      size="sm"
      variant="outline"
      disabled={busy}
      onClick={() => onInstall(entry)}
      data-testid={`marketplace-install-${entry.id}`}
      className="shrink-0 cursor-pointer"
    >
      {busy ? t("plugins:installing") : t("plugins:install")}
    </Button>
  );
}

function MarketplaceEntryDetails({ entry }: { entry: MarketplaceEntry }) {
  const { t } = useTranslation();
  const theme = entry.kind === "theme";
  return (
    <div className="min-w-0 flex-1 space-y-0.5">
      <div className="flex flex-wrap items-center gap-x-2 gap-y-1">
        <span className="min-w-0 truncate text-sm font-medium text-foreground">{entry.name}</span>
        <span className="text-xs text-muted-foreground">
          v{theme && entry.installed_version ? entry.installed_version : entry.version}
        </span>
        {theme && entry.install_state === "update_available" && (
          <span className="text-xs text-muted-foreground">
            {t("plugins:updateAvailableVersion", { version: entry.version })}
          </span>
        )}
        {entry.source_id !== OFFICIAL_SOURCE_ID && (
          <Badge variant="outline" className="max-w-full whitespace-normal break-all text-[10px]">
            {entry.source_name}
          </Badge>
        )}
      </div>
      {entry.description && (
        <p className="line-clamp-2 text-xs/relaxed text-muted-foreground">{entry.description}</p>
      )}
    </div>
  );
}
