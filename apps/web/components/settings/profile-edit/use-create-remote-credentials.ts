"use client";

import { useCallback, useEffect, useRef, useState } from "react";
import { fetchLocalGitIdentity } from "@/lib/api/domains/settings-api";
import type { NetworkPolicyRule } from "@/lib/api/domains/settings-api";
import type { ExecutorType } from "@/lib/types/http";
import {
  defaultAuthMode,
  type AgentAuthMode,
} from "@/components/settings/profile-edit/executor-profile-baselines";
import type {
  GitIdentityMode,
  GitIdentityState,
} from "@/components/settings/profile-edit/remote-credentials-card";
import {
  cloneLLMProxyBindings,
  validateLLMProxyProfileBindings,
  type LLMProxyBindingDraft,
  type LLMProxyBindingsDraft,
} from "@/components/settings/profile-edit/llm-proxy-binding-draft";
import { useLLMProxyCatalog } from "@/hooks/domains/settings/use-llm-proxy-catalog";
import { useLLMProxyReferenceAvailability } from "@/components/settings/profile-edit/use-llm-proxy-reference-availability";
import { useOptionalAppStore } from "@/components/state-provider";

/**
 * Create-flow draft for the Remote Credentials card. Credential methods,
 * portable bundles, provider secrets, and Git identity stay independent, and
 * the auth mode starts at the shared per-type default.
 */
export function useCreateRemoteCredentials(executorType: ExecutorType) {
  const [authMode, setAuthMode] = useState<AgentAuthMode>(() => defaultAuthMode(executorType));
  const [remoteCredentials, setRemoteCredentials] = useState<string[]>([]);
  const [configBundleIds, setConfigBundleIds] = useState<string[]>([]);
  const [agentEnvVars, setAgentEnvVars] = useState<Record<string, string | null>>({});
  const [networkPolicyRules, setNetworkPolicyRules] = useState<NetworkPolicyRule[]>([]);
  const [llmProxyBindings, setLLMProxyBindings] = useState<LLMProxyBindingsDraft>({});
  const llmProxyCatalog = useLLMProxyCatalog();
  const authModeState = useOptionalAppStore((state) => state.auth.mode, "disabled");
  const authenticated = useOptionalAppStore((state) => state.auth.authenticated, false);
  const userId = useOptionalAppStore((state) => state.auth.user?.id ?? "", "");
  const referenceStatus = useLLMProxyReferenceAvailability({
    bindings: llmProxyBindings,
    authEnabled: authModeState !== "disabled" && authenticated,
    identityKey: `${authModeState}:${userId}`,
  });
  const gitIdentity = useCreateGitIdentityState(isRemoteExecutorType(executorType));

  const handleAgentEnvVarChange = useCallback((agentId: string, secretId: string | null) => {
    setAgentEnvVars((previous) => ({ ...previous, [agentId]: secretId }));
  }, []);
  const replaceLegacySelections = useCallback(
    (nextSelectedIds: string[], nextEnvVars: Record<string, string | null>) => {
      setRemoteCredentials(nextSelectedIds);
      setAgentEnvVars(nextEnvVars);
    },
    [],
  );
  const setLLMProxyBinding = useCallback((agentId: string, binding: LLMProxyBindingDraft) => {
    setLLMProxyBindings((current) => ({ ...cloneLLMProxyBindings(current), [agentId]: binding }));
  }, []);
  const removeLLMProxyBinding = useCallback((agentId: string) => {
    setLLMProxyBindings((current) => {
      const next = cloneLLMProxyBindings(current);
      delete next[agentId];
      return next;
    });
  }, []);

  const llmProxyValidation = validateLLMProxyProfileBindings({
    bindings: llmProxyBindings,
    authMode,
    selectedIds: remoteCredentials,
    agentEnvVars,
    catalog: llmProxyCatalog.catalog,
    isRemote: isRemoteExecutorType(executorType),
    referenceStatus,
    requireKnownReferences: true,
  });

  const reset = useCallback(() => {
    setAuthMode(defaultAuthMode(executorType));
    setRemoteCredentials([]);
    setConfigBundleIds([]);
    setAgentEnvVars({});
    setNetworkPolicyRules([]);
    setLLMProxyBindings({});
    gitIdentity.resetGitIdentity();
  }, [executorType, gitIdentity]);

  return {
    authMode,
    setAuthMode,
    remoteCredentials,
    setRemoteCredentials,
    configBundleIds,
    setConfigBundleIds,
    agentEnvVars,
    handleAgentEnvVarChange,
    networkPolicyRules,
    setNetworkPolicyRules,
    llmProxyBindings,
    llmProxyValidation,
    llmProxyCatalog: llmProxyCatalog.catalog,
    llmProxyCatalogState: llmProxyCatalog.state,
    retryLLMProxyCatalog: llmProxyCatalog.retry,
    llmProxyReferenceStatus: referenceStatus,
    setLLMProxyBinding,
    removeLLMProxyBinding,
    clearLLMProxyBindings: () => setLLMProxyBindings({}),
    replaceLegacySelections,
    reset,
    ...gitIdentity,
  };
}

export type CreateRemoteCredentialsState = ReturnType<typeof useCreateRemoteCredentials>;

function isRemoteExecutorType(executorType: ExecutorType): boolean {
  return (
    executorType === "local_docker" ||
    executorType === "remote_docker" ||
    executorType === "sprites" ||
    executorType === "ssh" ||
    executorType === "k8s"
  );
}

function useCreateGitIdentityState(enabled: boolean) {
  const [localGitIdentity, setLocalGitIdentity] = useState<GitIdentityState>({
    userName: "",
    userEmail: "",
    detected: false,
  });
  const [gitIdentityMode, setModeState] = useState<GitIdentityMode>("override");
  const [gitUserName, setNameState] = useState("");
  const [gitUserEmail, setEmailState] = useState("");
  const [loaded, setLoaded] = useState(!enabled);
  const loadedRef = useRef(!enabled);
  const waitersRef = useRef<Array<() => void>>([]);
  const editedRef = useRef(false);

  const markLoaded = useCallback(() => {
    if (loadedRef.current) return;
    loadedRef.current = true;
    setLoaded(true);
    waitersRef.current.splice(0).forEach((resolve) => resolve());
  }, []);

  useEffect(() => {
    if (!enabled) {
      markLoaded();
      return;
    }
    fetchLocalGitIdentity()
      .then((identity) => {
        const resolved: GitIdentityState = {
          userName: identity.user_name ?? "",
          userEmail: identity.user_email ?? "",
          detected: Boolean(identity.detected),
        };
        setLocalGitIdentity(resolved);
        // A delayed controller lookup must not overwrite identity fields the
        // operator already typed.
        if (editedRef.current) return;
        if (resolved.detected) {
          setModeState("local");
          setNameState(resolved.userName);
          setEmailState(resolved.userEmail);
        } else {
          setModeState("override");
        }
      })
      .catch(() => {})
      .finally(markLoaded);
  }, [enabled, markLoaded]);

  const ensureGitIdentityLoaded = useCallback(async () => {
    if (loadedRef.current) return;
    await new Promise<void>((resolve) => waitersRef.current.push(resolve));
  }, []);

  const setMode = useCallback((mode: GitIdentityMode) => {
    editedRef.current = true;
    setModeState(mode);
  }, []);
  const setName = useCallback((value: string) => {
    editedRef.current = true;
    setNameState(value);
  }, []);
  const setEmail = useCallback((value: string) => {
    editedRef.current = true;
    setEmailState(value);
  }, []);

  const reset = useCallback(() => {
    editedRef.current = false;
    setModeState(localGitIdentity.detected ? "local" : "override");
    setNameState(localGitIdentity.detected ? localGitIdentity.userName : "");
    setEmailState(localGitIdentity.detected ? localGitIdentity.userEmail : "");
  }, [localGitIdentity]);

  return {
    localGitIdentity,
    gitIdentityMode,
    setGitIdentityMode: setMode,
    gitUserName,
    setGitUserName: setName,
    gitUserEmail,
    setGitUserEmail: setEmail,
    gitIdentityLoaded: loaded,
    ensureGitIdentityLoaded,
    resetGitIdentity: reset,
  };
}

/** Wires a create draft into the shared Remote Credentials card. */
export function remoteCredentialsCardProps(
  executorType: ExecutorType,
  draft: CreateRemoteCredentialsState,
) {
  return {
    isRemote: true,
    authMode: draft.authMode,
    baselineAuthMode: defaultAuthMode(executorType),
    executorType,
    onAuthModeChange: draft.setAuthMode,
    selectedIds: draft.remoteCredentials,
    baselineSelectedIds: [],
    onChange: draft.setRemoteCredentials,
    configBundleIds: draft.configBundleIds,
    baselineConfigBundleIds: [],
    onConfigBundleChange: draft.setConfigBundleIds,
    isSSH: executorType === "ssh",
    agentEnvVars: draft.agentEnvVars,
    baselineAgentEnvVars: {},
    onAgentEnvVarChange: draft.handleAgentEnvVarChange,
    gitIdentityMode: draft.gitIdentityMode,
    baselineGitIdentityMode: draft.localGitIdentity.detected
      ? ("local" as const)
      : ("override" as const),
    onGitIdentityModeChange: draft.setGitIdentityMode,
    gitUserName: draft.gitUserName,
    gitUserEmail: draft.gitUserEmail,
    baselineGitUserName: draft.localGitIdentity.detected ? draft.localGitIdentity.userName : "",
    baselineGitUserEmail: draft.localGitIdentity.detected ? draft.localGitIdentity.userEmail : "",
    onGitUserNameChange: draft.setGitUserName,
    onGitUserEmailChange: draft.setGitUserEmail,
    localGitIdentity: draft.localGitIdentity,
    llmProxy: {
      bindings: draft.llmProxyBindings,
      baselineBindings: {},
      catalog: draft.llmProxyCatalog,
      catalogState: draft.llmProxyCatalogState,
      retryCatalog: draft.retryLLMProxyCatalog,
      referenceStatus: draft.llmProxyReferenceStatus,
      disabled: false,
      selectedIds: draft.remoteCredentials,
      agentEnvVars: draft.agentEnvVars,
      onChange: draft.setLLMProxyBinding,
      onRemove: draft.removeLLMProxyBinding,
      onClearAll: draft.clearLLMProxyBindings,
      onReplaceLegacySelections: draft.replaceLegacySelections,
    },
  };
}
