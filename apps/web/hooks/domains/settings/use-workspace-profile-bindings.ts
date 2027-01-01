"use client";

import { useEffect, useRef, useState, type Dispatch, type SetStateAction } from "react";
import { useAppStore } from "@/components/state-provider";
import { listSecrets } from "@/lib/api/domains/secrets-api";
import { ApiError } from "@/lib/api/client";
import {
  listWorkspaceProfileBindings,
  patchWorkspaceProfileBindings,
  type WorkspaceProfileSlot,
  type WorkspaceProfileBindingInput,
} from "@/lib/api/domains/workspace-profile-bindings-api";
import type { SecretListItem } from "@/lib/types/http-secrets";

type BindingState = {
  key: string;
  slots: WorkspaceProfileSlot[];
  choices: Record<string, string>;
  secrets: SecretListItem[];
  loading: boolean;
  catalogLoading: boolean;
  catalogFailed: boolean;
  saving: boolean;
  error: "denied" | "conflict" | "failed" | "limit" | "refresh" | null;
  errorSlotId: string | null;
};
const empty = (key: string): BindingState => ({
  key,
  slots: [],
  choices: {},
  secrets: [],
  loading: true,
  catalogLoading: false,
  catalogFailed: false,
  saving: false,
  error: null,
  errorSlotId: null,
});

// Org entries in this workspace-scoped catalog already passed the server's eligibility check.
export function eligibleWorkspaceProfileSecrets(items: SecretListItem[], workspaceId: string) {
  return items.filter(
    (item) =>
      item.has_value &&
      (item.owner_kind === "org" ||
        (item.owner_kind === "workspace" && item.workspace_id === workspaceId)),
  );
}

function changedBindings(state: BindingState): WorkspaceProfileBindingInput[] {
  return state.slots
    .filter(
      (slot) =>
        slot.can_manage &&
        Object.hasOwn(state.choices, slot.slot_id) &&
        (state.choices[slot.slot_id] !== (slot.secret_id ?? "") || slot.state === "unavailable"),
    )
    .map((slot) => ({
      slot_id: slot.slot_id,
      profile_kind: slot.profile_kind,
      profile_id: slot.profile_id,
      secret_id: state.choices[slot.slot_id],
      expected_revision: slot.revision,
    }));
}
function failure(error: unknown): BindingState["error"] {
  if (error instanceof ApiError && error.status === 409) return "conflict";
  if (error instanceof ApiError && (error.status === 403 || error.status === 401)) return "denied";
  return "failed";
}

function bindingFailure(error: unknown): BindingState["error"] {
  if (error instanceof ApiError && error.status === 404) return "denied";
  return failure(error);
}

async function loadBindingCatalog(
  workspaceId: string,
  setState: Dispatch<SetStateAction<BindingState>>,
  {
    isCurrent,
    signal,
    afterCommit,
  }: { isCurrent: () => boolean; signal?: AbortSignal; afterCommit: boolean },
) {
  try {
    const items = await listSecrets({
      scope: "workspace",
      workspaceId,
      includeOrg: true,
      cache: "no-store",
      init: { signal },
    });
    if (isCurrent())
      setState((old) => ({
        ...old,
        secrets: eligibleWorkspaceProfileSecrets(items ?? [], workspaceId),
        catalogLoading: false,
        catalogFailed: false,
      }));
  } catch (error) {
    if (isCurrent())
      setState((old) => ({
        ...old,
        ...(failure(error) === "denied" ? withoutManagerMetadata(old) : { secrets: [] }),
        catalogLoading: false,
        catalogFailed: true,
        error: viewFailure(error, afterCommit),
      }));
  }
}

function viewFailure(error: unknown, afterCommit: boolean): BindingState["error"] {
  if (failure(error) === "denied") return "denied";
  return afterCommit ? "refresh" : "failed";
}

function bindingViewFailure(error: unknown, afterCommit: boolean): BindingState["error"] {
  if (bindingFailure(error) === "denied") return "denied";
  return afterCommit ? "refresh" : "failed";
}

type RequestOwner = {
  workspaceId: string;
  key: string;
  currentKey: { current: string };
  generation: { current: number };
  activeWrite: { current: { key: string; request: number } | null };
  setState: Dispatch<SetStateAction<BindingState>>;
};
function withoutManagerMetadata(state: BindingState): BindingState {
  return {
    ...state,
    secrets: [],
    choices: {},
    slots: state.slots.map((slot) => ({ ...slot, can_manage: false, secret_id: undefined })),
  };
}
async function loadBindings(owner: RequestOwner, signal?: AbortSignal, afterCommit = false) {
  const { workspaceId, key, currentKey, generation, setState } = owner;
  const request = ++generation.current;
  const isCurrent = () =>
    currentKey.current === key && generation.current === request && !signal?.aborted;
  setState((old) => ({
    ...(old.key === key ? old : empty(key)),
    loading: true,
    error: null,
    errorSlotId: null,
  }));
  try {
    const response = await listWorkspaceProfileBindings(workspaceId, signal);
    if (!isCurrent()) return;
    const slots = response.slots ?? [];
    const manager = slots.some((slot) => slot.can_manage);
    setState((old) => ({
      ...old,
      slots,
      loading: false,
      catalogLoading: manager,
      catalogFailed: false,
      secrets: manager ? old.secrets : [],
      choices: Object.fromEntries(
        Object.entries(old.choices).filter(([id]) =>
          slots.some((slot) => slot.slot_id === id && slot.can_manage),
        ),
      ),
    }));
    if (manager)
      await loadBindingCatalog(workspaceId, setState, { isCurrent, signal, afterCommit });
  } catch (error) {
    if (isCurrent())
      setState((old) => ({
        ...(bindingFailure(error) === "denied" ? withoutManagerMetadata(old) : old),
        loading: false,
        catalogLoading: false,
        error: bindingViewFailure(error, afterCommit),
      }));
  }
}
function safeErrorSlot(error: unknown, slots: WorkspaceProfileSlot[]): string | null {
  if (
    !(error instanceof ApiError) ||
    ![400, 409].includes(error.status) ||
    !error.body ||
    typeof error.body !== "object"
  )
    return null;
  const id = "slot_id" in error.body ? error.body.slot_id : undefined;
  return typeof id === "string" && slots.some((slot) => slot.slot_id === id && slot.can_manage)
    ? id
    : null;
}
function canSaveBindings(state: BindingState, bindings: WorkspaceProfileBindingInput[]) {
  return (
    bindings.length > 0 &&
    bindings.length <= 200 &&
    !state.loading &&
    !state.catalogLoading &&
    (!state.catalogFailed || bindings.every((binding) => !binding.secret_id)) &&
    !state.saving &&
    state.error !== "denied"
  );
}
async function saveBindings(owner: RequestOwner, current: BindingState) {
  const { workspaceId, key, currentKey, generation, setState } = owner;
  const bindings = changedBindings(current);
  if (bindings.length > 200) {
    setState((old) => ({ ...old, error: "limit", errorSlotId: null }));
    throw new ApiError("", 400, {});
  }
  if (!canSaveBindings(current, bindings) || owner.activeWrite.current?.key === key) return;
  const request = ++generation.current;
  owner.activeWrite.current = { key, request };
  setState((old) => ({ ...old, saving: true, error: null, errorSlotId: null }));
  try {
    const response = await patchWorkspaceProfileBindings(workspaceId, bindings);
    if (currentKey.current !== key || generation.current !== request) return;
    setState((old) => ({
      ...old,
      saving: false,
      slots: old.slots.map(
        (slot) => response.slots.find((ack) => ack.slot_id === slot.slot_id) ?? slot,
      ),
      choices: Object.fromEntries(
        Object.entries(old.choices).filter(
          ([id, value]) =>
            !bindings.some((binding) => binding.slot_id === id && binding.secret_id === value),
        ),
      ),
    }));
  } catch (error) {
    if (currentKey.current === key && generation.current === request) {
      setState((old) => ({
        ...(bindingFailure(error) === "denied" ? withoutManagerMetadata(old) : old),
        saving: false,
        error: bindingFailure(error),
        errorSlotId: safeErrorSlot(error, old.slots),
      }));
      if (bindingFailure(error) === "denied") await loadBindings(owner);
    }
    throw error;
  } finally {
    if (owner.activeWrite.current?.request === request) owner.activeWrite.current = null;
  }
  // The write is acknowledged before this fallible refresh of the current view.
  if (currentKey.current === key && generation.current === request)
    await loadBindings(owner, undefined, true);
}
export function useWorkspaceProfileBindings(workspaceId: string) {
  const auth = useAppStore((state) => state.auth);
  const key = JSON.stringify([workspaceId, auth]);
  const currentKey = useRef(key);
  currentKey.current = key;
  const generation = useRef(0);
  const activeWrite = useRef<{ key: string; request: number } | null>(null);
  const [state, setState] = useState<BindingState>(() => empty(key));
  const current = state.key === key ? state : empty(key);
  const owner = { workspaceId, key, currentKey, generation, activeWrite, setState };
  useEffect(() => {
    const controller = new AbortController();
    void loadBindings(owner, controller.signal);
    return () => controller.abort();
    // The request owner is the authorized workspace and identity, not render-local closures.
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [key]);
  const changes = changedBindings(current);
  return {
    ...current,
    error: changes.length > 200 ? ("limit" as const) : current.error,
    dirty: changes.length > 0,
    canSave: canSaveBindings(current, changes),
    save: () => saveBindings(owner, current),
    reload: () => {
      if (currentKey.current !== key || activeWrite.current?.key === key) return Promise.resolve();
      return loadBindings(owner);
    },
    discard: () =>
      setState((old) =>
        old.key === key ? { ...old, choices: {}, error: null, errorSlotId: null } : old,
      ),
    selectedSecret: (slot: WorkspaceProfileSlot) =>
      current.choices[slot.slot_id] ?? slot.secret_id ?? "",
    setChoice: (slotId: string, secretId: string) => {
      if (currentKey.current !== key) return;
      setState((old) => {
        const slot = old.slots.find((item) => item.slot_id === slotId);
        if (old.key !== key || !slot?.can_manage) return old;
        const choices = { ...old.choices };
        if (secretId === (slot.secret_id ?? "") && slot.state !== "unavailable")
          delete choices[slotId];
        else choices[slotId] = secretId;
        return {
          ...old,
          choices,
          error: old.error === "denied" ? old.error : null,
          errorSlotId: null,
        };
      });
    },
  };
}
