"use client";

import { useCallback, useEffect, useMemo, useState } from "react";
import { useTranslation } from "react-i18next";
import { Button } from "@kandev/ui/button";
import { SettingsDialog } from "@/components/settings/settings-dialog";
import { SettingsConfirmDialog } from "@/components/settings/settings-dialog";
import { settingsActionClassName } from "@/components/settings/settings-control";
import { useLLMProxyHandles } from "@/hooks/domains/settings/use-llm-proxy-handles";
import { useSecrets } from "@/hooks/domains/settings/use-secrets";
import type { LLMProxyCatalog, LLMProxySecretHandle } from "@/lib/api/domains/llm-proxy-api";
import type { SecretListItem } from "@/lib/types/http-secrets";
import {
  LLM_PROXY_MODE_A1_STATIC,
  LLM_PROXY_MODE_A2,
  createLLMProxyCredential,
  llmProxyAdapterFor,
  llmProxyRouteMap,
  validateLLMProxyBinding,
  type LLMProxyBindingDraft,
  type LLMProxyCredentialSource,
  type LLMProxyMode,
} from "./llm-proxy-binding-draft";
import { LLMProxyEditorFields } from "./llm-proxy-binding-editor-fields";
import {
  WORKSPACE_GLOBAL,
  availableSecretsFor,
  buildLLMProxyBindingFromRows,
  initialEditorWorkspace,
  initialRows,
  nextGroupIndex,
  personalSecrets,
  referencedCredentialsAvailable,
  rowsAfterWorkspaceChange,
  selectableRouteGroups,
  type EditorRow,
} from "./llm-proxy-binding-editor-helpers";

export type LLMProxyBindingEditorRequest = {
  agentId: string;
  displayName: string;
  binding?: LLMProxyBindingDraft;
};

type LLMProxyBindingEditorProps = {
  request: LLMProxyBindingEditorRequest | null;
  catalog: LLMProxyCatalog | null;
  authEnabled: boolean;
  identityKey: string;
  activeWorkspaceId?: string;
  workspaces: Array<{ id: string; name: string }>;
  globalSecrets: SecretListItem[];
  onApply: (agentId: string, binding: LLMProxyBindingDraft) => void;
  onClose: () => void;
};

type EditorDraftContext = {
  groups: string[][];
  routes: ReturnType<typeof llmProxyRouteMap>;
  activeWorkspaceId: string | undefined;
  workspaces: Array<{ id: string; name: string }>;
  globalSecretIds: Set<string>;
};

/** Owns the shared editor draft for one agent. */
function useEditorDraft(request: LLMProxyBindingEditorRequest | null, context: EditorDraftContext) {
  const { groups, routes, activeWorkspaceId, workspaces, globalSecretIds } = context;
  const [mode, setMode] = useState<LLMProxyMode>(LLM_PROXY_MODE_A1_STATIC);
  const [source, setSource] = useState<LLMProxyCredentialSource>("secret");
  const [workspaceId, setWorkspaceId] = useState("");
  const [rows, setRows] = useState<EditorRow[]>([]);
  const [error, setError] = useState<string | null>(null);

  useEffect(() => {
    if (!request) return;
    const binding = request.binding;
    const credential = binding?.credentials[0];
    setMode(binding?.mode ?? LLM_PROXY_MODE_A1_STATIC);
    setSource(credential?.source ?? "secret");
    setWorkspaceId(initialEditorWorkspace(binding, activeWorkspaceId, workspaces));
    setRows(initialRows(binding, groups, routes));
    setError(null);
    // The draft resets only when the requested agent or its saved binding changes.
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [request?.agentId, request?.binding]);

  const updateRow = useCallback((index: number, patch: Partial<EditorRow>) => {
    setRows((current) =>
      current.map((row, rowIndex) => (rowIndex === index ? { ...row, ...patch } : row)),
    );
  }, []);

  const changeRoute = useCallback(
    (index: number, routeId: string) => {
      const route = routes.get(routeId);
      if (!route) return;
      updateRow(index, {
        routeId,
        authKind: route.default_auth_kind,
        secretId: "",
        handleId: "",
      });
    },
    [routes, updateRow],
  );

  const changeSource = useCallback((next: LLMProxyCredentialSource) => {
    setSource(next);
    if (next === "handle") setMode(LLM_PROXY_MODE_A2);
    setRows((current) => current.map((row) => ({ ...row, secretId: "", handleId: "" })));
    setError(null);
  }, []);

  const changeWorkspace = useCallback(
    (next: string) => {
      setWorkspaceId(next);
      setRows((current) => rowsAfterWorkspaceChange(current, globalSecretIds));
      setError(null);
    },
    [globalSecretIds],
  );

  return {
    mode,
    setMode,
    source,
    workspaceId,
    rows,
    error,
    setError,
    updateRow,
    changeRoute,
    changeSource,
    changeWorkspace,
    setRows,
  };
}

function useEditorActions({
  request,
  draft,
  catalog,
  groups,
  routes,
  secrets,
  handles,
  onApply,
  onClose,
}: {
  request: LLMProxyBindingEditorRequest | null;
  draft: ReturnType<typeof useEditorDraft>;
  catalog: LLMProxyCatalog | null;
  groups: string[][];
  routes: ReturnType<typeof llmProxyRouteMap>;
  secrets: SecretListItem[];
  handles: LLMProxySecretHandle[];
  onApply: (agentId: string, binding: LLMProxyBindingDraft) => void;
  onClose: () => void;
}) {
  const addRoute = () => {
    const groupIndex = nextGroupIndex(groups, draft.rows);
    const route = groupIndex >= 0 ? routes.get(groups[groupIndex]?.[0] ?? "") : undefined;
    if (!route) return;
    draft.setRows((current) => [...current, { ...createLLMProxyCredential(route), groupIndex }]);
  };
  const selectHandle = (index: number, handleId: string) => {
    const handle = handles.find((item) => item.id === handleId);
    if (!handle) return;
    draft.updateRow(index, {
      handleId,
      authKind: handle.auth_kind,
      workspaceId: handle.workspace_id,
    });
  };
  const apply = () => {
    if (!request) return;
    const binding = buildLLMProxyBindingFromRows(
      draft.mode,
      draft.source,
      draft.workspaceId,
      draft.rows,
    );
    const validation = validateLLMProxyBinding(request.agentId, binding, catalog);
    if (validation) {
      draft.setError(`executors:llmProxyError_${validation}`);
      return;
    }
    if (!referencedCredentialsAvailable(binding, secrets, handles)) {
      draft.setError("executors:llmProxyError_reference_unavailable");
      return;
    }
    onApply(request.agentId, binding);
    onClose();
  };
  return { addRoute, selectHandle, apply };
}

/** Confirms source or workspace changes that would discard selected references. */
function useReferenceResetGuard(
  draft: ReturnType<typeof useEditorDraft>,
  workspaces: Array<{ id: string; name: string }>,
) {
  const [pendingReset, setPendingReset] = useState<(() => void) | null>(null);
  const hasReferences = draft.rows.some((row) => Boolean(row.secretId || row.handleId));
  const applySource = (next: LLMProxyCredentialSource) => {
    draft.changeSource(next);
    if (next === "handle" && (draft.workspaceId === WORKSPACE_GLOBAL || !draft.workspaceId)) {
      draft.changeWorkspace(workspaces[0]?.id ?? "");
    }
  };
  const guard = (apply: () => void) => {
    if (hasReferences) setPendingReset(() => apply);
    else apply();
  };
  return {
    pendingReset,
    setPendingReset,
    requestSourceChange: (next: LLMProxyCredentialSource) => {
      if (next !== draft.source) guard(() => applySource(next));
    },
    requestWorkspaceChange: (next: string) => {
      if (next !== draft.workspaceId) guard(() => draft.changeWorkspace(next));
    },
  };
}

function useEditorSecrets(workspaceId: string, globalSecrets: SecretListItem[]) {
  const scoped = useSecrets(
    workspaceId === WORKSPACE_GLOBAL ? "global" : "workspace",
    workspaceId && workspaceId !== WORKSPACE_GLOBAL ? workspaceId : undefined,
  );
  const secrets = availableSecretsFor(workspaceId, globalSecrets, scoped.items);
  return {
    secrets,
    secretsLoading: scoped.loading && secrets.length === 0,
    secretsError: scoped.error && secrets.length === 0,
  };
}

export function LLMProxyBindingEditor({
  request,
  catalog,
  authEnabled,
  identityKey,
  activeWorkspaceId,
  workspaces,
  globalSecrets,
  onApply,
  onClose,
}: LLMProxyBindingEditorProps) {
  const adapter = request ? llmProxyAdapterFor(catalog, request.agentId) : undefined;
  const routes = useMemo(() => llmProxyRouteMap(catalog), [catalog]);
  const groups = useMemo(
    () => selectableRouteGroups(adapter?.route_groups ?? [], routes),
    [adapter?.route_groups, routes],
  );
  const globalSecretIds = useMemo(
    () => new Set(personalSecrets(globalSecrets).map((secret) => secret.id)),
    [globalSecrets],
  );
  const draft = useEditorDraft(request, {
    groups,
    routes,
    activeWorkspaceId,
    workspaces,
    globalSecretIds,
  });
  const resetGuard = useReferenceResetGuard(draft, workspaces);
  const handles = useLLMProxyHandles({
    workspaceId: draft.source === "handle" ? draft.workspaceId : undefined,
    enabled: draft.source === "handle" && authEnabled && Boolean(draft.workspaceId),
    identityKey,
  });
  const { secrets, secretsLoading, secretsError } = useEditorSecrets(
    draft.workspaceId,
    globalSecrets,
  );

  const { addRoute, selectHandle, apply } = useEditorActions({
    request,
    draft,
    catalog,
    groups,
    routes,
    secrets,
    handles: handles.handles,
    onApply,
    onClose,
  });
  if (!request) return null;
  const body = (
    <LLMProxyEditorFields
      agentName={request.displayName}
      adapterQualified={Boolean(adapter?.qualified)}
      groups={groups}
      routes={routes}
      rows={draft.rows}
      mode={draft.mode}
      source={draft.source}
      workspaceId={draft.workspaceId}
      workspaces={workspaces}
      authEnabled={authEnabled}
      secrets={secrets}
      secretsLoading={secretsLoading}
      secretsError={secretsError}
      handles={handles.handles}
      handlesLoading={handles.loading}
      handlesLoaded={handles.loaded}
      handlesError={handles.error}
      onRetryHandles={handles.refresh}
      onModeChange={draft.setMode}
      onSourceChange={resetGuard.requestSourceChange}
      onWorkspaceChange={resetGuard.requestWorkspaceChange}
      onRouteChange={draft.changeRoute}
      onAuthKindChange={(index, authKind) => draft.updateRow(index, { authKind })}
      onSecretChange={(index, secretId) => draft.updateRow(index, { secretId })}
      onHandleChange={selectHandle}
      onAddRoute={addRoute}
      onRemoveRoute={(index) =>
        draft.setRows((current) => current.filter((_, rowIndex) => rowIndex !== index))
      }
      error={draft.error}
    />
  );
  return (
    <EditorSurface
      title={request.displayName}
      body={body}
      resetPending={resetGuard.pendingReset !== null}
      onResetCancel={() => resetGuard.setPendingReset(null)}
      onResetConfirm={() => {
        const action = resetGuard.pendingReset;
        resetGuard.setPendingReset(null);
        action?.();
      }}
      onApply={apply}
      onClose={onClose}
    />
  );
}

type EditorSurfaceProps = {
  title: string;
  body: React.ReactNode;
  resetPending: boolean;
  onResetCancel: () => void;
  onResetConfirm: () => void;
  onApply: () => void;
  onClose: () => void;
};

function EditorSurface(props: EditorSurfaceProps) {
  const { t } = useTranslation();
  const { title, body, resetPending, onResetCancel, onResetConfirm, onApply, onClose } = props;
  return (
    <>
      <SettingsDialog
        open
        onOpenChange={(open) => {
          if (!open) onClose();
        }}
        title={t("executors:llmProxyEditorTitle", { agent: title })}
        description={t("executors:llmProxyEditorDescription")}
        size="wide"
        contentTestId="llm-proxy-binding-editor"
        footer={
          <>
            <Button
              type="button"
              variant="outline"
              onClick={onClose}
              className={settingsActionClassName("cursor-pointer")}
            >
              {t("common:cancel")}
            </Button>
            <Button
              type="button"
              onClick={onApply}
              className={settingsActionClassName("cursor-pointer")}
            >
              {t("executors:llmProxyApply")}
            </Button>
          </>
        }
      >
        {body}
      </SettingsDialog>
      <SettingsConfirmDialog
        open={resetPending}
        onOpenChange={(open) => {
          if (!open) onResetCancel();
        }}
        title={t("executors:llmProxyDiscardReferencesTitle")}
        description={t("executors:llmProxyDiscardReferencesDescription")}
        confirmLabel={t("executors:llmProxyDiscardReferencesConfirm")}
        onConfirm={onResetConfirm}
      />
    </>
  );
}

export { buildLLMProxyBindingFromRows } from "./llm-proxy-binding-editor-helpers";
export type { EditorRow } from "./llm-proxy-binding-editor-helpers";
