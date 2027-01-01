"use client";

import { useShowIgnoredPreference } from "@/hooks/domains/settings/use-show-ignored-preference";
import { useWorkspaceIgnoredFiles } from "@/hooks/domains/session/use-workspace-ignored-files";
import type { PanelSettingsMenuProps } from "./panel-settings-menu";
import type { ChangesIgnoredSource } from "./use-ignored-folders";

export type ChangesViewSettings = Pick<
  PanelSettingsMenuProps,
  "showIgnored" | "saving" | "onShowIgnoredChange" | "onRetry"
>;

/** The Changes panel's ignored-files choice and the listing it controls. */
export function useChangesIgnored(sessionId: string | null | undefined): {
  viewSettings: ChangesViewSettings;
  ignored: ChangesIgnoredSource | undefined;
} {
  const { showIgnored, saving, setShowIgnored } =
    useShowIgnoredPreference("changesPanelShowIgnored");
  const { listing, refresh } = useWorkspaceIgnoredFiles(sessionId ?? null, showIgnored);
  const failed = Boolean(listing?.failed || listing?.failed_repositories?.length);
  return {
    viewSettings: {
      showIgnored,
      saving,
      onShowIgnoredChange: (checked) => void setShowIgnored(checked),
      onRetry: failed ? refresh : undefined,
    },
    ignored: showIgnored && sessionId ? { sessionId, listing } : undefined,
  };
}
