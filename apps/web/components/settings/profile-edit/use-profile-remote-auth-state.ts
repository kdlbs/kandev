"use client";

import { useCallback, useState } from "react";
import type { ExecutorProfile } from "@/lib/types/http";
import type { NetworkPolicyRule } from "@/lib/api/domains/settings-api";
import { useSettingsDraft } from "@/components/settings/use-settings-draft";
import {
  parseAgentConfigBundles,
  parseAuthModeDraft,
  parseNetworkPolicyRules,
  parseRemoteAuthSecrets,
  parseRemoteCredentials,
} from "./executor-profile-baselines";
import { useLLMProxyBindingsState } from "./use-llm-proxy-bindings-state";
import { useLLMProxyCatalog } from "@/hooks/domains/settings/use-llm-proxy-catalog";
import { useLLMProxyReferenceAvailability } from "./use-llm-proxy-reference-availability";
import { useOptionalAppStore } from "@/components/state-provider";

export function useProfileRemoteAuthState(profile: ExecutorProfile) {
  const authModeDraft = useSettingsDraft(parseAuthModeDraft(profile.config));
  const [networkPolicyRules, setNetworkPolicyRules] = useState<NetworkPolicyRule[]>(() =>
    parseNetworkPolicyRules(profile.config),
  );
  const [remoteCredentials, setRemoteCredentials] = useState<string[]>(() =>
    parseRemoteCredentials(profile.config),
  );
  const [configBundleIds, setConfigBundleIds] = useState<string[]>(() =>
    parseAgentConfigBundles(profile.config),
  );
  const [agentEnvVars, setAgentEnvVars] = useState<Record<string, string | null>>(() =>
    parseRemoteAuthSecrets(profile.config),
  );
  const llmProxy = useLLMProxyBindingsState(profile);
  const catalog = useLLMProxyCatalog();
  const authMode = useOptionalAppStore((state) => state.auth.mode, "disabled");
  const authenticated = useOptionalAppStore((state) => state.auth.authenticated, false);
  const userId = useOptionalAppStore((state) => state.auth.user?.id ?? "", "");
  const authEnabled = authMode !== "disabled" && authenticated;
  const referenceStatus = useLLMProxyReferenceAvailability({
    bindings: llmProxy.bindings,
    authEnabled,
    identityKey: `${authMode}:${userId}`,
  });

  const handleAgentEnvVarChange = useCallback((agentId: string, secretId: string | null) => {
    setAgentEnvVars((prev) => ({ ...prev, [agentId]: secretId }));
  }, []);
  const replaceLegacySelections = useCallback(
    (nextSelectedIds: string[], nextEnvVars: Record<string, string | null>) => {
      setRemoteCredentials(nextSelectedIds);
      setAgentEnvVars(nextEnvVars);
    },
    [],
  );

  const reset = useCallback(() => {
    authModeDraft.setDraft(authModeDraft.saved);
    setNetworkPolicyRules(parseNetworkPolicyRules(profile.config));
    setRemoteCredentials(parseRemoteCredentials(profile.config));
    setConfigBundleIds(parseAgentConfigBundles(profile.config));
    setAgentEnvVars(parseRemoteAuthSecrets(profile.config));
    llmProxy.reset();
  }, [authModeDraft, llmProxy, profile.config]);

  const invalidAuthMode = authModeDraft.draft === "invalid";
  const normalizeMode = (value: typeof authModeDraft.draft) => (value === "invalid" ? null : value);
  return {
    authMode: normalizeMode(authModeDraft.draft),
    authModeInvalid: invalidAuthMode,
    baselineAuthMode: normalizeMode(authModeDraft.saved),
    setAuthMode: authModeDraft.setDraft,
    networkPolicyRules,
    setNetworkPolicyRules,
    remoteCredentials,
    setRemoteCredentials,
    configBundleIds,
    setConfigBundleIds,
    agentEnvVars,
    handleAgentEnvVarChange,
    replaceLegacySelections,
    llmProxyBindings: llmProxy.bindings,
    baselineLLMProxyBindings: llmProxy.baseline,
    llmProxyStoredRaw: llmProxy.storedRaw,
    llmProxyStoredPresent: llmProxy.storedPresent,
    llmProxyInvalid: llmProxy.invalid,
    llmProxyConflict: llmProxy.conflict !== null,
    useObservedLLMProxyConflict: llmProxy.useObservedConflict,
    keepLocalLLMProxyConflict: llmProxy.keepLocalConflict,
    llmProxyCatalog: catalog.catalog,
    llmProxyCatalogState: catalog.state,
    retryLLMProxyCatalog: catalog.retry,
    llmProxyReferenceStatus: referenceStatus,
    setLLMProxyBinding: llmProxy.setBinding,
    removeLLMProxyBinding: llmProxy.removeBinding,
    clearLLMProxyBindings: llmProxy.clearAll,
    acknowledgeLLMProxySave: (config?: Record<string, string>) => llmProxy.acknowledgeSave(config),
    beginLLMProxySave: llmProxy.beginSave,
    endLLMProxySave: llmProxy.endSave,
    reset,
  };
}
