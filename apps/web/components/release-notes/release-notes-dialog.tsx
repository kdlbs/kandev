"use client";

import { useState } from "react";
import { useTranslation } from "react-i18next";
import { controlSizingClassName } from "@kandev/ui/control-sizing";
import {
  Dialog,
  DialogContent,
  DialogHeader,
  DialogTitle,
  DialogDescription,
} from "@kandev/ui/dialog";
import Link from "@/components/routing/app-link";
import { getChangelog, type ChangelogEntry } from "@/lib/changelog";
import { ReleaseEntryBody } from "./release-entry-body";
import { PluginChangelogHighlights } from "./plugin-release-notes";

type ReleaseNotesDialogProps = {
  open: boolean;
  onOpenChange: (open: boolean) => void;
  entries: ChangelogEntry[];
  latestVersion: string;
};

function ReleaseVersionPicker({
  entries,
  value,
  includeCatchUp,
  onChange,
}: {
  entries: ChangelogEntry[];
  value?: string;
  includeCatchUp: boolean;
  onChange: (version: string) => void;
}) {
  const { t } = useTranslation("system");
  return (
    <select
      aria-label={t("changelogHostRelease")}
      className={controlSizingClassName(
        "standard",
        "max-w-full cursor-pointer rounded-md border bg-background px-2 text-sm font-medium",
      )}
      value={value}
      onChange={(event) => onChange(event.target.value)}
    >
      {includeCatchUp && <option value="">{t("changelogRecentHostReleases")}</option>}
      {entries.map((entry) => (
        <option key={entry.version} value={entry.version}>
          v{entry.version}
        </option>
      ))}
    </select>
  );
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
  const defaultEntry = entries[0] ?? history.find((entry) => entry.version === latestVersion);
  const releaseOptions =
    defaultEntry && !history.some((entry) => entry.version === defaultEntry.version)
      ? [defaultEntry, ...history]
      : history;
  const selected =
    releaseOptions.find((entry) => entry.version === selectedVersion) ?? defaultEntry;
  const hasCatchUp = entries.length > 1;
  const showCatchUp = hasCatchUp && !selectedVersion;
  const selectedEntries = selected ? [selected] : [];
  const visibleEntries = showCatchUp ? entries : selectedEntries;
  const versionPicker = releaseOptions.length > 1 && (
    <ReleaseVersionPicker
      entries={releaseOptions}
      value={showCatchUp ? "" : selected?.version}
      includeCatchUp={hasCatchUp}
      onChange={setSelectedVersion}
    />
  );

  return (
    <Dialog open={open} onOpenChange={onOpenChange}>
      <DialogContent className="flex max-h-[85dvh] flex-col gap-0 sm:max-w-[560px] sm:p-5">
        <DialogHeader className="shrink-0 pr-10 pb-3">
          <DialogTitle>{t("common:whatSNew")}</DialogTitle>
          <DialogDescription className={showCatchUp ? undefined : "sr-only"}>
            {showCatchUp
              ? t("common:newReleases", { count: entries.length })
              : t("common:latestReleaseNotes")}
          </DialogDescription>
        </DialogHeader>
        <div className="min-h-0 space-y-4 overflow-y-auto overscroll-contain border-y py-4">
          {hasCatchUp && versionPicker}
          <div className="space-y-3 [&>article+article]:border-t [&>article+article]:pt-3">
            {visibleEntries.map((entry) => (
              <ReleaseEntryBody
                key={hasCatchUp ? entry.version : "selected"}
                entry={entry}
                versionPicker={!hasCatchUp && versionPicker}
              />
            ))}
          </div>
          {open && <PluginChangelogHighlights />}
        </div>
        <div className="shrink-0 pt-2">
          <Link
            href="/settings/changelog"
            onClick={() => onOpenChange(false)}
            className="inline-flex min-h-11 cursor-pointer items-center text-sm underline underline-offset-4 md:min-h-7 [@media(pointer:coarse)]:min-h-11"
          >
            {t("common:changelog")}
          </Link>
        </div>
      </DialogContent>
    </Dialog>
  );
}
