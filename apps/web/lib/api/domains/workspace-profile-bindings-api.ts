import { fetchJson } from "../client";

export type WorkspaceProfileSlot = {
  slot_id: string;
  profile_kind: "agent" | "executor";
  profile_id: string;
  profile_name: string;
  key: string;
  revision: number;
  secret_id?: string;
  state: "bound" | "unbound" | "unavailable";
  can_manage: boolean;
};
export type WorkspaceProfileBindingInput = Pick<
  WorkspaceProfileSlot,
  "slot_id" | "profile_kind" | "profile_id"
> & {
  secret_id: string;
  expected_revision: number;
};
export type WorkspaceProfileBindingsResponse = { slots: WorkspaceProfileSlot[] };

export function listWorkspaceProfileBindings(workspaceId: string, signal?: AbortSignal) {
  return fetchJson<WorkspaceProfileBindingsResponse>(
    `/api/v1/workspaces/${encodeURIComponent(workspaceId)}/profile-secret-bindings`,
    { cache: "no-store", init: { signal } },
  );
}

/** Acknowledges only the changed rows committed by this patch. */
export function patchWorkspaceProfileBindings(
  workspaceId: string,
  bindings: WorkspaceProfileBindingInput[],
) {
  return fetchJson<WorkspaceProfileBindingsResponse>(
    `/api/v1/workspaces/${encodeURIComponent(workspaceId)}/profile-secret-bindings`,
    { init: { method: "PATCH", body: JSON.stringify({ bindings }) } },
  );
}
