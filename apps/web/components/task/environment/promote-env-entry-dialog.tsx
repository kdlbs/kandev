"use client";

import { useState } from "react";
import { useTranslation } from "react-i18next";
import { Button } from "@kandev/ui/button";
import { Checkbox } from "@kandev/ui/checkbox";
import { Input } from "@kandev/ui/input";
import { Label } from "@kandev/ui/label";
import { SecretsOwnershipFields } from "@/components/settings/secrets-shared-fields";
import type { SharedSecretUsePolicy } from "@/lib/types/http-secrets";
import { EditorSurface } from "./environment-editor-surface";
import { defaultSecretName, usePromoteEnvEntry, type PromoteTarget } from "./use-promote-env-entry";

const OUTCOME_COPY: Record<string, string> = {
  already_bound: "task:envPanelPromoteAlreadyBound",
  invalid: "task:envPanelInvalidKey",
  binding_failed: "task:envPanelPromoteBindingFailed",
  file_failed: "task:envPanelPromoteFileFailed",
  failed: "task:envPanelPromoteFailed",
};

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

/** Moves an env file entry into a Workspace secret bound on the file's repository. */
export function PromoteEnvEntryDialog(props: PromoteDialogProps) {
  const { t } = useTranslation();
  const { target, onClose } = props;
  const key = target.entry.key;
  const [secretName, setSecretName] = useState(defaultSecretName(key, target.repositoryName));
  const [ownerKind, setOwnerKind] = useState<"user" | "workspace">(
    props.canCreatePersonal ? "user" : "workspace",
  );
  const [usePolicy, setUsePolicy] = useState<SharedSecretUsePolicy>("owner");
  const [confirmingShared, setConfirmingShared] = useState(false);
  const [removeFromFile, setRemoveFromFile] = useState(true);
  const promotion = usePromoteEnvEntry(props);
  const copy = { key, repository: target.repositoryName, file: target.file.path };
  const finished = promotion.outcome === "file_failed";
  const footer = (
    <>
      <Button type="button" variant="ghost" onClick={finished ? props.onDone : onClose}>
        {t(finished ? "common:close" : "common:cancel")}
      </Button>
      {!finished && (
        <Button
          type="button"
          onClick={() => {
            if (ownerKind === "workspace" && !confirmingShared) {
              setConfirmingShared(true);
              return;
            }
            void promotion.promote({ secretName, ownerKind, usePolicy, removeFromFile });
          }}
          disabled={promotion.busy || secretName.trim() === ""}
          data-testid="env-promote-confirm"
        >
          {t(confirmingShared ? "common:confirm" : "task:envPanelPromoteAction")}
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
          value={secretName}
          onChange={(event) => setSecretName(event.target.value)}
          autoComplete="off"
          data-testid="env-promote-name"
        />
      </div>
      <SecretsOwnershipFields
        ownerKind={ownerKind}
        usePolicy={usePolicy}
        canCreateShared={props.canCreateShared}
        canCreatePersonal={props.canCreatePersonal}
        editing={false}
        editingShared={false}
        onOwnerKindChange={(kind) => {
          setOwnerKind(kind === "workspace" ? "workspace" : "user");
          setConfirmingShared(false);
        }}
        onUsePolicyChange={setUsePolicy}
      />
      <Label className="flex items-center gap-2 font-normal pointer-coarse:min-h-11">
        <Checkbox
          checked={removeFromFile}
          onCheckedChange={(checked) => setRemoveFromFile(checked === true)}
          data-testid="env-promote-remove"
        />
        {t("task:envPanelPromoteRemove", copy)}
      </Label>
      <p className="text-xs text-muted-foreground">{t("task:envPanelPromoteEffect", copy)}</p>
      {confirmingShared && (
        <p
          className="rounded-md border border-amber-500/40 bg-amber-500/10 p-2 text-xs"
          role="alert"
        >
          {t("task:envPanelConfirmShared")}
        </p>
      )}
      {promotion.outcome && promotion.outcome !== "done" && (
        <p className="text-xs text-destructive" role="alert" data-testid="env-promote-outcome">
          {t(OUTCOME_COPY[promotion.outcome], copy)}
        </p>
      )}
    </EditorSurface>
  );
}
