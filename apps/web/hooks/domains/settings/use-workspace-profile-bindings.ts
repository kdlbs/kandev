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
  error: "denied" | "conflict" | "failed" | null;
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

async function loadBindingCatalog(
  workspaceId: string,
  setState: Dispatch<SetStateAction<BindingState>>,
  isCurrent: () => boolean,
  signal?: AbortSignal,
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
        secrets: [],
        catalogLoading: false,
        catalogFailed: true,
        error: failure(error),
      }));
  }
}

export function useWorkspaceProfileBindings(workspaceId: string) {
  const auth = useAppStore((state) => state.auth);
  const key = JSON.stringify([workspaceId, auth]);
  const currentKey = useRef(key);
  currentKey.current = key;
  const generation = useRef(0);
  const [state, setState] = useState<BindingState>(() => empty(key));
  const current = state.key === key ? state : empty(key);

  const load = async (signal?: AbortSignal) => {
    const request = ++generation.current;
    setState((old) => ({ ...(old.key === key ? old : empty(key)), loading: true, error: null }));
    try {
      const response = await listWorkspaceProfileBindings(workspaceId, signal);
      if (currentKey.current !== key || generation.current !== request || signal?.aborted) return;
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
        await loadBindingCatalog(
          workspaceId,
          setState,
          () => currentKey.current === key && generation.current === request && !signal?.aborted,
          signal,
        );
    } catch (error) {
      if (currentKey.current === key && generation.current === request && !signal?.aborted)
        setState((old) => ({
          ...old,
          loading: false,
          catalogLoading: false,
          error: failure(error),
        }));
    }
  };
  useEffect(() => {
    const controller = new AbortController();
    void load(controller.signal);
    return () => controller.abort();
    // The request owner is the authorized workspace and identity, not render-local closures.
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [key]);

  const save = async () => {
    const bindings = changedBindings(current);
    if (
      !bindings.length ||
      current.loading ||
      current.catalogLoading ||
      current.catalogFailed ||
      current.saving ||
      current.error === "denied"
    )
      return;
    const request = ++generation.current;
    setState((old) => ({ ...old, saving: true, error: null }));
    try {
      const response = await patchWorkspaceProfileBindings(workspaceId, bindings);
      if (currentKey.current !== key || generation.current !== request) return;
      setState((old) => ({
        ...old,
        slots: response.slots,
        saving: false,
        choices: Object.fromEntries(
          Object.entries(old.choices).filter(
            ([id, value]) =>
              !bindings.some((binding) => binding.slot_id === id && binding.secret_id === value),
          ),
        ),
      }));
    } catch (error) {
      if (currentKey.current === key && generation.current === request)
        setState((old) => ({ ...old, saving: false, error: failure(error) }));
    }
  };
  return {
    ...current,
    dirty: changedBindings(current).length > 0,
    save,
    reload: () => load(),
    selectedSecret: (slot: WorkspaceProfileSlot) =>
      current.choices[slot.slot_id] ?? slot.secret_id ?? "",
    setChoice: (slotId: string, secretId: string) => {
      if (currentKey.current !== key) return;
      setState((old) =>
        old.key === key ? { ...old, choices: { ...old.choices, [slotId]: secretId } } : old,
      );
    },
  };
}
