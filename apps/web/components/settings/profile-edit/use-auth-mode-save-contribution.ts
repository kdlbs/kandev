"use client";

import { useCallback, useEffect, useRef, useState } from "react";
import type { ExecutorProfileSavePayload } from "./use-executor-profile-save-contributor";
import {
  AUTH_MODE_CONFIG_KEY,
  parseAuthMode,
  type AgentAuthMode,
} from "./executor-profile-baselines";

export type AuthModeDraft = {
  draft: AgentAuthMode | null;
  baseline: AgentAuthMode | null;
};

/**
 * Separates the sparse auth-mode write from ordinary profile dirty tracking so
 * a successful mode save does not leave a second dirty state when the next
 * request omits the preserved key.
 */
export function useAuthModeSaveContribution(authMode?: AuthModeDraft) {
  const [savedMode, setSavedMode] = useState<AgentAuthMode | null>(authMode?.baseline ?? null);
  const baselineRef = useRef(authMode?.baseline ?? null);
  const draft = authMode?.draft ?? null;
  const baseline = authMode?.baseline ?? null;

  // A committed profile refresh adopts the new baseline. The guard avoids
  // re-dirtying a just-saved mode while the store update is still in flight.
  useEffect(() => {
    if (baselineRef.current === baseline) return;
    baselineRef.current = baseline;
    setSavedMode(baseline);
  }, [baseline]);

  // Compare the draft with the last acknowledged server mode. If the operator
  // changes the mode while a save is in flight, the completed request leaves
  // that newer draft dirty for a follow-up save.
  const pending = draft !== savedMode;
  // Acknowledge the mode actually present in the successful request, not the
  // draft captured when Save started.
  const markSaved = useCallback(
    (acknowledgedMode: AgentAuthMode | null) => setSavedMode(acknowledgedMode),
    [],
  );
  return { pending, markSaved };
}

/** Reads the explicit mode a successful profile request actually carried. */
export function payloadAuthMode(payload: ExecutorProfileSavePayload): AgentAuthMode | null {
  return parseAuthMode(payload.config);
}

/** Removes the sparse auth-mode key from a payload before revision comparison. */
export function stripAuthModeFromPayload(
  payload: ExecutorProfileSavePayload,
): ExecutorProfileSavePayload {
  if (!payload.config || !(AUTH_MODE_CONFIG_KEY in payload.config)) return payload;
  const config = { ...payload.config };
  delete config[AUTH_MODE_CONFIG_KEY];
  return { ...payload, config };
}
