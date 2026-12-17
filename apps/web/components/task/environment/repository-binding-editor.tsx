"use client";

import { useTranslation } from "react-i18next";
import type { TFunction } from "i18next";
import { Button } from "@kandev/ui/button";
import { Input } from "@kandev/ui/input";
import { Label } from "@kandev/ui/label";
import { Select, SelectContent, SelectItem, SelectTrigger, SelectValue } from "@kandev/ui/select";
import { useAppStore } from "@/components/state-provider";
import { secretLabel } from "@/components/settings/repository-secret-bindings";
import { useWorkspaceSecretOptions } from "@/hooks/domains/settings/use-workspace-secret-options";
import type { RepositorySecretBinding } from "@/lib/types/http";
import type { SecretListItem } from "@/lib/types/http-secrets";
import type { TaskEnvironmentSourceDisposition } from "@/lib/types/task-environment";
import { EditorSurface } from "./environment-editor-surface";
import { ConflictBadge } from "./environment-row";
import { BindingImpact } from "./environment-binding-group";
import { useBindingEditor, type BindingEditorTarget } from "./use-binding-editor";

type RepositoryBindingEditorProps = {
  sessionId: string;
  workspaceId: string | null;
  target: BindingEditorTarget;
  activeSessions: number | undefined;
  canCreateSecret: boolean;
  initialDraft?: {
    key: string;
    secretId: string;
    createdSecretId?: string;
    createdSecret?: SecretListItem;
  };
  onCreateSecret: (draft: { key: string; secretId: string }) => void;
  onClose: () => void;
  onCloseAutoFocus: (event: Event) => void;
  onSaved: () => void;
};

function SecretSelect({
  items,
  value,
  disabled,
  onChange,
}: {
  items: SecretListItem[];
  value: string;
  disabled: boolean;
  onChange: (id: string) => void;
}) {
  const { t } = useTranslation();
  return (
    <Select value={value || undefined} onValueChange={onChange} disabled={disabled}>
      <SelectTrigger
        id="env-binding-secret"
        className="w-full"
        disabled={disabled}
        data-testid="env-binding-secret"
      >
        <SelectValue placeholder={t("workspaces:selectEnvironmentSecret")} />
      </SelectTrigger>
      <SelectContent position="popper" className="max-w-[calc(100vw-2rem)]">
        {items.map((secret) => (
          <SelectItem key={secret.id} value={secret.id} className="pointer-coarse:min-h-11">
            {secretLabel(t, secret)}
          </SelectItem>
        ))}
      </SelectContent>
    </Select>
  );
}

function originLabel(t: TFunction, source: { kind: string; name?: string }) {
  if (source.kind === "repository") {
    return t("task:envPanelOriginRepository", { name: source.name ?? "" });
  }
  if (source.kind === "executor_profile") return t("task:envPanelOriginExecutorProfile");
  if (source.kind === "agent_profile") return t("task:envPanelOriginAgentProfile");
  return t("task:envPanelOriginOther");
}

const DISPOSITION_LABELS: Record<TaskEnvironmentSourceDisposition, string> = {
  selected: "task:envPanelDispositionSelected",
  excluded: "task:envPanelDispositionExcluded",
  overridden: "task:envPanelDispositionOverridden",
  conflicting: "task:envPanelDispositionConflicting",
};

type BindingEditorState = ReturnType<typeof useBindingEditor>;

function saveButtonLabel(t: TFunction, editor: BindingEditorState): string {
  if (editor.partialFailure) return t("task:envPanelRetryBinding");
  if (editor.saveReviewed) return t("task:envPanelSaveAnyway");
  return t("common:save");
}

function selectedSecretOwnerLabel(t: TFunction, secret: SecretListItem): string {
  if (secret.owner_kind === "workspace") return t("settings:secretOwnerShared");
  if (secret.owner_kind === "org") return t("settings:orgSecretOwner");
  return t("settings:secretOwnerPersonal");
}

function selectedSecretScopeLabel(t: TFunction, secret: SecretListItem): string {
  return secret.scope === "workspace"
    ? t("workspaces:workspaceSecretScope")
    : t("workspaces:globalSecretScope");
}

function selectedSecretPolicyLabel(t: TFunction, secret: SecretListItem): string {
  return secret.use_policy === "collaborators"
    ? t("settings:sharedSecretOwnerAndCollaborators")
    : t("settings:sharedSecretOwnerOnly");
}

function BindingEditorFooter({
  editor,
  canSave,
  onClose,
  t,
}: {
  editor: BindingEditorState;
  canSave: boolean;
  onClose: () => void;
  t: TFunction;
}) {
  return (
    <>
      {editor.binding && (
        <Button
          type="button"
          variant="ghost"
          className="mr-auto text-destructive"
          disabled={editor.busy}
          onClick={() => void editor.remove()}
          data-testid="env-binding-remove"
        >
          {t(editor.removeReviewed ? "task:envPanelRemoveAnyway" : "task:envPanelRemoveBinding")}
        </Button>
      )}
      <Button type="button" variant="ghost" onClick={onClose} disabled={editor.busy}>
        {t("common:cancel")}
      </Button>
      <Button
        type="button"
        onClick={() => void editor.save()}
        disabled={!canSave}
        data-testid="env-binding-save"
      >
        <span data-testid={editor.partialFailure ? "env-binding-partial-retry" : undefined}>
          {saveButtonLabel(t, editor)}
        </span>
      </Button>
    </>
  );
}

function BindingSecretMetadata({
  selectedSecret,
  loading,
  failed,
  t,
}: {
  selectedSecret: SecretListItem | undefined;
  loading: boolean;
  failed: boolean;
  t: TFunction;
}) {
  if (selectedSecret) {
    return (
      <div className="space-y-1 text-xs text-muted-foreground">
        <p data-testid="env-binding-owner">
          {t("task:envPanelBindingOwner", { owner: selectedSecretOwnerLabel(t, selectedSecret) })}
        </p>
        <p data-testid="env-binding-scope">
          {t("task:envPanelBindingScope", { scope: selectedSecretScopeLabel(t, selectedSecret) })}
          {selectedSecret.owner_kind === "workspace" && (
            <span>
              {" "}
              {t("task:envPanelBindingUsePolicy", {
                policy: selectedSecretPolicyLabel(t, selectedSecret),
              })}
            </span>
          )}
        </p>
      </div>
    );
  }
  if (!loading && !failed) return null;
  return (
    <p className="text-xs text-muted-foreground" role="status" data-testid="env-binding-scope">
      {t("task:envPanelBindingMetadataUnavailable")}
    </p>
  );
}

function BindingEditorFields({
  editor,
  workspaceName,
  canCreateSecret,
  options,
  selectedSecret,
  secretsLoading,
  secretsFailed,
  onCreateSecret,
  t,
}: {
  editor: BindingEditorState;
  workspaceName: string | undefined;
  canCreateSecret: boolean;
  options: SecretListItem[];
  selectedSecret: SecretListItem | undefined;
  secretsLoading: boolean;
  secretsFailed: boolean;
  onCreateSecret: (draft: { key: string; secretId: string }) => void;
  t: TFunction;
}) {
  return (
    <>
      <div className="space-y-1">
        <Label htmlFor="env-binding-key">{t("workspaces:environmentSecretKey")}</Label>
        <Input
          id="env-binding-key"
          value={editor.key}
          disabled={editor.busy}
          onChange={(event) => editor.edit({ key: event.target.value })}
          className="font-mono"
          autoComplete="off"
          data-testid="env-binding-key"
        />
      </div>
      <p className="text-xs text-muted-foreground" data-testid="env-binding-workspace">
        {t("task:envPanelBindingWorkspace", {
          workspace: workspaceName ?? t("task:envPanelBindingWorkspaceUnavailable"),
        })}
      </p>
      <div className="space-y-1">
        <div className="flex items-center justify-between gap-2">
          <Label htmlFor="env-binding-secret">{t("task:envPanelBindingSecret")}</Label>
          {canCreateSecret && !editor.createdSecretPending && (
            <Button
              type="button"
              variant="link"
              size="sm"
              onClick={() => void editor.createSecret(onCreateSecret)}
              disabled={editor.busy}
              className="h-7 px-1 text-xs pointer-coarse:min-h-11"
              data-testid="env-binding-create-secret"
            >
              {t(
                editor.createSecretReviewed
                  ? "task:envPanelCreateSecretAnyway"
                  : "settings:addSecret",
              )}
            </Button>
          )}
        </div>
        <SecretSelect
          items={options}
          value={editor.secretId}
          disabled={editor.busy}
          onChange={(secretId) => editor.edit({ secretId })}
        />
      </div>
      <BindingSecretMetadata
        selectedSecret={selectedSecret}
        loading={secretsLoading}
        failed={secretsFailed}
        t={t}
      />
    </>
  );
}

function BindingConflictPreview({ editor, t }: { editor: BindingEditorState; t: TFunction }) {
  if (!editor.conflict) return null;
  return (
    <div className="space-y-1 text-xs" role="alert" data-testid="env-binding-conflict">
      <ConflictBadge origins={editor.conflict} />
      <p className="text-destructive">{t("task:envPanelConflictNotice")}</p>
      {editor.previewSources.map((source, index) => (
        <p
          key={`${source.key}:${source.origin.kind}:${source.origin.name ?? ""}:${index}`}
          className="flex items-center justify-between gap-2"
          data-testid="env-binding-preview-source"
        >
          <span>
            {source.key}: {originLabel(t, source.origin)}
          </span>
          <span>{t(DISPOSITION_LABELS[source.disposition])}</span>
        </p>
      ))}
    </div>
  );
}

function LatestBindingReview({
  bindings,
  options,
  t,
}: {
  bindings: RepositorySecretBinding[] | null;
  options: SecretListItem[];
  t: TFunction;
}) {
  if (!bindings) return null;
  return (
    <div
      className="max-h-32 space-y-1 overflow-y-auto rounded border border-border p-2 text-xs"
      data-testid="env-binding-latest-review"
    >
      <p className="text-muted-foreground">{t("task:envPanelLatestBindingsHeading")}</p>
      {bindings.length === 0 ? (
        <p>{t("task:envPanelNoBindings")}</p>
      ) : (
        bindings.map((binding) => {
          const secret = options.find((item) => item.id === binding.secret_id);
          return (
            <p key={binding.key} className="flex justify-between gap-2">
              <code className="font-mono">{binding.key}</code>
              <span className="truncate">
                {secret ? secretLabel(t, secret) : t("task:envPanelBindingMetadataUnavailable")}
              </span>
            </p>
          );
        })
      )}
    </div>
  );
}

function BindingEditorFeedback({
  editor,
  onCreateSecret,
  t,
}: {
  editor: BindingEditorState;
  onCreateSecret: (draft: { key: string; secretId: string }) => void;
  t: TFunction;
}) {
  return (
    <>
      {editor.previewUnavailable && (
        <div
          className="flex items-center justify-between gap-2 text-xs"
          role="status"
          data-testid="env-binding-preview-unavailable"
        >
          <span>{t("task:envPanelPreviewUnavailable")}</span>
          <Button
            type="button"
            variant="outline"
            size="sm"
            disabled={editor.busy}
            onClick={() => void editor.retryPreview(onCreateSecret)}
            data-testid="env-binding-preview-retry"
          >
            {t("task:envPanelRetryPreview")}
          </Button>
        </div>
      )}
      {(editor.stale || editor.uncertain) && (
        <Button
          type="button"
          variant="outline"
          size="sm"
          disabled={editor.busy}
          onClick={() => void editor.reloadLatest()}
          data-testid="env-binding-stale-reload"
        >
          {t("task:envPanelReloadLatest")}
        </Button>
      )}
      {editor.error && (
        <p className="text-xs text-destructive" role="alert">
          {editor.error}
        </p>
      )}
    </>
  );
}

/** Add, replace, or remove one environment binding of an attached repository. */
export function RepositoryBindingEditor({
  sessionId,
  workspaceId,
  target,
  activeSessions,
  canCreateSecret,
  initialDraft,
  onCreateSecret,
  onClose,
  onCloseAutoFocus,
  onSaved,
}: RepositoryBindingEditorProps) {
  const { t } = useTranslation();
  const workspaceName = useAppStore(
    (state) => state.workspaces.items.find((item) => item.id === workspaceId)?.name,
  );
  const editor = useBindingEditor({
    sessionId,
    workspaceId,
    target,
    canCreateSecret,
    initialDraft,
    onSaved,
  });
  const {
    items: secretOptions,
    loading: secretsLoading,
    failed: secretsFailed,
  } = useWorkspaceSecretOptions(workspaceId ?? undefined);
  const options =
    initialDraft?.createdSecret &&
    !secretOptions.some((secret) => secret.id === initialDraft.createdSecret?.id)
      ? [...secretOptions, initialDraft.createdSecret]
      : secretOptions;
  const selectedSecret = options.find((secret) => secret.id === editor.secretId);
  const canSave =
    editor.key.trim() !== "" &&
    editor.secretId !== "" &&
    !editor.busy &&
    !editor.previewUnavailable;
  const footer = <BindingEditorFooter editor={editor} canSave={canSave} onClose={onClose} t={t} />;
  return (
    <EditorSurface
      open
      onOpenChange={(open) => !open && onClose()}
      title={t(editor.binding ? "task:envPanelEditBinding" : "task:envPanelAddBinding")}
      description={
        <BindingImpact
          repositoryName={target.repositoryName}
          activeSessions={activeSessions}
          testId="env-binding-impact"
        />
      }
      footer={footer}
      testId="env-binding-editor"
      onCloseAutoFocus={onCloseAutoFocus}
    >
      <BindingEditorFields
        editor={editor}
        workspaceName={workspaceName}
        canCreateSecret={canCreateSecret}
        options={options}
        selectedSecret={selectedSecret}
        secretsLoading={secretsLoading}
        secretsFailed={secretsFailed}
        onCreateSecret={onCreateSecret}
        t={t}
      />
      <BindingConflictPreview editor={editor} t={t} />
      <LatestBindingReview bindings={editor.latestReviewBindings} options={options} t={t} />
      <BindingEditorFeedback editor={editor} onCreateSecret={onCreateSecret} t={t} />
    </EditorSurface>
  );
}
