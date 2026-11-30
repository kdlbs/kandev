"use client";

import { useTranslation } from "react-i18next";
import type { TFunction } from "i18next";
import { Button } from "@kandev/ui/button";
import { SettingsPageTemplate } from "@/components/settings/settings-page-template";
import { SettingsGroup } from "@/components/settings/settings-group";
import { WorkspaceSectionHeader } from "@/components/settings/workspaces/workspace-section-header";
import { useAppStore } from "@/components/state-provider";
import type { SecretListItem, SecretScope } from "@/lib/types/http-secrets";
import { SCOPE, hasScope } from "@/lib/types/team-access";
import { SecretForm, defaultFormState, type SecretFormState } from "./secret-form";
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
  canManageSecrets: boolean;
  state: SecretsSettingsState;
  actions: SecretsSettingsActions;
  edit: ReturnType<typeof getSecretEditState>;
  onFormChange: (patch: Partial<SecretFormState>) => void;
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
      {!loaded && (
        <div className="rounded-lg border border-dashed border-border/70 p-6 text-sm text-muted-foreground">
          {t("settings:loadingSecrets")}
        </div>
      )}
      {loaded && items.length === 0 && !showCreate && (
        <div className="rounded-lg border border-dashed border-border/70 p-6 text-sm text-muted-foreground">
          {t("settings:noSecretsYetAddYourFirst")}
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

/** Renders the secrets list, create/edit forms, and delete dialog for the current scope. */
function SecretsSettingsBody({
  scope,
  workspaceId,
  canCreateShared,
  canManageSecrets,
  state,
  actions,
  edit,
  onFormChange,
}: SecretsSettingsBodyProps) {
  const { t } = useTranslation();
  const { editingId, showCreate, formState, items } = state;
  const { isValid, isBusy } = actions;
  const editingSecret = items.find((secret) => secret.id === editingId);
  return (
    <>
      {/* `secrets-settings-body` is the pseudo-coverage oracle's render anchor for
          this screen (e2e/tests/i18n/pseudo-coverage.spec.ts). Renaming it makes
          that spec time out rather than silently scan an unrendered route. */}
      <SettingsGroup
        title={secretScopeTitle(t, scope)}
        description={secretScopeDescription(t, scope)}
        data-testid="secrets-settings-body"
        contentClassName="space-y-6 divide-y-0"
        action={
          canManageSecrets ? (
            <Button
              onClick={actions.startCreate}
              disabled={isBusy || Boolean(editingId) || showCreate}
              className="cursor-pointer"
            >
              {t("settings:addSecret")}
            </Button>
          ) : undefined
        }
      >
        {showCreate && (
          <SecretForm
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
            onUsePolicyChange={actions.requestUsePolicyChange}
          />
        )}

        {editingId && (
          <SecretForm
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
            canCreateShared={canCreateShared}
            editing
            editingShared={editingSecret?.owner_kind === "workspace"}
            onUsePolicyChange={actions.requestUsePolicyChange}
          />
        )}

        <SecretsListSection
          state={state}
          actions={actions}
          workspaceId={workspaceId}
          isBusy={isBusy}
        />
      </SettingsGroup>
    </>
  );
}

/** Renders the page-template wrapper with dirty-state handling for the secrets panel. */
function SecretsSettingsContent({
  scope,
  workspaceId,
  canCreateShared,
  canManageSecrets,
  state,
  actions,
}: {
  scope: SecretScope;
  workspaceId?: string;
  canCreateShared: boolean;
  canManageSecrets: boolean;
  state: SecretsSettingsState;
  actions: SecretsSettingsActions;
}) {
  const { t } = useTranslation();
  const { editingId, showCreate, formState, setFormState, items } = state;
  const { isValid } = actions;
  const { edit, isDirty, revision } = getSecretDraftMeta(items, editingId, showCreate, formState);
  const invalidReason = secretDraftInvalidReason(t, showCreate, isDirty, isValid);

  /** Applies a partial form patch to the draft state. */
  const onFormChange = (patch: Partial<SecretFormState>) =>
    setFormState((prev) => ({ ...prev, ...patch }));

  return (
    <SettingsPageTemplate
      title={secretScopeTitle(t, scope)}
      description={secretScopeDescription(t, scope)}
      // Workspace-scoped, this is one of six tabs and heads itself like the
      // other five. Install-wide it is a settings page and keeps the page title.
      header={
        scope === "workspace" ? (
          <WorkspaceSectionHeader tab="secrets" description={secretScopeDescription(t, scope)} />
        ) : undefined
      }
      isDirty={isDirty}
      saveStatus="idle"
      saveId={`secrets-${scope}-item-draft`}
      saveRevision={revision}
      canSave={!isDirty || isValid}
      invalidReason={invalidReason}
      onSave={showCreate ? actions.handleCreate : actions.handleUpdate}
      onDiscard={actions.resetForm}
    >
      <SecretsSettingsBody
        scope={scope}
        workspaceId={workspaceId}
        canCreateShared={canCreateShared}
        canManageSecrets={canManageSecrets}
        state={state}
        actions={actions}
        edit={edit}
        onFormChange={onFormChange}
      />
      <SecretDeleteConflictDialog
        secret={state.deleteReferences?.length ? state.deleteTarget : null}
        references={state.deleteReferences ?? []}
        onClose={actions.closeDelete}
      />
      <SecretsShareConfirmation
        open={state.shareConfirmationOpen}
        onCancel={actions.cancelShareConfirmation}
        onConfirm={actions.confirmShareConfirmation}
      />
      <SecretsUsageDialog
        secret={state.usageTarget}
        workspaceId={workspaceId}
        open={state.usageOpen}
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
  const authMode = useAppStore((s) => s.auth?.mode ?? "disabled");
  const workspace = workspaceNames.find((item) => item.id === workspaceId);
  const canManageSecrets = scope !== "workspace" || hasScope(workspace?.scopes, SCOPE.secretManage);
  const canCreateShared =
    scope === "workspace" &&
    authMode !== "disabled" &&
    hasScope(workspace?.scopes, SCOPE.secretManage);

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
