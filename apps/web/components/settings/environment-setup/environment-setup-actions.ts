"use client";

import type { useAppStoreApi } from "@/components/state-provider";
import {
  approveEnvironmentSetupRevision,
  cancelEnvironmentSetupCheck,
  cancelEnvironmentSetupRun,
  retryEnvironmentSetupRunCleanup,
  createEnvironmentSetupRevision,
  evaluateEnvironmentSetupReadiness,
  listEnvironmentSetupRevisions,
  removeEnvironmentSetup,
  requestEnvironmentSetupChanges,
  retryEnvironmentSetupCleanup,
  startEnvironmentSetupCheck,
  startEnvironmentSetupRun,
  type EnvironmentSetupReadinessRequest,
  type EnvironmentSetupRevisionInput,
  type EnvironmentSetupSecretBinding,
  type StartEnvironmentSetupRunRequest,
} from "@/lib/api/domains/environment-setup-api";
import type { EnvironmentSetupProfileState } from "@/lib/state/slices/environment-setup/types";
import { ApiError } from "@/lib/api/client";
import { t } from "@/lib/i18n";
import { environmentSetupErrorMessage } from "@/lib/settings/environment-setup-errors";

export const EMPTY_STATE: EnvironmentSetupProfileState = {
  snapshot: null,
  revisions: [],
  selectedRevisionId: null,
  loading: false,
  requestId: 0,
  loaded: false,
  revisionsLoaded: false,
  stale: false,
  error: null,
};

// i18n-exempt: internal invariant rejected as an Error; callers render localized API errors.
const PROFILE_REQUIRED_MESSAGE = "Environment setup requires a profile";

export type EnvironmentSetupStore = ReturnType<typeof useAppStoreApi>;
export type EnvironmentSetupRefresh = () => Promise<void>;
export type EnvironmentSetupMutation = <T>(action: () => Promise<T>) => Promise<T>;

export function environmentSetupErrorMessageFromUnknown(error: unknown): string {
  return environmentSetupErrorMessage(error, (key) => t(key));
}

export function isNotFoundError(error: unknown): boolean {
  return error instanceof ApiError && error.status === 404;
}

export function readProfileState(
  state: { environmentSetup: { byProfileId: Record<string, EnvironmentSetupProfileState> } },
  profileId: string | null | undefined,
): EnvironmentSetupProfileState | undefined {
  return profileId ? state.environmentSetup.byProfileId[profileId] : undefined;
}

function withProfile<T>(
  profileId: string | null | undefined,
  action: (profileId: string) => Promise<T>,
): Promise<T> {
  if (!profileId) return Promise.reject(new Error(PROFILE_REQUIRED_MESSAGE));
  return action(profileId);
}

export function buildEnvironmentSetupActions(
  store: EnvironmentSetupStore,
  profileId: string | null | undefined,
  refresh: EnvironmentSetupRefresh,
  runMutation: EnvironmentSetupMutation,
  isActive: () => boolean,
) {
  return {
    refresh,
    loadRevisions: () => loadEnvironmentSetupRevisions(store, profileId, isActive),
    selectRevision: (revisionId: string | null) => {
      if (profileId) store.getState().setEnvironmentSetupSelectedRevision(profileId, revisionId);
    },
    clearError: () => {
      if (profileId) store.getState().setEnvironmentSetupError(profileId, null);
    },
    createRevision: (input: EnvironmentSetupRevisionInput) =>
      runMutation(() =>
        withProfile(profileId, async (id) => {
          const revision = await createEnvironmentSetupRevision(id, input);
          store.getState().setEnvironmentSetupSelectedRevision(id, revision.id);
          return revision;
        }),
      ),
    removeSetup: () => runMutation(() => withProfile(profileId, removeEnvironmentSetup)),
    startRun: (input: StartEnvironmentSetupRunRequest) =>
      runMutation(() => withProfile(profileId, (id) => startEnvironmentSetupRun(id, input))),
    cancelRun: (runId: string) =>
      runMutation(() => withProfile(profileId, (id) => cancelEnvironmentSetupRun(id, runId))),
    retryRunCleanup: (runId: string) =>
      runMutation(() => withProfile(profileId, (id) => retryEnvironmentSetupRunCleanup(id, runId))),
    approve: (revisionId: string, digest: string, bindings: EnvironmentSetupSecretBinding[]) =>
      runMutation(() =>
        withProfile(profileId, (id) =>
          approveEnvironmentSetupRevision(id, revisionId, {
            digest,
            secret_bindings: bindings,
          }),
        ),
      ),
    requestChanges: (revisionId: string, message: string) =>
      runMutation(() =>
        withProfile(profileId, (id) => requestEnvironmentSetupChanges(id, revisionId, message)),
      ),
    startCheck: (input: { kind: "verify" | "agents"; agent_profile_ids?: string[] }) =>
      runMutation(() => withProfile(profileId, (id) => startEnvironmentSetupCheck(id, input))),
    cancelCheck: (checkId: string) =>
      runMutation(() => withProfile(profileId, (id) => cancelEnvironmentSetupCheck(id, checkId))),
    retryCleanup: (checkId: string) =>
      runMutation(() => withProfile(profileId, (id) => retryEnvironmentSetupCleanup(id, checkId))),
    evaluateReadiness: (input: EnvironmentSetupReadinessRequest) =>
      evaluateEnvironmentSetupReadiness(profileId ?? "", input),
  };
}

async function loadEnvironmentSetupRevisions(
  store: EnvironmentSetupStore,
  profileId: string | null | undefined,
  isActive: () => boolean,
) {
  if (!profileId) return;
  try {
    const response = await listEnvironmentSetupRevisions(profileId);
    if (!isActive()) return;
    store.getState().setEnvironmentSetupRevisions(profileId, response.revisions ?? []);
  } catch (error) {
    if (!isActive() || isNotFoundError(error)) return;
    store
      .getState()
      .setEnvironmentSetupError(profileId, environmentSetupErrorMessageFromUnknown(error));
  }
}
