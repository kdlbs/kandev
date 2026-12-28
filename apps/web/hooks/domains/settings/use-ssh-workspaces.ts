import { useCallback, useEffect, useReducer, useRef } from "react";
import { removeSSHWorkspace, scanSSHWorkspaces } from "@/lib/api/domains/ssh-api";
import { ApiError } from "@/lib/api/client";
import type { SSHWorkspace, SSHWorkspaceScan } from "@/lib/types/http-ssh";

type State = {
  data: SSHWorkspaceScan | null;
  loading: boolean;
  failed: boolean;
  connectionChanged: boolean;
  removing: string | null;
  results: Record<string, string>;
};
const initial: State = {
  data: null,
  loading: false,
  failed: false,
  connectionChanged: false,
  removing: null,
  results: {},
};
export const sshWorkspaceKey = (row: SSHWorkspace) =>
  JSON.stringify([row.root, row.removal_id || row.name]);

function removalErrorCode(error: unknown): string {
  if (
    error instanceof ApiError &&
    error.body &&
    typeof error.body === "object" &&
    "code" in error.body &&
    typeof error.body.code === "string"
  )
    return error.body.code;
  return "failed";
}

export function useSSHWorkspaces(executorId: string) {
  const [state, update] = useReducer(
    (current: State, patch: Partial<State>) => ({ ...current, ...patch }),
    initial,
  );
  const generation = useRef(0);
  const active = useRef<AbortController | null>(null);
  useEffect(() => {
    update(initial);
    return () => {
      generation.current += 1;
      active.current?.abort();
      active.current = null;
    };
  }, [executorId]);
  const currentStamp = state.data?.connection_stamp;

  const scan = useCallback(async () => {
    if (active.current) return;
    const request = ++generation.current;
    const controller = new AbortController();
    active.current = controller;
    update({ loading: true, failed: false });
    try {
      const report = await scanSSHWorkspaces(executorId, { init: { signal: controller.signal } });
      if (request === generation.current)
        update({
          data: report,
          connectionChanged: false,
          ...(currentStamp !== report.connection_stamp ? { results: {} } : {}),
        });
    } catch {
      if (request === generation.current) update({ failed: true });
    } finally {
      if (request === generation.current) {
        active.current = null;
        update({ loading: false });
      }
    }
  }, [executorId, currentStamp]);

  const remove = useCallback(
    async (row: SSHWorkspace, acknowledgeUnknown: boolean) => {
      if (active.current || !state.data || state.failed || state.connectionChanged) return;
      const request = ++generation.current;
      const controller = new AbortController();
      active.current = controller;
      const key = sshWorkspaceKey(row);
      update({ removing: key });
      let changed = false;
      try {
        const selector = row.removal_id
          ? { removal_id: row.removal_id }
          : { root: row.root, name: row.name };
        const result = await removeSSHWorkspace(
          executorId,
          {
            expected_stamp: state.data.connection_stamp,
            ...selector,
            acknowledge_unknown: acknowledgeUnknown,
          },
          { init: { signal: controller.signal } },
        );
        if (request === generation.current)
          update({
            results: {
              ...state.results,
              [key]: result.removed ? "removed" : result.reason || "failed",
            },
          });
      } catch (error) {
        changed = removalErrorCode(error) === "connection_changed";
        if (request === generation.current)
          update(
            changed
              ? { connectionChanged: true, failed: true }
              : { results: { ...state.results, [key]: removalErrorCode(error) } },
          );
      } finally {
        if (request === generation.current) {
          active.current = null;
          update({ removing: null });
          if (!changed) await scan();
        }
      }
    },
    [executorId, state.data, state.failed, state.connectionChanged, state.results, scan],
  );

  return { ...state, scan, remove };
}
