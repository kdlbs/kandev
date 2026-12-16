"use client";

import { useState } from "react";
import { useTranslation } from "react-i18next";
import { WorkflowSyncStatusCard } from "@/components/settings/workflow-sync-status-banner";
import { PromptSyncDialog } from "@/components/settings/prompt-sync-dialog";
import { useAppStore } from "@/components/state-provider";
import { usePromptSync } from "@/hooks/domains/settings/use-prompt-sync";
import { PROMPT_SYNC_RATE_LIMIT_ERROR_CODE } from "@/lib/types/prompt-sync";

const TEST_ID_PREFIX = "prompt-sync";

// usePromptSyncEntry owns the Prompt Sync dialog state and the reset-on-open
// draft refresh. The open state lives with the caller so the toolbar button
// and the status section can sit in different parts of the layout, mirroring
// the Workflow Sync entry.
export function usePromptSyncEntry() {
  const activeWorkspaceId = useAppStore((state) => state.workspaces.activeId) ?? "";
  const sync = usePromptSync(activeWorkspaceId);
  const [dialogOpen, setDialogOpen] = useState(false);
  const open = () => {
    // Reset the draft to the stored configuration so the dialog always shows
    // what is saved.
    sync.reset(sync.config);
    setDialogOpen(true);
  };
  return { sync, dialogOpen, setDialogOpen, open };
}

export type PromptSyncEntry = ReturnType<typeof usePromptSyncEntry>;

type PromptSyncSectionProps = {
  entry: PromptSyncEntry;
};

// PromptSyncSection renders the Prompt Sync state above the prompt list: the
// configuration dialog (opened from the toolbar's Set up / Configure button)
// and — once a sync is configured — the shared status card with Sync now and
// the locally overridden prompt list. Unconfigured workspaces render nothing
// visible.
export function PromptSyncSection({ entry }: PromptSyncSectionProps) {
  const { t } = useTranslation();
  const { sync, dialogOpen, setDialogOpen } = entry;
  const prompts = useAppStore((state) => state.prompts.items);
  const overridden = prompts.filter((prompt) => prompt.source === "override");

  return (
    <>
      {sync.config && (
        <div className="space-y-3" data-testid="prompt-sync-section">
          {overridden.length > 0 && (
            <p className="text-xs text-muted-foreground" data-testid="prompt-sync-overridden">
              {t("settings:promptSyncOverriddenList", {
                names: overridden.map((prompt) => `@${prompt.name}`).join(", "),
              })}
            </p>
          )}
          <WorkflowSyncStatusCard
            config={sync.config}
            syncing={sync.syncing}
            onSyncNow={sync.handleSyncNow}
            errorMessage={
              sync.config.last_error_class === PROMPT_SYNC_RATE_LIMIT_ERROR_CODE
                ? t("settings:promptSyncQuotaUnavailable")
                : undefined
            }
            testIdPrefix={TEST_ID_PREFIX}
          />
        </div>
      )}
      <PromptSyncDialog open={dialogOpen} onOpenChange={setDialogOpen} sync={sync} />
    </>
  );
}
