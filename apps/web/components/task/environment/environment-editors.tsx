"use client";

import { useRef, useState, type ReactNode } from "react";
import { useAppStore } from "@/components/state-provider";
import { useWorkspaceResourceManagement } from "@/hooks/domains/workspace/use-workspace-resource-management";
import { canEditRepositorySecretBindings } from "@/lib/auth/workspace-resource-management";
import { createFocusReturnHandler } from "@/lib/dialog-focus-return";
import type { SecretListItem } from "@/lib/types/http-secrets";
import type { BindingEditActions } from "./environment-binding-group";
import { RepositoryBindingEditor } from "./repository-binding-editor";
import type { BindingEditorTarget } from "./use-binding-editor";
import type { TaskEnvironmentSources } from "./use-task-environment-sources";
import { WorkspaceSecretEditor } from "./workspace-secret-editor";

type BindingDraft = {
  key: string;
  secretId: string;
  createdSecretId?: string;
  createdSecret?: SecretListItem;
};
type ReturnToBinding = { target: BindingEditorTarget; draft: BindingDraft };
type EditorState =
  | { kind: "binding"; target: BindingEditorTarget; initialDraft?: BindingDraft }
  | { kind: "secret"; returnToBinding?: ReturnToBinding }
  | null;

type Permissions = {
  canEditBindings: boolean;
  canCreatePersonal: boolean;
  canCreateShared: boolean;
};

function usePermissions(sources: TaskEnvironmentSources): Permissions {
  const access = useWorkspaceResourceManagement(sources.workspaceId ?? undefined);
  const authDisabled = useAppStore((store) => store.auth.mode === "disabled");
  const scopes = useAppStore(
    (store) => store.workspaces.items.find((item) => item.id === sources.workspaceId)?.scopes,
  );
  return {
    canEditBindings:
      Boolean(sources.sessionId) && canEditRepositorySecretBindings(authDisabled, scopes),
    canCreatePersonal: access.canManageProtected(),
    canCreateShared: !authDisabled && access.canCreate,
  };
}

function buildActions(
  permissions: Permissions,
  setState: (state: EditorState) => void,
  focusReturnRef: { current: HTMLElement | null },
  focusRestoreEnabled: { current: boolean },
) {
  const bindingActions: BindingEditActions = {
    canEdit: permissions.canEditBindings,
    onAdd: (group, trigger) => {
      focusReturnRef.current = trigger;
      focusRestoreEnabled.current = true;
      setState({ kind: "binding", target: { ...group, binding: undefined } });
    },
    onEdit: (group, row, trigger) => {
      focusReturnRef.current = trigger;
      focusRestoreEnabled.current = true;
      setState({
        kind: "binding",
        target: { ...group, binding: { key: row.key, secret_id: row.secretId } },
      });
    },
  };
  return { bindingActions };
}

type EditorHandlers = {
  close: () => void;
  closeAndReload: () => void;
  closeAutoFocus: (event: Event) => void;
  createSecret: (draft: BindingDraft) => void;
  secretClosed: (returnToBinding?: ReturnToBinding) => void;
  secretSaved: (returnToBinding: ReturnToBinding | undefined, secret: SecretListItem) => void;
};

function renderSecretEditor(
  state: Extract<EditorState, { kind: "secret" }>,
  workspaceId: string | null,
  permissions: Permissions,
  handlers: EditorHandlers,
): ReactNode {
  const canCreatePersonal = permissions.canEditBindings && permissions.canCreatePersonal;
  const canCreateShared = permissions.canEditBindings && permissions.canCreateShared;
  if (!workspaceId || (!canCreatePersonal && !canCreateShared)) return null;
  return (
    <WorkspaceSecretEditor
      onClose={() => handlers.secretClosed(state.returnToBinding)}
      canCreateShared={canCreateShared}
      canCreatePersonal={canCreatePersonal}
      onSaved={(secret) => handlers.secretSaved(state.returnToBinding, secret)}
      repositoryName={state.returnToBinding?.target.repositoryName}
      bindingKey={state.returnToBinding?.draft.key.trim()}
      workspaceId={workspaceId}
    />
  );
}

function renderBindingEditor(
  state: Extract<EditorState, { kind: "binding" }>,
  sources: TaskEnvironmentSources,
  sessionId: string,
  permissions: Permissions,
  handlers: EditorHandlers,
): ReactNode {
  return (
    <RepositoryBindingEditor
      key={`${state.target.repositoryId}:${state.target.binding?.key ?? "new"}:${state.target.binding?.secret_id ?? ""}`}
      sessionId={sessionId}
      onClose={handlers.close}
      onCloseAutoFocus={handlers.closeAutoFocus}
      onSaved={handlers.closeAndReload}
      workspaceId={sources.workspaceId}
      target={state.target}
      initialDraft={state.initialDraft}
      activeSessions={sources.activeSessionCounts[state.target.repositoryId]}
      canCreateSecret={
        permissions.canEditBindings &&
        (permissions.canCreatePersonal || permissions.canCreateShared)
      }
      onCreateSecret={handlers.createSecret}
    />
  );
}

function renderEditor(
  state: EditorState,
  sources: TaskEnvironmentSources,
  permissions: Permissions,
  handlers: EditorHandlers,
): ReactNode {
  const sessionId = sources.sessionId;
  if (!state || !sessionId) return null;
  if (state.kind === "secret") {
    return renderSecretEditor(state, sources.workspaceId, permissions, handlers);
  }
  return renderBindingEditor(state, sources, sessionId, permissions, handlers);
}

/** Edit permissions and the single open editor of the Environment panel. */
export function useEnvironmentEditors(sources: TaskEnvironmentSources) {
  const [state, setState] = useState<EditorState>(null);
  const focusReturnRef = useRef<HTMLElement | null>(null);
  const focusRestoreEnabled = useRef(true);
  const permissions = usePermissions(sources);
  const handlers = {
    close: () => setState(null),
    closeAutoFocus: (event: Event) => {
      if (!focusRestoreEnabled.current) {
        event.preventDefault();
        return;
      }
      createFocusReturnHandler(focusReturnRef)(event);
    },
    createSecret: (draft: BindingDraft) => {
      focusRestoreEnabled.current = false;
      setState(
        state?.kind === "binding"
          ? { kind: "secret", returnToBinding: { target: state.target, draft } }
          : { kind: "secret" },
      );
    },
    closeAndReload: () => {
      setState(null);
      sources.reload();
    },
    secretClosed: (returnToBinding?: ReturnToBinding) => {
      if (returnToBinding) focusRestoreEnabled.current = true;
      setState(
        returnToBinding
          ? {
              kind: "binding",
              target: returnToBinding.target,
              initialDraft: returnToBinding.draft,
            }
          : null,
      );
    },
    secretSaved: (returnToBinding: ReturnToBinding | undefined, secret: SecretListItem) => {
      if (returnToBinding) focusRestoreEnabled.current = true;
      setState(
        returnToBinding
          ? {
              kind: "binding",
              target: returnToBinding.target,
              initialDraft: {
                ...returnToBinding.draft,
                secretId: secret.id,
                createdSecretId: secret.id,
                createdSecret: secret,
              },
            }
          : null,
      );
      sources.reload();
    },
  };
  return {
    ...buildActions(permissions, setState, focusReturnRef, focusRestoreEnabled),
    editor: renderEditor(state, sources, permissions, handlers),
  };
}
