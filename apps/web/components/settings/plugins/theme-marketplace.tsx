"use client";
import { useState } from "react";
import { useTranslation } from "react-i18next";
import { Button } from "@kandev/ui/button";
import { useOptionalAppStore } from "@/components/state-provider";
import { useTheme } from "@/components/theme/app-theme";
import { useMarketplace } from "@/hooks/domains/plugins/use-marketplace";
import type { CatalogQuery } from "@/lib/api/domains/marketplace-api";
import type { MarketplaceEntry, PluginRecord } from "@/lib/types/plugins";
import { DegradedSourcesBanner, MarketplaceList, MarketplaceToolbar } from "./marketplace-browser";
import { MarketplaceEntryRow } from "./marketplace-entry-row";
import { ThemeImportDialog } from "./theme-import-dialog";
import type { ThemeActionErrors } from "./use-plugin-actions";

type ThemeProps = {
  canManage: boolean;
  installed: PluginRecord[];
  registryLoading: boolean;
  registryError: string | null;
  revision: number;
  busy: ReadonlySet<string>;
  errors: ThemeActionErrors;
  onChange: (entry: MarketplaceEntry, installationID?: string) => Promise<void>;
  onRefresh: () => void;
};

function matchesRecord(entry: MarketplaceEntry, record?: PluginRecord) {
  if (entry.install_state === "available") return !record;
  return (
    record?.distribution?.kind === "theme" &&
    !!record.installation_id &&
    !!entry.installed_version &&
    record.version === entry.installed_version
  );
}

function ThemeAction({
  entry,
  record,
  canManage,
  busy,
  onChange,
  onRetry,
  reading,
  readFailed,
}: {
  entry: MarketplaceEntry;
  record?: PluginRecord;
  canManage: boolean;
  busy: boolean;
  reading: boolean;
  readFailed: boolean;
  onChange: (installationID?: string) => void;
  onRetry: () => void;
}) {
  const { t } = useTranslation();
  const installed = entry.install_state !== "available";
  if (!canManage)
    return installed ? (
      <span className="text-xs text-muted-foreground">{t("plugins:installed")}</span>
    ) : null;
  const matches = !readFailed && matchesRecord(entry, record);
  const label = installed ? t("plugins:themeRemove") : t("plugins:install");
  const progress = installed ? t("plugins:themeRemoving") : t("plugins:installing");
  return (
    <Button
      variant="outline"
      className="cursor-pointer aria-busy:cursor-wait aria-disabled:opacity-60"
      aria-label={matches || busy ? label : t("plugins:retry")}
      aria-disabled={busy || reading}
      aria-busy={busy}
      onClick={() => {
        if (busy || reading) return;
        if (matches) onChange(record?.installation_id);
        else onRetry();
      }}
    >
      {busy ? (
        <span role="status">{progress}</span>
      ) : (
        <span>{matches ? label : t("plugins:retry")}</span>
      )}
    </Button>
  );
}

export function ThemeMarketplace({
  canManage,
  installed,
  registryLoading,
  registryError,
  revision,
  busy,
  errors,
  onChange,
  onRefresh,
}: ThemeProps) {
  const [text, setText] = useState("");
  const [sort, setSort] = useState<CatalogQuery["sort"]>("name");
  const [open, setOpen] = useState(false);
  const { refreshThemes } = useTheme();
  const themeInventoryStatus = useOptionalAppStore((s) => s.themeInventoryStatus, "ready");
  const { catalog, loading, error, softReload, reload } = useMarketplace(
    {
      kind: "theme",
      q: text.trim() || undefined,
      sort,
    },
    revision,
  );
  const entries = catalog.themes ?? [];
  const refreshState = () => {
    refreshThemes();
    onRefresh();
  };
  const refresh = () => {
    softReload();
    refreshState();
  };
  const reading = loading || registryLoading || themeInventoryStatus === "loading";
  const { t } = useTranslation();
  const readError =
    error ||
    registryError ||
    (themeInventoryStatus === "failed" ? t("plugins:failedToLoadPlugins") : null);
  return (
    <section className="min-w-0 space-y-4" data-testid="theme-marketplace">
      <MarketplaceToolbar
        text={text}
        onText={setText}
        sort={sort}
        onSort={setSort}
        canManage={canManage}
        onRefresh={() => {
          refreshState();
          void reload();
        }}
        onImport={() => setOpen(true)}
      />
      <DegradedSourcesBanner catalog={catalog} />
      <MarketplaceList
        entries={entries}
        themes
        filtered={!!text.trim()}
        loading={loading}
        error={readError}
        onRetry={refresh}
      >
        {entries.map((entry) => {
          const failure = errors[entry.id];
          return (
            <MarketplaceEntryRow
              key={`${entry.source_id}:${entry.id}`}
              error={
                !reading &&
                !readError &&
                failure?.installing === (entry.install_state === "available")
                  ? failure.message
                  : undefined
              }
              entry={entry}
              action={
                <ThemeAction
                  entry={entry}
                  record={installed.find((p) => p.id === entry.id)}
                  canManage={canManage}
                  busy={busy.has(entry.id)}
                  reading={reading}
                  readFailed={!!readError}
                  onRetry={refresh}
                  onChange={(installationID) =>
                    void onChange(entry, installationID).then(refreshState)
                  }
                />
              }
            />
          );
        })}
      </MarketplaceList>
      {canManage && <ThemeImportDialog open={open} onOpenChange={setOpen} onInstalled={refresh} />}
    </section>
  );
}
