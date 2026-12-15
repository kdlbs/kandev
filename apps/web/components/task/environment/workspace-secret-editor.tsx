"use client";

import { useState } from "react";
import { useTranslation } from "react-i18next";
import { Button } from "@kandev/ui/button";
import { Input } from "@kandev/ui/input";
import { Label } from "@kandev/ui/label";
import { Textarea } from "@kandev/ui/textarea";
import { SecretsOwnershipFields } from "@/components/settings/secrets-shared-fields";
import { secretReferenceLabel } from "@/components/settings/secret-delete-error";
import { SecretDeleteConflictDialog } from "@/components/settings/secrets-delete-dialog";
import type { SecretListItem, SecretReference } from "@/lib/types/http-secrets";
import { EditorSurface } from "./environment-editor-surface";
import { useWorkspaceSecretEditor } from "./use-workspace-secret-editor";

type WorkspaceSecretEditorProps = {
  workspaceId: string;
  sessionId: string;
  taskEnvironmentId: string | null;
  secret: SecretListItem | null;
  boundToTask: boolean;
  canCreateShared: boolean;
  canCreatePersonal: boolean;
  onClose: () => void;
  onSaved: () => void;
};

function ReferenceSummary({
  references,
  failed,
  onRetry,
}: {
  references: SecretReference[] | null;
  failed: boolean;
  onRetry: () => void;
}) {
  const { t } = useTranslation();
  if (failed) {
    return (
      <div
        className="flex flex-wrap items-center gap-2 text-xs text-destructive"
        role="alert"
        data-testid="env-secret-references-failed"
      >
        <span>{t("task:envPanelSecretReferencesFailed")}</span>
        <Button type="button" variant="outline" size="sm" onClick={onRetry}>
          {t("task:retry")}
        </Button>
      </div>
    );
  }
  if (references === null) {
    return <p className="text-xs text-muted-foreground">{t("task:envPanelLoading")}</p>;
  }
  return (
    <div className="space-y-1 text-xs" data-testid="env-secret-references">
      <p className="font-medium">
        {t("task:envPanelSecretReferences", { count: references.length })}
      </p>
      {references.length > 0 && (
        <ul className="list-disc space-y-0.5 pl-4 text-muted-foreground">
          {references.map((reference, index) => (
            <li key={`${reference.kind}:${reference.id ?? index}:${reference.key ?? ""}`}>
              {secretReferenceLabel(reference, t)}
            </li>
          ))}
        </ul>
      )}
    </div>
  );
}

function ConfirmationText({ kind }: { kind: "shared" | "delete" | null }) {
  const { t } = useTranslation();
  if (!kind) return null;
  return (
    <p className="rounded-md border border-amber-500/40 bg-amber-500/10 p-2 text-xs" role="alert">
      {t(kind === "shared" ? "task:envPanelConfirmShared" : "task:envPanelConfirmDeleteSecret")}
    </p>
  );
}

type SecretEditorState = ReturnType<typeof useWorkspaceSecretEditor>;

function SecretEditorFooter({
  editor,
  editing,
  onClose,
  onRequestDelete,
}: {
  editor: SecretEditorState;
  editing: boolean;
  onClose: () => void;
  onRequestDelete: () => void;
}) {
  const { t } = useTranslation();
  const deleting = editor.confirming === "delete";
  return (
    <>
      {editing && !deleting && (
        <Button
          type="button"
          variant="ghost"
          className="mr-auto text-destructive"
          disabled={editor.busy || editor.references === null}
          onClick={onRequestDelete}
          data-testid="env-secret-delete"
        >
          {t("settings:deleteSecret")}
        </Button>
      )}
      <Button
        type="button"
        variant="ghost"
        onClick={editor.confirming ? editor.cancelConfirm : onClose}
        disabled={editor.busy}
      >
        {t("common:cancel")}
      </Button>
      {deleting ? (
        <Button
          type="button"
          variant="destructive"
          onClick={editor.confirmDelete}
          disabled={editor.busy}
          data-testid="env-secret-delete-confirm"
        >
          {t("settings:deleteSecret")}
        </Button>
      ) : (
        <Button
          type="button"
          onClick={editor.save}
          disabled={!editor.canSave}
          data-testid="env-secret-save"
        >
          {t(editor.confirming === "shared" ? "common:confirm" : "common:save")}
        </Button>
      )}
    </>
  );
}

/** Create, edit, or delete one Workspace secret of the task's workspace. */
export function WorkspaceSecretEditor(props: WorkspaceSecretEditorProps) {
  const { t } = useTranslation();
  const { secret, onClose } = props;
  const editor = useWorkspaceSecretEditor({
    ...props,
    defaultOwnerKind: props.canCreatePersonal ? "user" : "workspace",
  });
  const [conflictOpen, setConflictOpen] = useState(false);
  const requestDelete = () => {
    if ((editor.references?.length ?? 0) > 0) setConflictOpen(true);
    else editor.requestDelete();
  };
  const footer = (
    <SecretEditorFooter
      editor={editor}
      editing={secret !== null}
      onClose={onClose}
      onRequestDelete={requestDelete}
    />
  );
  return (
    <EditorSurface
      open
      onOpenChange={(open) => !open && onClose()}
      title={t(secret ? "settings:editSecret" : "settings:addSecret")}
      description={t("task:envPanelImpactWorkspaceSecret")}
      footer={footer}
      testId="env-secret-editor"
    >
      <div className="space-y-1">
        <Label htmlFor="env-secret-name">{t("settings:name")}</Label>
        <Input
          id="env-secret-name"
          value={editor.name}
          onChange={(event) => editor.setName(event.target.value)}
          autoComplete="off"
          data-testid="env-secret-name"
        />
      </div>
      <div className="space-y-1">
        <Label htmlFor="env-secret-value">{t("settings:secretValue")}</Label>
        <Textarea
          id="env-secret-value"
          value={editor.value}
          onChange={(event) => editor.setValue(event.target.value)}
          placeholder={secret ? t("task:envPanelKeepValue") : undefined}
          rows={2}
          className="resize-y font-mono text-sm"
          data-testid="env-secret-value"
        />
      </div>
      <SecretsOwnershipFields
        ownerKind={editor.ownerKind}
        usePolicy={editor.usePolicy}
        canCreateShared={props.canCreateShared}
        canCreatePersonal={props.canCreatePersonal}
        editing={secret !== null}
        editingShared={secret?.owner_kind === "workspace"}
        onOwnerKindChange={(kind) =>
          editor.setOwnerKind(kind === "workspace" ? "workspace" : "user")
        }
        onUsePolicyChange={editor.setUsePolicy}
      />
      {secret && (
        <ReferenceSummary
          references={editor.references}
          failed={editor.referencesFailed}
          onRetry={editor.retryReferences}
        />
      )}
      <ConfirmationText kind={editor.confirming} />
      {editor.error && (
        <p className="text-xs text-destructive" role="alert">
          {editor.error}
        </p>
      )}
      <SecretDeleteConflictDialog
        secret={conflictOpen ? secret : null}
        references={editor.references ?? []}
        onClose={() => setConflictOpen(false)}
      />
    </EditorSurface>
  );
}
