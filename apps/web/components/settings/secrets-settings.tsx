"use client";

import { SettingsPageHeader } from "@/components/settings/settings-typography";
import { useEffect, useRef, useState, type RefObject } from "react";
import { useTranslation } from "react-i18next";
import type { TFunction } from "i18next";
import { Button } from "@kandev/ui/button";
import { SettingsPageTemplate } from "@/components/settings/settings-page-template";
import { SettingsDialog } from "@/components/settings/settings-dialog";
import { SettingsOperationError } from "@/components/settings/settings-error";
import { settingsActionClassName } from "@/components/settings/settings-control";
import { WorkspaceSectionHeader } from "@/components/settings/workspaces/workspace-section-header";
import { useAppStore } from "@/components/state-provider";
import type { SecretListItem, SecretScope } from "@/lib/types/http-secrets";
import { useWorkspaceResourceManagement } from "@/hooks/domains/workspace/use-workspace-resource-management";
import { SecretForm, defaultFormState, type SecretFormState } from "./secret-form";
import { SecretsShareConfirmation } from "./secrets-share-confirmation";
import { LLMProxyHandlesGroup } from "./llm-proxy-handles-group";
import { SecretListItemRow } from "./secrets-list-item-row";
import { SecretDeleteConflictDialog } from "./secrets-delete-dialog";
import { CopyMoveSecretDialog, type CopyMoveMode } from "./copy-move-secret-dialog";
import { SecretsUsageDialog } from "./secrets-usage-dialog";
import {
  getSecretDraftMeta,
  getSecretEditState,
  useSecretsActions,
  useSecretsState,
  type SecretsSettingsActions,
  type SecretsSettingsState,
} from "./secrets-settings-state";

export { getSecretDraftMeta } from "./secrets-settings-state";

type SecretsSettingsProps = {
  scope?: SecretScope;
  workspaceId?: string;
  initialItems?: SecretListItem[];
};

/** Returns the settings title for the given secret scope. */
function secretScopeTitle(t: TFunction, scope: SecretScope) {
  return scope === "workspace" ? t("settings:secrets") : t("settings:globalSecrets");
}

/** Returns the settings description for the given secret scope. */
function secretScopeDescription(t: TFunction, scope: SecretScope) {
  return scope === "workspace"
    ? t("settings:workspaceSecretsDescription")
    : t("settings:manageApiKeysAndCredentialsSecrets");
}

/** Returns the reason a dirty draft cannot be saved, or undefined when it can. */
function secretDraftInvalidReason(
  t: TFunction,
  showCreate: boolean,
  isDirty: boolean,
  isValid: boolean,
) {
  if (!isDirty || isValid) return undefined;
  return showCreate
    ? t("settings:aSecretNameAndValueAreRequired")
    : t("settings:aSecretNameIsRequired");
}

type SecretsSettingsBodyProps = {
  scope: SecretScope;
  workspaceId?: string;
  canCreateShared: boolean;
  canCreateOrg: boolean;
  canManageSecrets: boolean;
  state: SecretsSettingsState;
  actions: SecretsSettingsActions;
  edit: ReturnType<typeof getSecretEditState>;
  shareTriggerRef: RefObject<HTMLButtonElement | null>;
  onFormChange: (patch: Partial<SecretFormState>) => void;
  canManageDraft: boolean;
};

/** Renders loading/empty states and the secret rows for the current scope. */
function SecretsListSection({
  state,
  actions,
  workspaceId,
  isBusy,
}: {
  state: SecretsSettingsState;
  actions: SecretsSettingsActions;
  workspaceId?: string;
  isBusy: boolean;
}) {
  const { t } = useTranslation();
  const { loaded, editingId, showCreate, deleteTarget, deleteReferences, items } = state;
  return (
    <div className="space-y-3">
      {state.failed && (
        <p role="alert" className="text-sm text-destructive">
          {t("settings:orgSecretLoadFailed")}
        </p>
      )}
      {!loaded && (
        <div className="rounded-lg border border-dashed border-border/70 p-6 text-sm text-muted-foreground">
          {t("settings:loadingSecrets")}
        </div>
      )}
      {loaded && !state.failed && items.length === 0 && !showCreate && (
        <div className="rounded-lg border border-dashed border-border/70 p-6 text-sm text-muted-foreground">
          {t("settings:noSecretsYet")}
        </div>
      )}
      {items
        .filter((secret) => secret.id !== editingId)
        .map((secret) => (
          <SecretListItemRow
            key={secret.id}
            secret={secret}
            workspaceId={workspaceId}
            onEdit={actions.startEditing}
            onDelete={actions.openDelete}
            onDeleteCancel={actions.closeDelete}
            onDeleteConfirm={actions.confirmDelete}
            onCopyMove={actions.openTransfer}
            onViewUsage={actions.openUsage}
            isBusy={isBusy}
            showCreate={showCreate}
            isDeleteConfirming={
              deleteTarget?.id === secret.id && (deleteReferences?.length ?? 0) === 0
            }
            isDeleteLoading={deleteTarget?.id === secret.id && deleteReferences === null}
            isDeleteBlocked={deleteTarget?.id === secret.id && Boolean(deleteReferences?.length)}
          />
        ))}
    </div>
  );
}

type SecretCreateDialogProps = {
  open: boolean;
  scope: SecretScope;
  canCreateShared: boolean;
  canCreatePersonal: boolean;
  canCreateOrg: boolean;
  canManageSecrets: boolean;
  canManageProtected: boolean;
  actions: SecretsSettingsActions;
};

function useSecretCreateDialog({
  open,
  scope,
  canCreatePersonal,
  canManageProtected,
  canManageSecrets,
  actions,
}: {
  open: boolean;
  scope: SecretScope;
  canCreatePersonal: boolean;
  canManageProtected: boolean;
  canManageSecrets: boolean;
  actions: SecretsSettingsActions;
}) {
  const { t } = useTranslation();
  const initial = (): SecretFormState => ({
    ...defaultFormState,
    ownerKind: canCreatePersonal ? "user" : "workspace",
  });
  const [formState, setFormState] = useState<SecretFormState>(initial);
  const [error, setError] = useState<string | null>(null);
  const [attempted, setAttempted] = useState(false);
  const [touched, setTouched] = useState({ name: false, value: false });
  const [shareOpen, setShareOpen] = useState(false);
  const shareTriggerRef = useRef<HTMLButtonElement>(null);

  useEffect(() => {
    if (!open) return;
    setFormState(initial());
    setError(null);
    setAttempted(false);
    setTouched({ name: false, value: false });
    setShareOpen(false);
    // Initial state depends on the permission props at the moment of opening.
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [open]);

  const patchForm = (patch: Partial<SecretFormState>) => {
    setFormState((previous) => ({ ...previous, ...patch }));
    setError(null);
  };
  const nameMissing = attempted || touched.name ? !formState.name.trim() : false;
  const valueMissing = attempted || touched.value ? !formState.value.trim() : false;
  const canManage =
    scope === "workspace" && formState.ownerKind === "user" ? canManageProtected : canManageSecrets;
  const disabled = actions.isBusy || !canManage;
  const handleSubmit = async () => {
    setAttempted(true);
    if (disabled || !formState.name.trim() || !formState.value.trim()) return;
    setError(null);
    try {
      await actions.createSecret({ ...formState, name: formState.name.trim() });
    } catch {
      setError(t("settings:secretCreateFailed"));
    }
  };
  return {
    initial,
    formState,
    patchForm,
    error,
    nameMissing,
    valueMissing,
    canManage,
    handleSubmit,
    shareOpen,
    setShareOpen,
    shareTriggerRef,
  };
}

function SecretCreateDialog({
  open,
  scope,
  canCreateShared,
  canCreatePersonal,
  canCreateOrg,
  canManageSecrets,
  canManageProtected,
  actions,
}: SecretCreateDialogProps) {
  const { t } = useTranslation();
  const state = useSecretCreateDialog({
    open,
    scope,
    canCreatePersonal,
    canManageProtected,
    canManageSecrets,
    actions,
  });
  const { formState, patchForm, error, nameMissing, valueMissing, canManage } = state;
  return (
    <>
      <SettingsDialog
        open={open}
        onOpenChange={(nextOpen) => {
          if (!nextOpen) actions.resetForm();
        }}
        title={t("settings:newSecret")}
        onSubmit={(event) => {
          event.preventDefault();
          void state.handleSubmit();
        }}
        error={error ? <SettingsOperationError title={error} /> : undefined}
        contentTestId="secret-create-dialog"
        footer={
          <>
            <Button
              type="button"
              variant="outline"
              className={settingsActionClassName("cursor-pointer")}
              disabled={actions.isBusy}
              onClick={actions.resetForm}
            >
              {t("settings:cancel")}
            </Button>
            <Button
              type="submit"
              className={settingsActionClassName("cursor-pointer")}
              disabled={actions.isBusy}
            >
              {t("settings:addSecret")}
            </Button>
          </>
        }
      >
        <SecretForm
          canManage={canManage}
          formState={formState}
          onFormChange={patchForm}
          onSubmit={() => undefined}
          onCancel={actions.resetForm}
          isValid={!nameMissing && !valueMissing}
          isBusy={actions.isBusy}
          submitLabel={t("settings:addSecret")}
          showActions={false}
          framed={false}
          fieldLayout
          baselineState={state.initial()}
          canCreateShared={canCreateShared}
          canCreatePersonal={canCreatePersonal}
          canCreateOrg={canCreateOrg}
          shareTriggerRef={state.shareTriggerRef}
          nameError={nameMissing ? t("settings:aSecretNameIsRequired") : undefined}
          valueError={valueMissing ? t("settings:aSecretValueIsRequired") : undefined}
          onUsePolicyChange={(policy) => {
            if (policy === "collaborators") state.setShareOpen(true);
            else patchForm({ usePolicy: policy });
          }}
        />
      </SettingsDialog>
      <SecretsShareConfirmation
        open={state.shareOpen}
        targetKey="new-secret"
        triggerRef={state.shareTriggerRef}
        onCancel={() => state.setShareOpen(false)}
        onConfirm={() => {
          patchForm({ usePolicy: "collaborators" });
          state.setShareOpen(false);
        }}
      />
    </>
  );
}

function startSecretCreation(
  actions: SecretsSettingsActions,
  _state: SecretsSettingsState,
  _canCreatePersonal: boolean,
) {
  actions.startCreate();
}

/** Renders the secrets list, create/edit forms, and delete dialog for the current scope. */
function SecretsSettingsBody({
  scope,
  workspaceId,
  canCreateShared,
  canCreateOrg,
  canManageSecrets,
  state,
  actions,
  edit,
  shareTriggerRef,
  onFormChange,
  canManageDraft,
  canManageProtected,
}: SecretsSettingsBodyProps & { canManageProtected: boolean }) {
  const { t } = useTranslation();
  const { editingId, showCreate, formState, items } = state;
  const { isValid, isBusy } = actions;
  const editingSecret = items.find((secret) => secret.id === editingId);
  const access = useWorkspaceResourceManagement(workspaceId);
  const canCreatePersonal = scope !== "workspace" || access.canManageProtected();
  const addAction = canManageSecrets && (
    <Button
      onClick={() => startSecretCreation(actions, state, canCreatePersonal)}
      disabled={isBusy || Boolean(editingId) || showCreate}
    >
      {t("settings:addSecret")}
    </Button>
  );
  const body = (
    <>
      {editingId && (
        <SecretForm
          canManage={canManageDraft}
          title={t("settings:editSecret")}
          formState={formState}
          onFormChange={onFormChange}
          onSubmit={actions.handleUpdate}
          onCancel={actions.resetForm}
          isValid={isValid}
          isBusy={isBusy}
          submitLabel={t("settings:saveChanges")}
          showSubmit={false}
          baselineState={edit.baseline}
          editing
          editingShared={editingSecret?.owner_kind === "workspace"}
          shareTriggerRef={shareTriggerRef}
          onUsePolicyChange={actions.requestUsePolicyChange}
        />
      )}
      <SecretsListSection
        state={state}
        actions={actions}
        workspaceId={workspaceId}
        isBusy={isBusy}
      />
      {scope === "workspace" && workspaceId && <LLMProxyHandlesGroup workspaceId={workspaceId} />}
      <SecretCreateDialog
        open={showCreate}
        scope={scope}
        canCreateShared={canCreateShared}
        canCreatePersonal={canCreatePersonal}
        canCreateOrg={canCreateOrg}
        canManageSecrets={canManageSecrets}
        canManageProtected={canManageProtected}
        actions={actions}
      />
    </>
  );
  const description = secretScopeDescription(t, scope);
  if (scope === "workspace") {
    return (
      <section className="min-w-0 space-y-4" data-testid="secrets-settings-body">
        <WorkspaceSectionHeader tab="secrets" description={description} action={addAction} />
        {body}
      </section>
    );
  }
  return (
    <section className="min-w-0 space-y-6" data-testid="secrets-settings-body">
      <SettingsPageHeader
        title={secretScopeTitle(t, scope)}
        description={description}
        actions={addAction}
      />
      {body}
    </section>
  );
}

/** Renders the page-template wrapper with dirty-state handling for the secrets panel. */
function SecretsSettingsContent({
  scope,
  workspaceId,
  canCreateShared,
  canCreateOrg,
  canManageSecrets,
  state,
  actions,
}: {
  scope: SecretScope;
  workspaceId?: string;
  canCreateShared: boolean;
  canCreateOrg: boolean;
  canManageSecrets: boolean;
  state: SecretsSettingsState;
  actions: SecretsSettingsActions;
}) {
  const { t } = useTranslation();
  const { editingId, formState, setFormState, items } = state;
  const { isValid } = actions;
  const shareTriggerRef = useRef<HTMLButtonElement>(null);
  const { edit, isDirty, revision } = getSecretDraftMeta(items, editingId, false, formState);
  const invalidReason = secretDraftInvalidReason(t, false, isDirty, isValid);
  const access = useWorkspaceResourceManagement(workspaceId);
  const editingSecret = items.find((secret) => secret.id === editingId);
  const canManageProtected = scope !== "workspace" || access.canManageProtected();
  let canManageDraft = canManageSecrets;
  if (scope === "workspace" && editingId) canManageDraft = access.canManage(editingSecret);
  useEffect(() => {
    if (!canManageDraft && state.shareConfirmationOpen) actions.cancelShareConfirmation();
  }, [canManageDraft, state.shareConfirmationOpen, actions.cancelShareConfirmation]);

  /** Applies a partial form patch to the draft state. */
  const onFormChange = (patch: Partial<SecretFormState>) =>
    setFormState((prev) => ({ ...prev, ...patch }));

  return (
    <SettingsPageTemplate
      title={secretScopeTitle(t, scope)}
      description={secretScopeDescription(t, scope)}
      showPageChrome={false}
      contentFrame="none"
      isDirty={isDirty}
      saveStatus="idle"
      saveId={`secrets-${scope}-item-draft`}
      saveRevision={revision}
      canSave={canManageDraft && (!isDirty || isValid)}
      invalidReason={invalidReason}
      onSave={actions.handleUpdate}
      onDiscard={actions.resetForm}
    >
      <SecretsSettingsBody
        scope={scope}
        workspaceId={workspaceId}
        canCreateShared={canCreateShared}
        canCreateOrg={canCreateOrg}
        canManageSecrets={canManageSecrets}
        canManageDraft={canManageDraft}
        canManageProtected={canManageProtected}
        state={state}
        actions={actions}
        edit={edit}
        shareTriggerRef={shareTriggerRef}
        onFormChange={onFormChange}
      />
      <SecretDeleteConflictDialog
        secret={state.deleteReferences?.length ? state.deleteTarget : null}
        references={state.deleteReferences ?? []}
        onClose={actions.closeDelete}
      />
      <SecretsShareConfirmation
        open={canManageDraft && state.shareConfirmationOpen}
        targetKey={editingId ?? workspaceId ?? ""}
        triggerRef={shareTriggerRef}
        onCancel={actions.cancelShareConfirmation}
        onConfirm={actions.confirmShareConfirmation}
      />
      <SecretsUsageDialog
        secret={state.usageTarget}
        workspaceId={workspaceId}
        open={state.usageOpen}
        triggerRef={state.usageTriggerRef}
        onClose={actions.closeUsage}
      />
    </SettingsPageTemplate>
  );
}

/** Renders the full secrets settings panel: state, actions, and the copy/move dialog. */
export function SecretsSettings({
  scope = "global",
  workspaceId,
  initialItems,
}: SecretsSettingsProps) {
  const { t } = useTranslation();
  const state = useSecretsState(scope, workspaceId, initialItems);
  const actions = useSecretsActions(state);
  const globalAdd = useAppStore((s) => s.addSecret);
  const workspaceNames = useAppStore((s) => s.workspaces.items);
  const auth = useAppStore((state) => state.auth);
  const canCreateOrg =
    scope === "global" &&
    auth?.mode === "enabled" &&
    auth.authenticated &&
    auth.user?.status === "active" &&
    auth.user.role === "admin";
  const authMode = useAppStore((s) => s.auth?.mode ?? "disabled");
  const access = useWorkspaceResourceManagement(workspaceId);
  const canManageSecrets = scope !== "workspace" || access.canCreate;
  const canCreateShared = scope === "workspace" && authMode !== "disabled" && access.canCreate;

  /** Resolves the display origin token for a secret's source scope. */
  const originTokenFor = (secret: SecretListItem) =>
    secret.scope === "workspace"
      ? (workspaceNames.find((workspace) => workspace.id === secret.workspace_id)?.name ??
        secret.workspace_id ??
        "workspace")
      : t("settings:globalScope");

  // Route the transfer result by the RETURNED item's scope, never the page
  // scope: Global targets always land in the Global store (from any page),
  // workspace targets join the page's list only when the page is that
  // workspace, and a Move removes the source from the page's own list.
  /** Routes a completed transfer: adds the returned item to the right store and removes the source on move. */
  const handleTransferCompleted = (item: SecretListItem, mode: CopyMoveMode) => {
    if (!item.scope || item.scope === "global") {
      globalAdd(item);
    } else if (scope === "workspace" && workspaceId === item.workspace_id) {
      state.addSecret(item);
    }
    if (mode === "move" && state.transferTarget) {
      state.removeSecret(state.transferTarget.id);
    }
    actions.closeTransfer();
  };

  return (
    <>
      <SecretsSettingsContent
        scope={scope}
        workspaceId={workspaceId}
        canCreateShared={canCreateShared}
        canCreateOrg={canCreateOrg}
        canManageSecrets={canManageSecrets}
        state={state}
        actions={actions}
      />
      {state.transferTarget && (
        <CopyMoveSecretDialog
          secret={state.transferTarget}
          originToken={originTokenFor(state.transferTarget)}
          open={state.transferOpen}
          onClose={actions.closeTransfer}
          onCompleted={handleTransferCompleted}
        />
      )}
    </>
  );
}
