"use client";

import { useCallback, useEffect, useMemo, useRef } from "react";
import { useAppStore, useAppStoreApi } from "@/components/state-provider";
import {
  getEnvironmentSetup,
  listEnvironmentSetupRevisions,
} from "@/lib/api/domains/environment-setup-api";
import {
  EMPTY_STATE,
  buildEnvironmentSetupActions,
  environmentSetupErrorMessageFromUnknown,
  isNotFoundError,
  readProfileState,
  type EnvironmentSetupStore,
} from "./environment-setup-actions";

let lastRequestId = 0;

/**
 * Loads the profile's snapshot into the store, and loads it again when an
 * update arrived while the request was in flight.
 */
async function loadEnvironmentSetupSnapshot(
  store: EnvironmentSetupStore,
  profileId: string,
): Promise<void> {
  const requestId = ++lastRequestId;
  const isNewest = () => readProfileState(store.getState(), profileId)?.requestId === requestId;
  store.getState().beginEnvironmentSetupLoad(profileId, requestId);
  try {
    const snapshot = await getEnvironmentSetup(profileId);
    if (isNewest()) store.getState().setEnvironmentSetupSnapshot(profileId, snapshot);
  } catch (error) {
    if (isNewest() && !isNotFoundError(error)) {
      store
        .getState()
        .setEnvironmentSetupError(profileId, environmentSetupErrorMessageFromUnknown(error));
    }
  }
  if (!isNewest()) return;
  store.getState().finishEnvironmentSetupLoad(profileId);
  if (readProfileState(store.getState(), profileId)?.stale) {
    await loadEnvironmentSetupSnapshot(store, profileId);
  }
}

/**
 * Read and mutate one profile's environment setup read model. The slice is
 * keyed by profile ID, so switching profiles never shows the previous
 * profile's proposal or check while the next request is in flight.
 */
export function useEnvironmentSetup(profileId: string | null | undefined, enabled = true) {
  const store = useAppStoreApi();
  const state = useAppStore((s) => readProfileState(s, profileId)) ?? EMPTY_STATE;
  const activeProfile = useRef(profileId);
  activeProfile.current = profileId;

  const loadSnapshot = useCallback(async () => {
    if (!profileId || !enabled) return;
    await loadEnvironmentSetupSnapshot(store, profileId);
  }, [enabled, profileId, store]);

  const loadRevisions = useCallback(async () => {
    if (!profileId || !enabled) return;
    try {
      const response = await listEnvironmentSetupRevisions(profileId);
      if (activeProfile.current !== profileId) return;
      store.getState().setEnvironmentSetupRevisions(profileId, response.revisions ?? []);
    } catch (error) {
      if (activeProfile.current !== profileId || isNotFoundError(error)) return;
      store
        .getState()
        .setEnvironmentSetupError(profileId, environmentSetupErrorMessageFromUnknown(error));
    }
  }, [enabled, profileId, store]);

  useEffect(() => {
    if (!profileId || !enabled) return;
    if (state.error && !state.stale) return;
    const live = readProfileState(store.getState(), profileId);
    if (live?.loading) return;
    if (state.loaded && !state.stale) return;
    void loadSnapshot();
  }, [enabled, loadSnapshot, profileId, state.error, state.loaded, state.stale, store]);

  const refresh = useCallback(async () => {
    await Promise.all([
      loadSnapshot(),
      state.revisionsLoaded ? loadRevisions() : Promise.resolve(),
    ]);
  }, [loadRevisions, loadSnapshot, state.revisionsLoaded]);

  const runMutation = useCallback(
    async <T>(action: () => Promise<T>): Promise<T> => {
      if (!profileId) throw new Error("Environment setup requires a profile");
      store.getState().setEnvironmentSetupError(profileId, null);
      try {
        const result = await action();
        store.getState().invalidateEnvironmentSetup(profileId);
        await refresh();
        return result;
      } catch (error) {
        if (activeProfile.current === profileId) {
          store
            .getState()
            .setEnvironmentSetupError(profileId, environmentSetupErrorMessageFromUnknown(error));
        }
        throw error;
      }
    },
    [profileId, refresh, store],
  );

  const actions = useMemo(
    () =>
      buildEnvironmentSetupActions(
        store,
        profileId,
        refresh,
        runMutation,
        () => activeProfile.current === profileId,
      ),
    [profileId, refresh, runMutation, store],
  );

  return {
    ...state,
    snapshot: state.snapshot,
    revision: state.selectedRevisionId
      ? (state.revisions.find((revision) => revision.id === state.selectedRevisionId) ?? null)
      : null,
    actions,
  };
}
