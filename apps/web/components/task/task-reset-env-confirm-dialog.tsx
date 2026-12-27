"use client";

import { useState } from "react";
import { IconLoader } from "@tabler/icons-react";
import {
  AlertDialog,
  AlertDialogAction,
  AlertDialogCancel,
  AlertDialogContent,
  AlertDialogDescription,
  AlertDialogFooter,
  AlertDialogHeader,
  AlertDialogTitle,
} from "@kandev/ui/alert-dialog";
import { Checkbox } from "@kandev/ui/checkbox";
import { useTranslation } from "react-i18next";
import type { ResetGitSummary } from "./reset-env-git-summary";

export type TaskResetEnvConfirmDialogProps = {
  open: boolean;
  onOpenChange: (open: boolean) => void;
  hasWorktreePath: boolean;
  /** What the workspace would lose or could push; omitted or unknown keeps the generic warning. */
  gitSummary?: ResetGitSummary;
  isResetting?: boolean;
  onConfirm: (opts: { pushBranch: boolean }) => void;
};

export function TaskResetEnvConfirmDialog({
  open,
  onOpenChange,
  hasWorktreePath,
  gitSummary,
  isResetting,
  onConfirm,
}: TaskResetEnvConfirmDialogProps) {
  const { t } = useTranslation();
  const [acknowledged, setAcknowledged] = useState(false);
  const [pushBranch, setPushBranch] = useState(false);
  const [wasOpen, setWasOpen] = useState(open);
  // Every opening starts unacknowledged, including after a parent closes the dialog itself.
  if (open !== wasOpen) {
    setWasOpen(open);
    if (open) {
      setAcknowledged(false);
      setPushBranch(false);
    }
  }

  // Unknown git status keeps the push option; a known branch with nothing to push hides it.
  const offerPush = hasWorktreePath && gitSummary?.hasCommitsToPush !== false;

  return (
    <AlertDialog open={open} onOpenChange={onOpenChange}>
      <AlertDialogContent onClick={(e) => e.stopPropagation()}>
        <AlertDialogHeader>
          <AlertDialogTitle>{t("task:resetEnvironment")}</AlertDialogTitle>
          <AlertDialogDescription asChild>
            <div className="min-w-0 space-y-2 text-left">
              <p>{t("task:thisTearsDownTheCurrentContainer")}</p>
              <ResetLossWarning uncommittedFiles={gitSummary?.uncommittedFiles ?? null} />
            </div>
          </AlertDialogDescription>
        </AlertDialogHeader>

        <div className="space-y-3 py-1">
          {offerPush && (
            <label className="flex items-start gap-2 text-sm cursor-pointer">
              <Checkbox
                checked={pushBranch}
                onCheckedChange={(v) => setPushBranch(v === true)}
                disabled={isResetting}
              />
              <span>
                {t("task:pushCurrentBranchBeforeResetting")}
                <span className="block text-xs text-muted-foreground">
                  {t("task:helpsPreserveCommittedWorkUncommittedChanges")}
                </span>
              </span>
            </label>
          )}

          <label className="flex items-start gap-2 text-sm cursor-pointer">
            <Checkbox
              checked={acknowledged}
              onCheckedChange={(v) => setAcknowledged(v === true)}
              disabled={isResetting}
            />
            <span>{t("task:iUnderstandAnyUncommittedChangesWill")}</span>
          </label>
        </div>

        <AlertDialogFooter>
          <AlertDialogCancel className="cursor-pointer">{t("common:cancel")}</AlertDialogCancel>
          <AlertDialogAction
            disabled={isResetting || !acknowledged}
            className="cursor-pointer bg-destructive text-destructive-foreground hover:bg-destructive/90"
            data-testid="reset-env-confirm"
            onClick={(e) => {
              // Radix's AlertDialogAction auto-closes the dialog on click,
              // which would dismiss it before the async reset completes — the
              // user never sees the loading spinner, and the dialog closes
              // even on failure. Block the auto-close so the parent owns the
              // close decision via `onOpenChange` after the promise settles.
              e.preventDefault();
              if (isResetting || !acknowledged) return;
              onConfirm({ pushBranch: offerPush && pushBranch });
            }}
          >
            {isResetting ? <IconLoader className="mr-2 h-4 w-4 animate-spin" /> : null}
            {t("task:resetEnvironment2")}
          </AlertDialogAction>
        </AlertDialogFooter>
      </AlertDialogContent>
    </AlertDialog>
  );
}

/** States what a reset discards: the known uncommitted files, or the generic warning when unknown. */
function ResetLossWarning({ uncommittedFiles }: { uncommittedFiles: number | null }) {
  const { t } = useTranslation();
  if (uncommittedFiles === 0) return null;
  if (uncommittedFiles === null) {
    return <p className="text-destructive">{t("task:anyUncommittedOrUnpushedChangesIn")}</p>;
  }
  return (
    <p className="text-destructive" data-testid="reset-env-uncommitted">
      {t("task:resetEnvUncommittedFiles", { count: uncommittedFiles })}
    </p>
  );
}
