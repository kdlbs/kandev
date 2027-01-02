"use client";

import { useEffect, useRef, useState } from "react";

import { useKubernetesSessionImpact } from "@/hooks/domains/settings/use-kubernetes-settings";
import { isKubernetesExecutorDirty, type KubernetesExecutorForm } from "../kubernetes-config";
import { requireKubernetesSessionSaveConfirmation } from "../kubernetes-save-confirmation";
import { useSettingsSaveContributor } from "../settings-save-provider";
import { serializeSettingsRevision } from "../settings-save-revision";
import { executorProfileRevision } from "./executor-profile-revision";
import type { ExecutorProfileSavePayload } from "./use-executor-profile-save-contributor";
import {
  payloadAuthMode,
  stripAuthModeFromPayload,
  useAuthModeSaveContribution,
  type AuthModeDraft,
} from "./use-auth-mode-save-contribution";

type KubernetesProfilePageSaveOptions = {
  enabled: boolean;
  executorId: string;
  profileId: string;
  connectionForm: KubernetesExecutorForm;
  connectionBaseline: KubernetesExecutorForm;
  profilePayload: ExecutorProfileSavePayload;
  authMode?: AuthModeDraft;
  isRemote: boolean;
  gitIdentityLoaded: boolean;
  connectionLoaded: boolean;
  canManage: boolean;
  invalidReason?: string;
  invalidFields?: import("../settings-save-provider").SettingsInvalidField[];
  onInvalid?: () => void;
  saveConnection: (form: KubernetesExecutorForm) => Promise<void>;
  markConnectionSaved: (form: KubernetesExecutorForm) => void;
  saveProfile: (payload: ExecutorProfileSavePayload) => Promise<void>;
  discard: () => void;
};

function kubernetesSaveKind(connectionDirty: boolean, profileDirty: boolean) {
  if (connectionDirty && profileDirty) return "connection_and_workload" as const;
  return connectionDirty ? ("connection" as const) : ("workload" as const);
}

function profileHasPendingChanges(
  revision: string,
  savedRevision: string,
  authPending: boolean,
): boolean {
  return revision !== savedRevision || authPending;
}

function canSaveProfilePage(
  enabled: boolean,
  baselineReady: boolean,
  canManage: boolean,
  invalidReason: string | undefined,
  invalidFields: import("../settings-save-provider").SettingsInvalidField[] | undefined,
): boolean {
  if (!enabled || !baselineReady || !canManage) return false;
  if (invalidReason) return false;
  return !invalidFields || invalidFields.length === 0;
}

export function useKubernetesProfilePageSaveContributor({
  enabled,
  executorId,
  profileId,
  connectionForm,
  connectionBaseline,
  profilePayload,
  authMode,
  isRemote,
  gitIdentityLoaded,
  connectionLoaded,
  canManage,
  invalidReason,
  invalidFields,
  onInvalid,
  saveConnection,
  markConnectionSaved,
  saveProfile,
  discard,
}: KubernetesProfilePageSaveOptions): boolean {
  const sessionImpact = useKubernetesSessionImpact(executorId, enabled);
  const auth = useAuthModeSaveContribution(authMode);
  const modeFreePayload = stripAuthModeFromPayload(profilePayload);
  const profileRevision = executorProfileRevision(modeFreePayload);
  const connectionDirty = isKubernetesExecutorDirty(connectionForm, connectionBaseline);
  const [savedProfileRevision, setSavedProfileRevision] = useState(profileRevision);
  const [baselineReady, setBaselineReady] = useState(!isRemote && connectionLoaded);
  const latestProfile = useRef({
    payload: profilePayload,
    revision: profileRevision,
    baselineMode: authMode?.baseline ?? null,
  });
  latestProfile.current = {
    payload: profilePayload,
    revision: profileRevision,
    baselineMode: authMode?.baseline ?? null,
  };

  useEffect(() => {
    if (!baselineReady && connectionLoaded && gitIdentityLoaded) {
      setSavedProfileRevision(profileRevision);
      setBaselineReady(true);
    }
  }, [baselineReady, connectionLoaded, gitIdentityLoaded, profileRevision]);

  const profileDirty = profileHasPendingChanges(
    profileRevision,
    savedProfileRevision,
    auth.pending,
  );
  const revision = serializeSettingsRevision({
    connection: connectionForm,
    profile: modeFreePayload,
    authMode: auth.pending ? authMode?.draft : null,
  });
  const handleSave = async () => {
    const count = await sessionImpact.loadActiveSessionCount();
    requireKubernetesSessionSaveConfirmation(
      kubernetesSaveKind(connectionDirty, profileDirty),
      count,
    );
    if (connectionDirty) {
      await saveConnection(connectionForm);
      markConnectionSaved(connectionForm);
    }
    if (profileDirty) {
      const latest = latestProfile.current;
      await saveProfile(latest.payload);
      setSavedProfileRevision(latest.revision);
      // The request may have been built after the mode changed again: the
      // saved mode comes from the payload that actually succeeded.
      auth.markSaved(payloadAuthMode(latest.payload) ?? latest.baselineMode);
    }
  };

  useSettingsSaveContributor({
    id: `kubernetes-profile-page:${profileId}`,
    revision,
    isDirty: enabled && baselineReady && canManage && (connectionDirty || profileDirty),
    canSave: canSaveProfilePage(enabled, baselineReady, canManage, invalidReason, invalidFields),
    invalidReason,
    invalidFields,
    onInvalid,
    save: handleSave,
    discard,
  });
  return baselineReady;
}
