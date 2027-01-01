"use client";

import { useCallback, useEffect, useRef, useState } from "react";
import { agentProfileId as toAgentProfileId } from "@/lib/types/ids";
import {
  applyFailedRouteAutoRetryPatch,
  failedRouteAutoRetryFromProfile,
  failedRouteAutoRetryMaxDraftValue,
  type DynamicFailedRouteAutoRetryDraft,
} from "@/components/settings/dynamic-agent-profile-routing-settings";
import { moveTierCandidate, removeTierCandidate, toggleTierJoin } from "./ordered-dynamic-tiers";
import type { AgentProfile } from "@/lib/types/http";
import type {
  DynamicAgentCandidate,
  DynamicAgentPolicy,
  DynamicErrorClass,
  DynamicErrorPolicy,
  DynamicTiersActivation,
} from "@/lib/types/agent-profile";
import {
  isProfileRevisionNewer,
  reconcileAgentProfileSnapshot,
  sameEditableProfile,
} from "@/components/settings/agent-profile-reconciliation";

type DynamicAgentProfileEditorDraftProps = {
  profile: AgentProfile;
  onDraftChange?: (patch: Pick<AgentProfile, "name" | "dynamic" | "enabled">) => void;
};

export type DynamicAgentProfileEditorDraft = {
  name: string;
  candidates: DynamicAgentCandidate[];
  profileEnabled: boolean;
  midTurnFailoverEnabled: boolean;
  failedRouteAutoRetry: DynamicFailedRouteAutoRetryDraft;
  tiersActivation: DynamicTiersActivation;
  activateTiers: boolean;
  tiersEditable: boolean;
  dynamicVersion: number;
  currentProfile: AgentProfile;
  savedProfile: AgentProfile;
  hasExternalConflict: boolean;
  updateName: (name: string) => void;
  updateProfileEnabled: (enabled: boolean) => void;
  updateMidTurnFailoverEnabled: (enabled: boolean) => void;
  updateFailedRouteAutoRetry: (patch: Partial<DynamicFailedRouteAutoRetryDraft>) => void;
  activateSavedTiers: () => void;
  addCandidate: (executionProfileId: string) => void;
  moveCandidate: (index: number, direction: -1 | 1) => void;
  removeCandidate: (index: number) => void;
  toggleJoin: (index: number) => void;
  updateCandidate: (index: number, patch: Partial<DynamicAgentCandidate>) => void;
  updateCandidatePolicy: (
    index: number,
    errorClass: DynamicErrorClass,
    patch: Partial<DynamicErrorPolicy>,
  ) => void;
  applyProfile: (profile: AgentProfile) => void;
  markProfileSubmitted: (profile: AgentProfile | null) => void;
  acceptProfileSaveResponse: (profile: AgentProfile, submitted: AgentProfile) => void;
  reset: () => void;
};

const defaultDynamicErrorPolicy = (): DynamicErrorPolicy => ({
  retry: { enabled: false, maxRetries: 0, initialIntervalSeconds: 0 },
  waitForReset: { enabled: false, maxWaitSeconds: 0 },
  onExhausted: "skip",
});

const defaultDynamicPolicy = (): DynamicAgentPolicy => ({
  version: 1,
  transient: defaultDynamicErrorPolicy(),
  hard: defaultDynamicErrorPolicy(),
  unclassified: { enabled: false, consecutiveFailureThreshold: 0 },
});

// eslint-disable-next-line max-params -- revision identity keeps each editable field explicit.
export function dynamicDraftRevision(
  name: string,
  candidates: DynamicAgentCandidate[],
  enabled: boolean,
  midTurnFailoverEnabled = false,
  tiersActivation: DynamicTiersActivation = "active",
  activateTiers = false,
  failedRouteAutoRetry?: DynamicFailedRouteAutoRetryDraft,
): string {
  return JSON.stringify({
    name,
    candidates,
    enabled,
    midTurnFailoverEnabled,
    tiersActivation,
    activateTiers,
    failedRouteAutoRetry,
  });
}

function profileActivation(profile: AgentProfile): DynamicTiersActivation | undefined {
  return profile.dynamic?.tiersActivation;
}

// eslint-disable-next-line max-lines-per-function -- coordinates one draft and its candidate mutations.
export function useDynamicAgentProfileEditorDraft({
  profile,
  onDraftChange,
}: DynamicAgentProfileEditorDraftProps): DynamicAgentProfileEditorDraft {
  const [name, setName] = useState(profile.name);
  const [candidates, setCandidates] = useState<DynamicAgentCandidate[]>(
    profile.dynamic?.candidates ?? [],
  );
  const [profileEnabled, setProfileEnabled] = useState(profile.enabled !== false);
  const [midTurnFailoverEnabled, setMidTurnFailoverEnabled] = useState(
    profile.dynamic?.midTurnFailoverEnabled === true,
  );
  const [failedRouteAutoRetry, setFailedRouteAutoRetry] = useState(() =>
    failedRouteAutoRetryFromProfile(profile),
  );
  const [storedActivation, setStoredActivation] = useState<DynamicTiersActivation | undefined>(
    profileActivation(profile),
  );
  const [activateTiers, setActivateTiers] = useState(false);
  const tiersActivation: DynamicTiersActivation = storedActivation ?? "active";
  const tiersEditable = tiersActivation === "active" || tiersActivation === "legacy";
  const [dynamicVersion, setDynamicVersion] = useState(profile.dynamic?.version ?? 1);
  const [savedProfile, setSavedProfile] = useState(profile);
  const [hasExternalConflict, setHasExternalConflict] = useState(false);
  const previousProfileRef = useRef(profile);
  const submittedProfileRef = useRef<AgentProfile | null>(null);
  const savedProfileRef = useRef(savedProfile);
  const currentProfileRef = useRef(profile);

  const currentProfile = {
    ...profile,
    name,
    enabled: profileEnabled,
    dynamic: {
      version: dynamicVersion,
      candidates,
      midTurnFailoverEnabled,
      failedRouteAutoRetryEnabled: failedRouteAutoRetry.enabled,
      failedRouteAutoRetryMax: failedRouteAutoRetryMaxDraftValue(failedRouteAutoRetry),
      ...(storedActivation ? { tiersActivation: storedActivation } : {}),
    },
  };
  savedProfileRef.current = savedProfile;
  currentProfileRef.current = currentProfile;

  // eslint-disable-next-line max-params -- draft notification mirrors the editable fields.
  const notifyDraft = (
    nextName: string,
    nextCandidates: DynamicAgentCandidate[],
    nextEnabled = profileEnabled,
    nextMidTurnFailover = midTurnFailoverEnabled,
    nextTiersActivation: DynamicTiersActivation | undefined = storedActivation,
    nextFailedRouteAutoRetry: DynamicFailedRouteAutoRetryDraft = failedRouteAutoRetry,
  ) => {
    onDraftChange?.({
      name: nextName,
      enabled: nextEnabled,
      dynamic: {
        version: dynamicVersion,
        candidates: nextCandidates,
        midTurnFailoverEnabled: nextMidTurnFailover,
        failedRouteAutoRetryEnabled: nextFailedRouteAutoRetry.enabled,
        failedRouteAutoRetryMax: failedRouteAutoRetryMaxDraftValue(nextFailedRouteAutoRetry),
        ...(nextTiersActivation ? { tiersActivation: nextTiersActivation } : {}),
      },
    });
  };

  const updateName = (nextName: string) => {
    setName(nextName);
    notifyDraft(nextName, candidates);
  };

  const updateProfileEnabled = (enabled: boolean) => {
    setProfileEnabled(enabled);
    notifyDraft(name, candidates, enabled);
  };

  const updateMidTurnFailoverEnabled = (enabled: boolean) => {
    setMidTurnFailoverEnabled(enabled);
    notifyDraft(name, candidates, profileEnabled, enabled);
  };

  const updateFailedRouteAutoRetry = (patch: Partial<DynamicFailedRouteAutoRetryDraft>) => {
    const next = applyFailedRouteAutoRetryPatch(
      failedRouteAutoRetry,
      patch,
      failedRouteAutoRetryFromProfile(savedProfileRef.current),
    );
    setFailedRouteAutoRetry(next);
    notifyDraft(name, candidates, profileEnabled, midTurnFailoverEnabled, storedActivation, next);
  };

  const activateSavedTiers = () => {
    setStoredActivation("active");
    setActivateTiers(true);
    notifyDraft(name, candidates, profileEnabled, midTurnFailoverEnabled, "active");
  };

  const addCandidate = (executionProfileId: string) => {
    setCandidates((current) => {
      const next = [
        ...current,
        {
          position: current.length,
          executionProfileId: toAgentProfileId(executionProfileId),
          enabled: true,
          policies: defaultDynamicPolicy(),
        },
      ];
      notifyDraft(name, next);
      return next;
    });
  };

  const moveCandidate = (index: number, direction: -1 | 1) => {
    setCandidates((current) => {
      if (tiersEditable) {
        const next = moveTierCandidate(current, index, direction);
        notifyDraft(name, next);
        return next;
      }
      const target = index + direction;
      if (target < 0 || target >= current.length) return current;
      const next = [...current];
      [next[index], next[target]] = [next[target], next[index]];
      const reordered = next.map((candidate, position) => ({ ...candidate, position }));
      notifyDraft(name, reordered);
      return reordered;
    });
  };

  const removeCandidate = (index: number) => {
    setCandidates((current) => {
      if (tiersEditable) {
        const next = removeTierCandidate(current, index);
        notifyDraft(name, next);
        return next;
      }
      const next = current
        .filter((_, candidateIndex) => candidateIndex !== index)
        .map((candidate, position) => ({ ...candidate, position }));
      notifyDraft(name, next);
      return next;
    });
  };

  const updateCandidate = (index: number, patch: Partial<DynamicAgentCandidate>) => {
    setCandidates((current) => {
      const next = current.map((candidate, candidateIndex) =>
        candidateIndex === index ? { ...candidate, ...patch } : candidate,
      );
      notifyDraft(name, next);
      return next;
    });
  };

  const toggleJoin = (index: number) => {
    if (!tiersEditable) return;
    setCandidates((current) => {
      const next = toggleTierJoin(current, index);
      notifyDraft(name, next);
      return next;
    });
  };

  const updateCandidatePolicy = (
    index: number,
    errorClass: DynamicErrorClass,
    patch: Partial<DynamicErrorPolicy>,
  ) => {
    setCandidates((current) => {
      const next = current.map((candidate, candidateIndex) =>
        candidateIndex === index
          ? {
              ...candidate,
              policies: {
                ...candidate.policies,
                [errorClass]: { ...candidate.policies[errorClass], ...patch },
              },
            }
          : candidate,
      );
      notifyDraft(name, next);
      return next;
    });
  };

  const reset = () => {
    const nextProfile = savedProfileRef.current;
    setName(nextProfile.name);
    setProfileEnabled(nextProfile.enabled !== false);
    setCandidates(nextProfile.dynamic?.candidates ?? []);
    setMidTurnFailoverEnabled(nextProfile.dynamic?.midTurnFailoverEnabled === true);
    setFailedRouteAutoRetry(failedRouteAutoRetryFromProfile(nextProfile));
    setStoredActivation(profileActivation(nextProfile));
    setActivateTiers(false);
    setDynamicVersion(nextProfile.dynamic?.version ?? 1);
    setHasExternalConflict(false);
    submittedProfileRef.current = null;
  };

  const applyProfile = useCallback((nextProfile: AgentProfile) => {
    setName(nextProfile.name);
    setProfileEnabled(nextProfile.enabled !== false);
    setCandidates(nextProfile.dynamic?.candidates ?? []);
    setMidTurnFailoverEnabled(nextProfile.dynamic?.midTurnFailoverEnabled === true);
    setFailedRouteAutoRetry(failedRouteAutoRetryFromProfile(nextProfile));
    setStoredActivation(profileActivation(nextProfile));
    setActivateTiers(false);
    setDynamicVersion(nextProfile.dynamic?.version ?? 1);
  }, []);

  const markProfileSubmitted = useCallback((submitted: AgentProfile | null) => {
    submittedProfileRef.current = submitted;
  }, []);

  const acceptProfileSaveResponse = useCallback(
    (nextProfile: AgentProfile, submitted: AgentProfile) => {
      const saved = savedProfileRef.current;
      // The WebSocket can deliver this exact revision before the PATCH response.
      const alreadyObserved =
        nextProfile.updatedAt === saved.updatedAt && sameEditableProfile(nextProfile, saved);
      if (!alreadyObserved && !isProfileRevisionNewer(nextProfile, saved)) {
        submittedProfileRef.current = null;
        return;
      }
      setSavedProfile(nextProfile);
      if (sameEditableProfile(currentProfileRef.current, submitted)) {
        applyProfile(nextProfile);
      } else if (nextProfile.dynamic) {
        // Keep edits made during the request on the version acknowledged by this save.
        setDynamicVersion(nextProfile.dynamic.version);
      }
      setActivateTiers(false);
      setHasExternalConflict(false);
      submittedProfileRef.current = null;
    },
    [applyProfile],
  );

  useEffect(() => {
    const previous = previousProfileRef.current;
    previousProfileRef.current = profile;
    if (profile.id !== previous.id) {
      submittedProfileRef.current = null;
      setSavedProfile(profile);
      applyProfile(profile);
      setHasExternalConflict(false);
      return;
    }

    const result = reconcileAgentProfileSnapshot({
      previous,
      incoming: profile,
      draft: currentProfileRef.current,
      saved: savedProfileRef.current,
      submitted: submittedProfileRef.current,
      conflicted: hasExternalConflict,
    });
    if (result.kind === "ignored") return;
    setSavedProfile(result.saved);
    if (!sameEditableProfile(result.draft, currentProfileRef.current)) applyProfile(result.draft);
    setHasExternalConflict(result.conflicted);
    if (result.kind === "own-acknowledgement") submittedProfileRef.current = null;
  }, [applyProfile, hasExternalConflict, profile]);

  return {
    name,
    candidates,
    profileEnabled,
    midTurnFailoverEnabled,
    failedRouteAutoRetry,
    tiersActivation,
    activateTiers,
    tiersEditable,
    dynamicVersion,
    currentProfile,
    savedProfile,
    hasExternalConflict,
    updateName,
    updateProfileEnabled,
    updateMidTurnFailoverEnabled,
    updateFailedRouteAutoRetry,
    activateSavedTiers,
    addCandidate,
    moveCandidate,
    removeCandidate,
    toggleJoin,
    updateCandidate,
    updateCandidatePolicy,
    applyProfile,
    markProfileSubmitted,
    acceptProfileSaveResponse,
    reset,
  };
}
