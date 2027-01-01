import { serializeSettingsRevision } from "../settings-save-revision";
import { stripAuthModeFromPayload } from "./use-auth-mode-save-contribution";
import type { ExecutorProfileSavePayload } from "./use-executor-profile-save-contributor";

/** Server-assigned slot IDs do not represent edits to an Executor declaration. */
export function executorProfileRevision(payload: ExecutorProfileSavePayload): string {
  const modeFree = stripAuthModeFromPayload(payload);
  const env_vars = modeFree.env_vars.map(
    ({ workspace_secret_slot_id, workspace_provided, ...value }) => ({
      ...value,
      ...((workspace_provided ?? Boolean(workspace_secret_slot_id))
        ? { workspace_provided: true }
        : {}),
    }),
  );
  return serializeSettingsRevision({ ...modeFree, env_vars });
}
