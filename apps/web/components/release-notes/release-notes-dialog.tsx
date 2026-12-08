"use client";

import { useState } from "react";
import { controlSizingClassName } from "@kandev/ui/control-sizing";
import Link from "@/components/routing/app-link";
import { ReleaseEntryBody } from "./release-entry-body";
import { PluginChangelogHighlights } from "./plugin-release-notes";
import {
  Dialog,
  DialogContent,
  DialogHeader,
  DialogTitle,
  DialogDescription,
} from "@kandev/ui/dialog";
import { ScrollArea } from "@kandev/ui/scroll-area";
import { Badge } from "@kandev/ui/badge";
import { IconExternalLink } from "@tabler/icons-react";
import { getReleaseUrl } from "@/lib/release-notes";
import { getChangelog, type ChangelogEntry } from "@/lib/changelog";
import type { TFunction } from "i18next";
import { useTranslation } from "react-i18next";

type ReleaseNotesDialogProps = {
  open: boolean;
  onOpenChange: (open: boolean) => void;
  entries: ChangelogEntry[];
  latestVersion: string;
};

function buildDescription(t: TFunction, entries: ChangelogEntry[]): string {
  if (entries.length === 1) {
    return entries[0].date
      ? t("common:releasedOn", { date: entries[0].date })
      : t("common:latestReleaseNotes");
  }
  return t("common:newReleases", { count: entries.length });
}

export function ReleaseNotesDialog({
  open,
  onOpenChange,
  entries,
  latestVersion,
}: ReleaseNotesDialogProps) {
  const { t } = useTranslation();
  const [selectedVersion, setSelectedVersion] = useState("");
  const history = getChangelog();
  const selected = history.find((entry) => entry.version === selectedVersion);
  const visibleEntries = selected ? [selected] : entries;
  const releaseUrl = getReleaseUrl(selected?.version ?? latestVersion);

  return (
    <Dialog open={open} onOpenChange={onOpenChange}>
      <DialogContent className="sm:max-w-[520px]">
        <DialogHeader>
          <DialogTitle className="flex items-center gap-2">
            {t("common:whatSNew")}
            <Badge variant="secondary">v{selected?.version ?? latestVersion}</Badge>
          </DialogTitle>
          <DialogDescription>{buildDescription(t, visibleEntries)}</DialogDescription>
        </DialogHeader>
        {history.length > 1 && (
          <label className="block space-y-1">
            <span className="text-sm font-medium">{t("system:changelogHostRelease")}</span>
            <select
              className={controlSizingClassName(
                "standard",
                "block w-full rounded-md border bg-background px-2 text-sm",
              )}
              value={selectedVersion}
              onChange={(event) => setSelectedVersion(event.target.value)}
            >
              <option value="">{t("system:changelogRecentHostReleases")}</option>
              {history.map((entry) => (
                <option key={entry.version} value={entry.version}>
                  v{entry.version}
                </option>
              ))}
            </select>
          </label>
        )}
        <ScrollArea
          className="max-h-[60dvh] pr-4"
          viewportProps={{ className: "overscroll-contain" }}
        >
          <div className="space-y-4">
            {visibleEntries.map((entry) => (
              <ReleaseEntryBody key={entry.version} entry={entry} />
            ))}
            {open && <PluginChangelogHighlights />}
          </div>
        </ScrollArea>
        <div className="flex flex-wrap items-center justify-between gap-3 border-t border-border pt-2">
          <Link
            href="/settings/changelog"
            onClick={() => onOpenChange(false)}
            className="inline-flex min-h-11 items-center text-sm underline underline-offset-4 md:min-h-7"
          >
            {t("common:changelog")}
          </Link>
          <a
            href={releaseUrl}
            target="_blank"
            rel="noopener noreferrer"
            className="inline-flex items-center gap-1.5 text-xs text-muted-foreground hover:text-foreground transition-colors cursor-pointer"
          >
            {t("common:viewFullReleaseOnGithub")}
            <IconExternalLink className="h-3 w-3" />
          </a>
        </div>
      </DialogContent>
    </Dialog>
  );
}
