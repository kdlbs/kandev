"use client";

import { useTranslation } from "react-i18next";
import { useAppStore } from "@/components/state-provider";
import { Button } from "@kandev/ui/button";
import { Input } from "@kandev/ui/input";
import { Label } from "@kandev/ui/label";
import { Textarea } from "@kandev/ui/textarea";
import { SecretsOwnershipFields } from "@/components/settings/secrets-shared-fields";
import Link from "@/components/routing/app-link";
import type { SecretListItem } from "@/lib/types/http-secrets";
import { EditorSurface } from "./environment-editor-surface";
import { useWorkspaceSecretEditor } from "./use-workspace-secret-editor";

type WorkspaceSecretEditorProps = {
  workspaceId: string;
  canCreateShared: boolean;
  canCreatePersonal: boolean;
  repositoryName?: string;
  bindingKey?: string;
  onClose: () => void;
  onSaved: (secret: SecretListItem) => void;
};

type WorkspaceSecretEditorState = ReturnType<typeof useWorkspaceSecretEditor>;

function WorkspaceSecretContext({
  props,
  workspaceName,
}: {
  props: WorkspaceSecretEditorProps;
  workspaceName: string | undefined;
}) {
  const { t } = useTranslation();
  return (
    <>
      <p className="text-xs text-muted-foreground" data-testid="env-secret-scope">
        {t("task:envPanelBindingScope", { scope: t("workspaces:workspaceSecretScope") })}
      </p>
      <div className="space-y-1 text-xs text-muted-foreground">
        <p data-testid="env-secret-workspace">
          {t("task:envPanelBindingWorkspace", {
            workspace: workspaceName ?? t("task:envPanelBindingWorkspaceUnavailable"),
          })}
        </p>
        {props.repositoryName && (
          <p data-testid="env-secret-repository">
            {t("task:envPanelBindingRepository", { repository: props.repositoryName })}
          </p>
        )}
        <p data-testid="env-secret-key">
          {props.bindingKey
            ? t("task:envPanelBindingKey", { key: props.bindingKey })
            : t("task:envPanelBindingKeyUnset")}
        </p>
      </div>
    </>
  );
}

function WorkspaceSecretInputs({
  editor,
  props,
}: {
  editor: WorkspaceSecretEditorState;
  props: WorkspaceSecretEditorProps;
}) {
  const { t } = useTranslation();
  return (
    <>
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
          rows={2}
          className="resize-y font-mono text-sm"
          data-testid="env-secret-value"
        />
      </div>
      <div className="space-y-2">
        <WorkspaceSecretOwnership editor={editor} props={props} />
      </div>
    </>
  );
}

function WorkspaceSecretOwnership({
  editor,
  props,
}: {
  editor: WorkspaceSecretEditorState;
  props: WorkspaceSecretEditorProps;
}) {
  const { t } = useTranslation();
  return (
    <>
      <p className="text-xs text-muted-foreground" data-testid="env-secret-owner">
        {t("task:envPanelBindingOwner", {
          owner: t(
            editor.ownerKind === "workspace"
              ? "settings:secretOwnerShared"
              : "settings:secretOwnerPersonal",
          ),
        })}
      </p>
      {editor.ownerKind === "workspace" && (
        <p className="text-xs text-muted-foreground" data-testid="env-secret-use-policy">
          {t("task:envPanelBindingUsePolicy", {
            policy: t(
              editor.usePolicy === "collaborators"
                ? "settings:sharedSecretOwnerAndCollaborators"
                : "settings:sharedSecretOwnerOnly",
            ),
          })}
        </p>
      )}
      <SecretsOwnershipFields
        ownerKind={editor.ownerKind}
        usePolicy={editor.usePolicy}
        canCreateShared={props.canCreateShared}
        canCreatePersonal={props.canCreatePersonal}
        editing={false}
        editingShared={false}
        onOwnerKindChange={(kind) =>
          editor.setOwnerKind(kind === "workspace" ? "workspace" : "user")
        }
        onUsePolicyChange={editor.setUsePolicy}
      />
    </>
  );
}

function WorkspaceSecretFeedback({
  editor,
  onClose,
}: {
  editor: WorkspaceSecretEditorState;
  onClose: () => void;
}) {
  const { t } = useTranslation();
  return (
    <>
      {editor.confirming && (
        <p
          className="rounded-md border border-amber-500/40 bg-amber-500/10 p-2 text-xs"
          role="alert"
        >
          {t("task:envPanelConfirmShared")}
        </p>
      )}
      {editor.error && (
        <p className="text-xs text-destructive" role="alert">
          {editor.error}
        </p>
      )}
      {editor.creationUncertain && (
        <Link
          href="/settings/secrets"
          onClick={onClose}
          className="text-sm underline underline-offset-2"
          data-testid="env-secret-open-settings"
        >
          {t("task:envPanelReviewSecrets")}
        </Link>
      )}
    </>
  );
}

/** Create a Workspace-scoped secret from a repository binding flow. */
export function WorkspaceSecretEditor(props: WorkspaceSecretEditorProps) {
  const { t } = useTranslation();
  const workspaceName = useAppStore(
    (state) => state.workspaces.items.find((item) => item.id === props.workspaceId)?.name,
  );
  const editor = useWorkspaceSecretEditor({
    ...props,
    defaultOwnerKind: props.canCreatePersonal ? "user" : "workspace",
  });
  const footer = (
    <>
      {!editor.creationUncertain && (
        <Button
          type="button"
          variant="ghost"
          onClick={editor.confirming ? editor.cancelConfirm : props.onClose}
          disabled={editor.busy}
        >
          {t("common:cancel")}
        </Button>
      )}
      <Button
        type="button"
        onClick={editor.save}
        disabled={!editor.canSave}
        data-testid="env-secret-save"
      >
        {t(editor.confirming ? "common:confirm" : "common:save")}
      </Button>
    </>
  );
  return (
    <EditorSurface
      open
      onOpenChange={(open) => !open && !editor.creationUncertain && props.onClose()}
      title={t("settings:addSecret")}
      description={
        <span data-testid="env-secret-impact">{t("task:envPanelImpactWorkspaceSecret")}</span>
      }
      footer={footer}
      testId="env-secret-editor"
    >
      <WorkspaceSecretContext props={props} workspaceName={workspaceName} />
      <WorkspaceSecretInputs editor={editor} props={props} />
      <WorkspaceSecretFeedback editor={editor} onClose={props.onClose} />
    </EditorSurface>
  );
}
