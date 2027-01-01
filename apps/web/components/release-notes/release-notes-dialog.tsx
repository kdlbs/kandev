"use client";

import { useRef, useState } from "react";
import { useTranslation } from "react-i18next";
import { IconChevronDown } from "@tabler/icons-react";
import { Button } from "@kandev/ui/button";
import { controlSizingClassName } from "@kandev/ui/control-sizing";
import {
  Dialog,
  DialogContent,
  DialogHeader,
  DialogTitle,
  DialogDescription,
} from "@kandev/ui/dialog";
import {
  DropdownMenu,
  DropdownMenuContent,
  DropdownMenuRadioGroup,
  DropdownMenuRadioItem,
  DropdownMenuSeparator,
  DropdownMenuTrigger,
} from "@kandev/ui/dropdown-menu";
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

const triggerClassName = controlSizingClassName(
  "standard",
  "h-auto min-h-7 w-full max-w-full cursor-pointer justify-between gap-2 whitespace-normal px-3 py-0 text-xs font-medium max-md:h-auto max-md:min-h-11 md:ms-auto md:w-auto [@media(pointer:coarse)]:h-auto [@media(pointer:coarse)]:min-h-11",
);
const menuContentClassName =
  "max-h-[min(20rem,var(--radix-dropdown-menu-content-available-height))] w-48 max-w-[calc(100vw-2rem)] overflow-y-auto overscroll-contain";
const menuItemClassName = "cursor-pointer [@media(pointer:coarse)]:min-h-11";

function ReleaseVersionPicker({
  entries,
  value,
  groupLabel,
  onChange,
}: {
  entries: ChangelogEntry[];
  value?: string;
  groupLabel?: string;
  onChange: (version: string) => void;
}) {
  const { t } = useTranslation("system");
  const resolvedVersion = value || entries[0]?.version || "";
  const includeGroup = groupLabel !== undefined;
  const groupActive = !value && includeGroup;
  const displayLabel = groupActive ? groupLabel : `v${resolvedVersion}`;
  const selectedValue = groupActive ? "" : resolvedVersion;
  return (
    <DropdownMenu>
      <DropdownMenuTrigger asChild>
        <Button
          type="button"
          variant="outline"
          size="sm"
          data-testid="release-version-picker-trigger"
          aria-label={`${t("changelogHostRelease")}: ${displayLabel}`}
          className={triggerClassName}
        >
          <span className="min-w-0 break-words text-start">{displayLabel}</span>
          <IconChevronDown className="size-3.5 shrink-0 text-muted-foreground" aria-hidden="true" />
        </Button>
      </DropdownMenuTrigger>
      <DropdownMenuContent align="end" className={menuContentClassName}>
        <DropdownMenuRadioGroup value={selectedValue} onValueChange={onChange}>
          {includeGroup && (
            <>
              <DropdownMenuRadioItem value="" className={menuItemClassName}>
                <span className="min-w-0 break-words">{groupLabel}</span>
              </DropdownMenuRadioItem>
              <DropdownMenuSeparator />
            </>
          )}
          {entries.map((entry) => (
            <DropdownMenuRadioItem
              key={entry.version}
              value={entry.version}
              className={menuItemClassName}
            >
              v{entry.version}
            </DropdownMenuRadioItem>
          ))}
        </DropdownMenuRadioGroup>
      </DropdownMenuContent>
    </DropdownMenu>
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
  const notesRef = useRef<HTMLDivElement>(null);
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
  const groupLabel = hasCatchUp ? t("common:newReleases", { count: entries.length }) : undefined;
  const pickerValue = showCatchUp ? "" : selected?.version;
  const handleVersionChange = (version: string) => {
    if (version === (pickerValue ?? "")) return;
    setSelectedVersion(version);
    if (notesRef.current) notesRef.current.scrollTop = 0;
  };
  const versionPicker = releaseOptions.length > 1 && (
    <ReleaseVersionPicker
      entries={releaseOptions}
      value={pickerValue}
      groupLabel={groupLabel}
      onChange={handleVersionChange}
    />
  );

  return (
    <Dialog open={open} onOpenChange={onOpenChange}>
      <DialogContent className="flex max-h-[85dvh] flex-col gap-0 sm:max-w-[560px] sm:p-5 [&>[data-slot=dialog-close]]:top-[22px] [&>[data-slot=dialog-close]]:max-md:top-4 [&>[data-slot=dialog-close]]:max-md:size-11 [&>[data-slot=dialog-close]]:[@media(pointer:coarse)]:top-4 [&>[data-slot=dialog-close]]:[@media(pointer:coarse)]:size-11">
        <DialogHeader className="shrink-0 pb-3">
          <div className="flex flex-wrap items-center gap-x-3 gap-y-3 md:pr-10">
            <DialogTitle className="min-w-0 pr-12 max-md:flex max-md:min-h-11 max-md:items-center md:pr-0">
              {t("common:whatSNew")}
            </DialogTitle>
            {versionPicker}
          </div>
          <DialogDescription className="sr-only">
            {showCatchUp
              ? t("common:newReleases", { count: entries.length })
              : t("common:latestReleaseNotes")}
          </DialogDescription>
        </DialogHeader>
        <div
          ref={notesRef}
          data-testid="release-notes-scroll"
          className="min-h-0 space-y-4 overflow-y-auto overscroll-contain border-y py-4"
        >
          <div className="space-y-3 [&>article+article]:border-t [&>article+article]:pt-3">
            {visibleEntries.map((entry) => (
              <ReleaseEntryBody key={entry.version} entry={entry} />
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
