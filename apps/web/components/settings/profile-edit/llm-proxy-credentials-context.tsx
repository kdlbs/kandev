"use client";

import {
  createContext,
  useCallback,
  useContext,
  useMemo,
  useRef,
  useState,
  type ReactNode,
} from "react";
import { useTranslation } from "react-i18next";
import { useOptionalAppStore } from "@/components/state-provider";
import {
  useLLMProxyCatalog,
  type LLMProxyCatalogLoadState,
} from "@/hooks/domains/settings/use-llm-proxy-catalog";
import type { LLMProxyCatalog } from "@/lib/api/domains/llm-proxy-api";
import { hasScope, SCOPE } from "@/lib/types/team-access";
import type { SecretListItem } from "@/lib/types/http-secrets";
import type { AgentAuthMode } from "./executor-profile-baselines";
import {
  LLMProxyBindingEditor,
  type LLMProxyBindingEditorRequest,
} from "./llm-proxy-binding-editor";
import { LLMProxyConflictConfirmation } from "./llm-proxy-conflict-confirmation";
import {
  hasLegacySelectionsForAgent,
  hasLLMProxyBindings,
  llmProxyAdapterFor,
  llmProxyBindingChangedWhileOpen,
  withoutLegacySelectionsForAgent,
  type LLMProxyBindingDraft,
  type LLMProxyBindingsDraft,
} from "./llm-proxy-binding-draft";

export type LLMProxyCredentialsConfig = {
  bindings: LLMProxyBindingsDraft;
  baselineBindings: LLMProxyBindingsDraft;
  invalid?: boolean;
  conflict?: boolean;
  onUseObservedConflict?: () => void;
  onKeepLocalConflict?: () => void;
  catalog?: LLMProxyCatalog | null;
  catalogState?: LLMProxyCatalogLoadState;
  retryCatalog?: () => void;
  referenceStatus?: Record<string, "available" | "unavailable" | "unknown">;
  activeWorkspaceId?: string;
  disabled?: boolean;
  selectedIds: string[];
  agentEnvVars: Record<string, string | null>;
  onChange: (agentId: string, binding: LLMProxyBindingDraft) => void;
  onRemove: (agentId: string) => void;
  onClearAll: () => void;
  onReplaceLegacySelections: (
    selectedIds: string[],
    agentEnvVars: Record<string, string | null>,
  ) => void;
};

type ConflictState = {
  kind: "mode" | "legacy" | "binding" | "editor";
  agentId?: string;
  onConfirm: () => void;
};

type ContextValue = {
  config: LLMProxyCredentialsConfig;
  catalog: ReturnType<typeof useLLMProxyCatalog>["catalog"];
  catalogState: ReturnType<typeof useLLMProxyCatalog>["state"];
  retryCatalog: () => void;
  authEnabled: boolean;
  requestModeChange: (mode: AgentAuthMode, apply: () => void) => void;
  requestLegacyChange: (agentId: string, apply: () => void) => void;
  configureAgent: (request: LLMProxyBindingEditorRequest, trigger: HTMLElement) => void;
};

const LLMProxyCredentialsContext = createContext<ContextValue | null>(null);
const EMPTY_WORKSPACES: Array<{ id: string; name: string; scopes?: string[] }> = [];

function useEligibleWorkspaces() {
  const workspaces = useOptionalAppStore((store) => store.workspaces.items, EMPTY_WORKSPACES);
  return useMemo(
    () =>
      workspaces
        .filter(
          (workspace) =>
            hasScope(workspace.scopes, SCOPE.workspaceRead) &&
            hasScope(workspace.scopes, SCOPE.sessionPrompt),
        )
        .map((workspace) => ({ id: workspace.id, name: workspace.name })),
    [workspaces],
  );
}

/** Owns conflict decisions and the editor request for one credentials card. */
function useLLMProxyActions(config: LLMProxyCredentialsConfig) {
  const [conflict, setConflict] = useState<ConflictState | null>(null);
  const [editorRequest, setEditorRequest] = useState<LLMProxyBindingEditorRequest | null>(null);
  const editorTriggerRef = useRef<HTMLElement | null>(null);

  const requestModeChange = useCallback(
    (mode: AgentAuthMode, apply: () => void) => {
      if (mode !== "executor" || !hasLLMProxyBindings(config.bindings)) {
        apply();
        return;
      }
      setConflict({
        kind: "mode",
        onConfirm: () => {
          config.onClearAll();
          apply();
        },
      });
    },
    [config],
  );

  const requestLegacyChange = useCallback(
    (agentId: string, apply: () => void) => {
      if (!config.bindings[agentId]) {
        apply();
        return;
      }
      setConflict({
        kind: "legacy",
        agentId,
        onConfirm: () => {
          apply();
          config.onRemove(agentId);
        },
      });
    },
    [config],
  );

  const applyBinding = useCallback(
    (agentId: string, binding: LLMProxyBindingDraft) => {
      const current = config.bindings[agentId];
      const opened = editorRequest?.agentId === agentId ? editorRequest.binding : undefined;
      const changedWhileOpen = llmProxyBindingChangedWhileOpen(agentId, current, opened);
      if (changedWhileOpen) {
        setEditorRequest(null);
        setConflict({
          kind: "editor",
          agentId,
          onConfirm: () => config.onChange(agentId, binding),
        });
        return;
      }
      const replaceLegacy = () => {
        const next = withoutLegacySelectionsForAgent(
          agentId,
          config.selectedIds,
          config.agentEnvVars,
        );
        config.onReplaceLegacySelections(next.selectedIds, next.agentEnvVars);
        config.onChange(agentId, binding);
      };
      if (hasLegacySelectionsForAgent(agentId, config.selectedIds, config.agentEnvVars)) {
        setConflict({ kind: "binding", agentId, onConfirm: replaceLegacy });
        return;
      }
      config.onChange(agentId, binding);
    },
    [config, editorRequest],
  );

  const configureAgent = useCallback(
    (request: LLMProxyBindingEditorRequest, trigger: HTMLElement) => {
      editorTriggerRef.current = trigger;
      const current = config.bindings[request.agentId];
      setEditorRequest({ ...request, binding: current ?? request.binding });
    },
    [config.bindings],
  );

  return {
    conflict,
    setConflict,
    editorRequest,
    editorTriggerRef,
    setEditorRequest,
    requestModeChange,
    requestLegacyChange,
    applyBinding,
    configureAgent,
  };
}

type ProviderProps = {
  config: LLMProxyCredentialsConfig;
  secrets: SecretListItem[];
  children: ReactNode;
};

/** Owns proxy discovery, the shared binding editor, and conflict decisions. */
export function LLMProxyBindingsProvider({ config, secrets, children }: ProviderProps) {
  const { t } = useTranslation();
  const internalCatalog = useLLMProxyCatalog({ enabled: config.catalog === undefined });
  const catalog = config.catalog ?? internalCatalog.catalog;
  const state = config.catalogState ?? internalCatalog.state;
  const retry = config.retryCatalog ?? internalCatalog.retry;
  const authMode = useOptionalAppStore((store) => store.auth.mode, "disabled");
  const authenticated = useOptionalAppStore((store) => store.auth.authenticated, false);
  const userId = useOptionalAppStore((store) => store.auth.user?.id ?? "", "");
  const activeIdFromStore = useOptionalAppStore((store) => store.workspaces.activeId, null);
  const workspaces = useEligibleWorkspaces();
  const actions = useLLMProxyActions(config);
  const authEnabled = authMode !== "disabled" && authenticated;
  const value = useMemo<ContextValue>(
    () => ({
      config,
      catalog,
      catalogState: state,
      retryCatalog: retry,
      authEnabled,
      requestModeChange: actions.requestModeChange,
      requestLegacyChange: actions.requestLegacyChange,
      configureAgent: actions.configureAgent,
    }),
    [config, catalog, state, retry, authEnabled, actions],
  );

  return (
    <LLMProxyCredentialsContext.Provider value={value}>
      {children}
      {actions.editorRequest && (
        <LLMProxyBindingEditor
          request={actions.editorRequest}
          catalog={catalog}
          authEnabled={authEnabled}
          identityKey={`${authMode}:${userId}`}
          focusReturnRef={actions.editorTriggerRef}
          activeWorkspaceId={config.activeWorkspaceId ?? activeIdFromStore ?? undefined}
          workspaces={workspaces}
          globalSecrets={secrets}
          onApply={actions.applyBinding}
          onClose={() => actions.setEditorRequest(null)}
        />
      )}
      {actions.conflict && (
        <LLMProxyConflictConfirmation
          open
          targetKey={`${actions.conflict.kind}:${actions.conflict.agentId ?? "all"}`}
          {...conflictCopy(t, actions.conflict)}
          onCancel={() => actions.setConflict(null)}
          onConfirm={() => {
            const action = actions.conflict?.onConfirm;
            actions.setConflict(null);
            action?.();
          }}
        />
      )}
    </LLMProxyCredentialsContext.Provider>
  );
}

function conflictCopy(t: Translate, conflict: ConflictState) {
  const agent = conflict.agentId ?? "";
  if (conflict.kind === "mode") {
    return {
      title: t("executors:llmProxyModeClearTitle"),
      description: t("executors:llmProxyModeClearDescription"),
      confirmLabel: t("executors:llmProxySwitchAndClear"),
    };
  }
  if (conflict.kind === "editor") {
    return {
      title: t("executors:llmProxyEditorConflictTitle"),
      description: t("executors:llmProxyEditorConflictDescription", { agent }),
      confirmLabel: t("executors:llmProxyReplace"),
    };
  }
  if (conflict.kind === "binding") {
    return {
      title: t("executors:llmProxyReplaceTitle"),
      description: t("executors:llmProxyReplaceWithBindingDescription", { agent }),
      confirmLabel: t("executors:llmProxyReplace"),
    };
  }
  return {
    title: t("executors:llmProxyReplaceTitle"),
    description: t("executors:llmProxyReplaceWithLegacyDescription", { agent }),
    confirmLabel: t("executors:llmProxyReplace"),
  };
}

type Translate = (key: string, options?: Record<string, unknown>) => string;

/** Returns the context value, or null when proxy controls are not configured. */
export function useLLMProxyCredentialsContext() {
  return useContext(LLMProxyCredentialsContext);
}

/** Per-agent proxy state consumed by AuthSection rows. */
export function useLLMProxyAgentBinding(agentId: string, authMode: AgentAuthMode | null) {
  const context = useLLMProxyCredentialsContext();
  if (!context) return null;
  const { config, catalog, catalogState, retryCatalog } = context;
  const adapter = llmProxyAdapterFor(catalog, agentId);
  return {
    binding: config.bindings[agentId],
    baselineBinding: config.baselineBindings[agentId],
    referenceStatus: config.referenceStatus?.[agentId] ?? "unknown",
    adapter,
    catalog,
    catalogState,
    authMode,
    disabled: config.disabled,
    onConfigure: (trigger: HTMLElement) =>
      context.configureAgent(
        {
          agentId,
          displayName: adapter?.display_name ?? agentId,
          binding: config.bindings[agentId],
        },
        trigger,
      ),
    onRemove: () => config.onRemove(agentId),
    onRetryCatalog: retryCatalog,
    requestLegacyChange: (apply: () => void) => context.requestLegacyChange(agentId, apply),
  };
}
