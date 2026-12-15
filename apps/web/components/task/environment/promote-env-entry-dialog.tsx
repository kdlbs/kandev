"use client";

import { useState } from "react";
import { useTranslation } from "react-i18next";
import { Button } from "@kandev/ui/button";
import { Checkbox } from "@kandev/ui/checkbox";
import { Input } from "@kandev/ui/input";
import { Label } from "@kandev/ui/label";
import { SecretsOwnershipFields } from "@/components/settings/secrets-shared-fields";
import type { SharedSecretUsePolicy } from "@/lib/types/http-secrets";
import type { PromoteResult } from "./promote-env-entry";
import { EditorSurface } from "./environment-editor-surface";
import { ConflictBadge } from "./environment-row";
import { defaultSecretName, usePromoteEnvEntry, type PromoteTarget } from "./use-promote-env-entry";

const OUTCOME_COPY: Record<string, string> = {
  already_bound: "task:envPanelPromoteAlreadyBound",
  invalid: "task:envPanelInvalidKey",
  file_failed: "task:envPanelPromoteFileFailed",
  failed: "task:envPanelPromoteFailed",
  binding_unconfirmed: "task:envPanelPromoteUnconfirmed",
};

/** Copy key for a failed promotion; null when the outcome needs no error text. */
function outcomeCopy(outcome: PromoteResult | { status: "failed" } | null): string | null {
  if (!outcome || outcome.status === "done" || outcome.status === "conflict") return null;
  if (outcome.status !== "binding_failed") return OUTCOME_COPY[outcome.status];
  if (outcome.orphanedSecretId) return "task:envPanelPromoteSecretOrphaned";
  return outcome.stale ? "task:envPanelPromoteStale" : "task:envPanelPromoteBindingFailed";
}

/** The reason promotion cannot start, checked before any write. */
function promotionBlocker(target: PromoteTarget, secretName: string): string | null {
  if (target.boundKeys.includes(target.entry.key)) return OUTCOME_COPY.already_bound;
  if (target.secretNames.includes(secretName)) return "task:envPanelPromoteNameTaken";
  return null;
}

type PromoteDialogProps = {
  sessionId: string;
  workspaceId: string;
  taskEnvironmentId: string | null;
  target: PromoteTarget;
  canCreateShared: boolean;
  canCreatePersonal: boolean;
  onClose: () => void;
  onDone: () => void;
};

/** Draft, confirmation, and submission state of the promote dialog. */
function usePromoteDialog(props: PromoteDialogProps) {
  const { target } = props;
  const [secretName, setSecretName] = useState(
    defaultSecretName(target.entry.key, target.repositoryName),
  );
  const [ownerKind, setOwnerKind] = useState<"user" | "workspace">(
    props.canCreatePersonal ? "user" : "workspace",
  );
  const [usePolicy, setUsePolicy] = useState<SharedSecretUsePolicy>("owner");
  const [confirming, setConfirming] = useState(false);
  const [removeFromFile, setRemoveFromFile] = useState(true);
  const promotion = usePromoteEnvEntry(props);
  const outcome = promotion.outcome;
  const conflict = outcome?.status === "conflict" ? outcome.origins : null;
  const editsSharedFile = removeFromFile && target.file.kind === "shared";
  // Any draft change invalidates an earlier confirmation or conflict review.
  const changed =
    <T,>(set: (value: T) => void) =>
    (value: T) => {
      set(value);
      setConfirming(false);
      promotion.reset();
    };
  const submit = () => {
    if ((ownerKind === "workspace" || editsSharedFile) && !confirming) {
      setConfirming(true);
      return;
    }
    void promotion.promote({
      secretName,
      ownerKind,
      usePolicy,
      removeFromFile,
      acceptConflicts: conflict !== null,
    });
  };
  let actionLabel = "task:envPanelPromoteAction";
  if (conflict) actionLabel = "task:envPanelPromoteAnyway";
  else if (confirming) actionLabel = "common:confirm";
  return {
    secretName,
    setSecretName: changed(setSecretName),
    ownerKind,
    setOwnerKind: changed(setOwnerKind),
    usePolicy,
    setUsePolicy: changed(setUsePolicy),
    removeFromFile,
    setRemoveFromFile: changed(setRemoveFromFile),
    confirming,
    conflict,
    editsSharedFile,
    outcome,
    busy: promotion.busy,
    finished: outcome?.status === "file_failed" || outcome?.status === "binding_unconfirmed",
    blocker: promotionBlocker(target, secretName.trim()),
    actionLabel,
    submit,
  };
}

type PromoteDialogState = ReturnType<typeof usePromoteDialog>;

/** Confirmation, conflict, and failure messages below the promote form. */
function PromoteNotices({
  dialog,
  copy,
}: {
  dialog: PromoteDialogState;
  copy: Record<string, string>;
}) {
  const { t } = useTranslation();
  const errorCopy = outcomeCopy(dialog.outcome);
  return (
    <>
      {dialog.removeFromFile && (
        <p className="text-xs text-muted-foreground">{t("task:envPanelPromoteEffect", copy)}</p>
      )}
      {dialog.confirming && (
        <div
          className="space-y-1 rounded-md border border-amber-500/40 bg-amber-500/10 p-2 text-xs"
          role="alert"
          data-testid="env-promote-confirmation"
        >
          {dialog.ownerKind === "workspace" && <p>{t("task:envPanelConfirmShared")}</p>}
          {dialog.editsSharedFile && <p>{t("task:envPanelPromoteSharedFile", copy)}</p>}
        </div>
      )}
      {dialog.conflict && (
        <div className="space-y-1 text-xs" role="alert" data-testid="env-promote-conflict">
          <ConflictBadge origins={dialog.conflict} />
          <p className="text-destructive">{t("task:envPanelConflictNotice")}</p>
        </div>
      )}
      {dialog.blocker && (
        <p className="text-xs text-destructive" role="alert" data-testid="env-promote-blocker">
          {t(dialog.blocker, copy)}
        </p>
      )}
      {errorCopy && (
        <p className="text-xs text-destructive" role="alert" data-testid="env-promote-outcome">
          {t(errorCopy, copy)}
        </p>
      )}
    </>
  );
}

/** Moves an env file entry into a Workspace secret bound on the file's repository. */
export function PromoteEnvEntryDialog(props: PromoteDialogProps) {
  const { t } = useTranslation();
  const { target, onClose } = props;
  const key = target.entry.key;
  const dialog = usePromoteDialog(props);
  const copy = {
    key,
    repository: target.repositoryName,
    file: target.file.path,
    target: target.file.link_target ?? target.file.path,
    name: dialog.secretName.trim(),
  };
  const footer = (
    <>
      <Button type="button" variant="ghost" onClick={dialog.finished ? props.onDone : onClose}>
        {t(dialog.finished ? "common:close" : "common:cancel")}
      </Button>
      {!dialog.finished && (
        <Button
          type="button"
          onClick={dialog.submit}
          disabled={dialog.busy || copy.name === "" || dialog.blocker !== null}
          data-testid="env-promote-confirm"
        >
          {t(dialog.actionLabel)}
        </Button>
      )}
    </>
  );
  return (
    <EditorSurface
      open
      onOpenChange={(open) => !open && onClose()}
      title={t("task:envPanelPromoteTitle", { key })}
      description={t("task:envPanelPromoteBinds", copy)}
      footer={footer}
      testId="env-promote-dialog"
    >
      <div className="space-y-1">
        <Label htmlFor="env-promote-name">{t("settings:name")}</Label>
        <Input
          id="env-promote-name"
          value={dialog.secretName}
          onChange={(event) => dialog.setSecretName(event.target.value)}
          autoComplete="off"
          data-testid="env-promote-name"
        />
      </div>
      <SecretsOwnershipFields
        ownerKind={dialog.ownerKind}
        usePolicy={dialog.usePolicy}
        canCreateShared={props.canCreateShared}
        canCreatePersonal={props.canCreatePersonal}
        editing={false}
        editingShared={false}
        onOwnerKindChange={(kind) =>
          dialog.setOwnerKind(kind === "workspace" ? "workspace" : "user")
        }
        onUsePolicyChange={dialog.setUsePolicy}
      />
      <Label className="flex items-center gap-2 font-normal pointer-coarse:min-h-11">
        <Checkbox
          checked={dialog.removeFromFile}
          onCheckedChange={(checked) => dialog.setRemoveFromFile(checked === true)}
          data-testid="env-promote-remove"
        />
        {t("task:envPanelPromoteRemove", copy)}
      </Label>
      <PromoteNotices dialog={dialog} copy={copy} />
    </EditorSurface>
  );
}
