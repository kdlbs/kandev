import type { ProfileEnvVar } from "./types/http";

/** Only identities observed in the saved profile can authorize declaration removal. */
export function removedWorkspaceSlotIDs(saved?: ProfileEnvVar[], next?: ProfileEnvVar[]): string[] {
  if (!next) return [];
  const retained = new Set(next.map((value) => value.workspace_secret_slot_id).filter(Boolean));
  return (saved ?? []).flatMap((value) =>
    value.workspace_secret_slot_id && !retained.has(value.workspace_secret_slot_id)
      ? [value.workspace_secret_slot_id]
      : [],
  );
}
