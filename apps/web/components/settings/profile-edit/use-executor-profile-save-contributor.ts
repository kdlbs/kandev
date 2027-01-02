"use client";

import { useEffect, useState } from "react";
import { useKubernetesSessionImpact } from "@/hooks/domains/settings/use-kubernetes-settings";
import { executorProfileRevision } from "./executor-profile-revision";
import type { ProfileEnvVar } from "@/lib/types/http";
import { saveWithKubernetesSessionConfirmation } from "../kubernetes-save-confirmation";
import { useSettingsSaveContributor } from "../settings-save-provider";
import { serializeSettingsRevision } from "../settings-save-revision";
import {
  payloadAuthMode,
  useAuthModeSaveContribution,
  type AuthModeDraft,
} from "./use-auth-mode-save-contribution";

export type ExecutorProfileSavePayload = {
  name: string;
  mcp_policy?: string;
  config?: Record<string, string>;
  prepare_script?: string;
  cleanup_script: string;
  env_vars: ProfileEnvVar[];
};

// A binding can force an explicit managed mode on the wire without the
// operator changing the mode control. That implicit value must not dirty the
// mode contribution after the request succeeds.
function acknowledgedAuthMode(
  payload: ExecutorProfileSavePayload,
  authMode?: AuthModeDraft,
): AuthModeDraft["draft"] {
  const payloadMode = payloadAuthMode(payload);
  const binding = payload.config?.llm_proxy_bindings;
  const bindingForcesManaged = Boolean(binding) && binding !== "{}" && payloadMode === "managed";
  if (bindingForcesManaged && (authMode?.draft ?? null) === null) return null;
  return payloadMode ?? authMode?.draft ?? authMode?.baseline ?? null;
}

type ExecutorProfileSaveContributorOptions = {
  enabled?: boolean;
  executorId: string;
  profileId: string;
  payload: ExecutorProfileSavePayload;
  authMode?: AuthModeDraft;
  isRemote: boolean;
  gitIdentityLoaded: boolean;
  isKubernetes: boolean;
  canManageKubernetes: boolean;
  invalidReason?: string;
  invalidFields?: import("../settings-save-provider").SettingsInvalidField[];
  onInvalid?: () => void;
  save: (payload: ExecutorProfileSavePayload) => Promise<void>;
  discard: () => void;
};

export function useExecutorProfileSaveContributor({
  enabled = true,
  executorId,
  profileId,
  payload,
  authMode,
  isRemote,
  gitIdentityLoaded,
  isKubernetes,
  canManageKubernetes,
  invalidReason,
  invalidFields,
  onInvalid,
  save,
  discard,
}: ExecutorProfileSaveContributorOptions): boolean {
  const sessionImpact = useKubernetesSessionImpact(executorId, enabled && isKubernetes);
  const auth = useAuthModeSaveContribution(authMode);
  const payloadRevision = executorProfileRevision(payload);
  const revision = serializeSettingsRevision({
    payloadRevision,
    authMode: auth.pending ? authMode?.draft : null,
  });
  const [savedRevision, setSavedRevision] = useState(payloadRevision);
  const [baselineReady, setBaselineReady] = useState(!isRemote);
  useEffect(() => {
    if (!baselineReady && gitIdentityLoaded) {
      setSavedRevision(payloadRevision);
      setBaselineReady(true);
    }
  }, [baselineReady, gitIdentityLoaded, payloadRevision]);

  const handleSave = async () => {
    if (!isKubernetes) {
      await save(payload);
    } else {
      await saveWithKubernetesSessionConfirmation({
        kind: "workload",
        loadActiveSessionCount: sessionImpact.loadActiveSessionCount,
        save: () => save(payload),
      });
    }
    setSavedRevision(payloadRevision);
    auth.markSaved(acknowledgedAuthMode(payload, authMode));
  };
  const allowed = !isKubernetes || canManageKubernetes;
  const isDirty = payloadRevision !== savedRevision || auth.pending;
  useSettingsSaveContributor({
    id: `executor-profile:${profileId}`,
    revision,
    isDirty: enabled && baselineReady && allowed && isDirty,
    canSave: enabled && baselineReady && allowed && !invalidReason && !invalidFields?.length,
    invalidReason,
    invalidFields,
    onInvalid,
    save: handleSave,
    discard,
  });
  return baselineReady;
}
