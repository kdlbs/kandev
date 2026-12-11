"use client";

import { SettingsSaveDeferredError } from "@/components/settings/settings-save-provider";
import { useEffect, useRef, type RefObject } from "react";
import { useTranslation } from "react-i18next";
import type { TFunction } from "i18next";
import { Button } from "@kandev/ui/button";
import { SettingsPageTemplate } from "@/components/settings/settings-page-template";
import { SettingsGroup } from "@/components/settings/settings-group";
import { WorkspaceSectionHeader } from "@/components/settings/workspaces/workspace-section-header";
import { useAppStore } from "@/components/state-provider";
import type { SecretListItem, SecretScope } from "@/lib/types/http-secrets";
import { useWorkspaceResourceManagement } from "@/hooks/domains/workspace/use-workspace-resource-management";
import { SecretForm, defaultFormState, type SecretFormState } from "./secret-form";
import { LLMProxyHandlesGroup } from "./llm-proxy-handles-group";
import { SecretListItemRow } from "./secrets-list-item-row";
import { SecretDeleteConflictDialog } from "./secrets-delete-dialog";
import { CopyMoveSecretDialog, type CopyMoveMode } from "./copy-move-secret-dialog";
import { SecretsShareConfirmation } from "./secrets-share-confirmation";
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

function startSecretCreation(
  actions: SecretsSettingsActions,
  state: SecretsSettingsState,
  canCreatePersonal: boolean,
) {
  actions.startCreate();
  if (!canCreatePersonal) state.setFormState({ ...defaultFormState, ownerKind: "workspace" });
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
}: SecretsSettingsBodyProps) {
  const { t } = useTranslation();
  const { editingId, showCreate, formState, items } = state;
  const { isValid, isBusy } = actions;
  const editingSecret = items.find((secret) => secret.id === editingId);
  const access = useWorkspaceResourceManagement(workspaceId);
  const canCreatePersonal = scope !== "workspace" || access.canManage();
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
      {showCreate && (
        <SecretForm
          canManage={canManageDraft}
          title={t("settings:newSecret")}
          formState={formState}
          onFormChange={onFormChange}
          onSubmit={actions.handleCreate}
          onCancel={actions.resetForm}
          isValid={isValid}
          isBusy={isBusy}
          submitLabel={t("settings:addSecret")}
          showSubmit={false}
          baselineState={defaultFormState}
          canCreateShared={canCreateShared}
          canCreatePersonal={canCreatePersonal}
          canCreateOrg={canCreateOrg}
          shareTriggerRef={shareTriggerRef}
          onUsePolicyChange={actions.requestUsePolicyChange}
        />
      )}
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
    <SettingsGroup
      title={secretScopeTitle(t, scope)}
      description={description}
      data-testid="secrets-settings-body"
      contentClassName="space-y-6 divide-y-0"
      action={addAction}
    >
      {body}
    </SettingsGroup>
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
  const { editingId, showCreate, formState, setFormState, items } = state;
  const { isValid } = actions;
  const shareTriggerRef = useRef<HTMLButtonElement>(null);
  const { edit, isDirty, revision } = getSecretDraftMeta(items, editingId, showCreate, formState);
  const invalidReason = secretDraftInvalidReason(t, showCreate, isDirty, isValid);
  const access = useWorkspaceResourceManagement(workspaceId);
  const editingSecret = items.find((secret) => secret.id === editingId);
  let canManageDraft = canManageSecrets;
  if (scope === "workspace" && !showCreate) canManageDraft = access.canManage(editingSecret);
  if (scope === "workspace" && showCreate && formState.ownerKind === "user")
    canManageDraft = access.canManage();
  const currentAuthority = useRef(canManageDraft);
  currentAuthority.current = canManageDraft;
  useEffect(() => {
    if (!canManageDraft && state.shareConfirmationOpen) actions.cancelShareConfirmation();
  }, [canManageDraft, state.shareConfirmationOpen, actions.cancelShareConfirmation]);
  const saveDraft = async () => {
    if (!currentAuthority.current) throw new SettingsSaveDeferredError();
    if (showCreate) await actions.handleCreate();
    else await actions.handleUpdate();
  };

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
      onSave={saveDraft}
      onDiscard={actions.resetForm}
    >
      <SecretsSettingsBody
        scope={scope}
        workspaceId={workspaceId}
        canCreateShared={canCreateShared}
        canCreateOrg={canCreateOrg}
        canManageSecrets={canManageSecrets}
        canManageDraft={canManageDraft}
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
