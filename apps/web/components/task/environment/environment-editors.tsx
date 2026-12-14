"use client";

import { useState, type ReactNode } from "react";
import { useAppStore } from "@/components/state-provider";
import { useWorkspaceResourceManagement } from "@/hooks/domains/workspace/use-workspace-resource-management";
import type { SecretListItem } from "@/lib/types/http-secrets";
import type { EnvFile } from "@/lib/types/task-environment";
import type { BindingEditActions } from "./environment-binding-group";
import { fileTestId, type EnvFileEditActions } from "./environment-env-file-group";
import type { SecretEditActions } from "./environment-secret-groups";
import { EnvFileEntryEditor } from "./env-file-entry-editor";
import { PromoteEnvEntryDialog } from "./promote-env-entry-dialog";
import { RepositoryBindingEditor } from "./repository-binding-editor";
import type { BindingEditorTarget } from "./use-binding-editor";
import type { EnvFileEditorTarget } from "./use-env-file-editor";
import type { PromoteTarget } from "./use-promote-env-entry";
import type { TaskEnvironmentSources } from "./use-task-environment-sources";
import { WorkspaceSecretEditor } from "./workspace-secret-editor";

type EditorState =
  | { kind: "binding"; target: BindingEditorTarget }
  | { kind: "secret"; secret: SecretListItem | null }
  | { kind: "envFile"; target: EnvFileEditorTarget }
  | { kind: "promote"; target: PromoteTarget }
  | null;

type Permissions = {
  canEditBindings: boolean;
  canCreatePersonal: boolean;
  canCreateShared: boolean;
  canManage: (secret: SecretListItem) => boolean;
};

function boundToTask(sources: TaskEnvironmentSources, secretId: string | undefined): boolean {
  if (!secretId) return false;
  return sources.bindingGroups.some((group) =>
    group.bindings.some((binding) => binding.secret_id === secretId),
  );
}

function usePermissions(sources: TaskEnvironmentSources): Permissions {
  const access = useWorkspaceResourceManagement(sources.workspaceId ?? undefined);
  const authDisabled = useAppStore((store) => store.auth.mode === "disabled");
  return {
    canEditBindings: Boolean(sources.sessionId) && access.canCreate,
    canCreatePersonal: access.canManageProtected(),
    canCreateShared: !authDisabled && access.canCreate,
    canManage: (secret) => access.canManage(secret),
  };
}

function buildActions(
  sources: TaskEnvironmentSources,
  permissions: Permissions,
  setState: (state: EditorState) => void,
  savedFileId: string | null,
) {
  const canCreateSecret = permissions.canCreatePersonal || permissions.canCreateShared;
  const bindingActions: BindingEditActions = {
    canEdit: permissions.canEditBindings,
    onAdd: (group) => setState({ kind: "binding", target: { ...group, binding: undefined } }),
    onEdit: (group, row) =>
      setState({
        kind: "binding",
        target: { ...group, binding: { key: row.key, secret_id: row.secretId } },
      }),
  };
  const secretActions: SecretEditActions = {
    canCreate: canCreateSecret,
    canManage: permissions.canManage,
    onCreate: () => setState({ kind: "secret", secret: null }),
    onEdit: (secret) => setState({ kind: "secret", secret }),
  };
  const envFileActions: EnvFileEditActions = {
    canEdit: Boolean(sources.sessionId),
    canPromote: canCreateSecret && permissions.canEditBindings && Boolean(sources.workspaceId),
    savedFileId,
    onAdd: (group) => setState({ kind: "envFile", target: { file: group.file } }),
    onEdit: (group, entry) => setState({ kind: "envFile", target: { file: group.file, entry } }),
    onPromote: (group, entry) =>
      group.repositoryId &&
      setState({
        kind: "promote",
        target: {
          file: group.file,
          entry,
          repositoryId: group.repositoryId,
          repositoryName: group.repositoryName,
        },
      }),
  };
  return { bindingActions, secretActions, envFileActions };
}

function renderEditor(
  state: EditorState,
  sources: TaskEnvironmentSources,
  permissions: Permissions,
  handlers: { close: () => void; saved: () => void; fileSaved: (file: EnvFile) => void },
): ReactNode {
  const sessionId = sources.sessionId;
  const workspaceId = sources.workspaceId;
  if (!state || !sessionId) return null;
  const common = {
    sessionId,
    taskEnvironmentId: sources.taskEnvironmentId,
    onClose: handlers.close,
  };
  const ownership = {
    canCreateShared: permissions.canCreateShared,
    canCreatePersonal: permissions.canCreatePersonal,
  };
  switch (state.kind) {
    case "binding":
      return (
        <RepositoryBindingEditor
          {...common}
          onSaved={handlers.saved}
          workspaceId={workspaceId}
          target={state.target}
          activeSessions={sources.activeSessionCounts[state.target.repositoryId]}
        />
      );
    case "secret":
      return workspaceId ? (
        <WorkspaceSecretEditor
          {...common}
          {...ownership}
          onSaved={handlers.saved}
          workspaceId={workspaceId}
          secret={state.secret}
          boundToTask={boundToTask(sources, state.secret?.id)}
        />
      ) : null;
    case "envFile":
      return (
        <EnvFileEntryEditor
          sessionId={sessionId}
          target={state.target}
          onClose={handlers.close}
          onSaved={handlers.fileSaved}
          onReload={sources.reload}
        />
      );
    case "promote":
      return workspaceId ? (
        <PromoteEnvEntryDialog
          {...common}
          {...ownership}
          workspaceId={workspaceId}
          target={state.target}
          onDone={handlers.saved}
        />
      ) : null;
  }
}

/** Edit permissions and the single open editor of the Environment panel. */
export function useEnvironmentEditors(sources: TaskEnvironmentSources) {
  const [state, setState] = useState<EditorState>(null);
  const [savedFileId, setSavedFileId] = useState<string | null>(null);
  const permissions = usePermissions(sources);
  const handlers = {
    close: () => setState(null),
    saved: () => {
      setState(null);
      sources.reload();
    },
    fileSaved: (file: EnvFile) => {
      setState(null);
      setSavedFileId(fileTestId({ file, repositoryId: null, repositoryName: "" }));
      sources.reload();
    },
  };
  return {
    ...buildActions(sources, permissions, setState, savedFileId),
    editor: renderEditor(state, sources, permissions, handlers),
  };
}
