import { useEffect, useMemo, useReducer, useState } from "react";
import { getRepositoryUsage, type RepositoryUsage } from "@/lib/api/domains/repository-usage-api";

const EMPTY: RepositoryUsage[] = [];

export function useRepositoryUsage(workspaceId: string | null, user: string, enabled: boolean) {
  const [generation, refresh] = useReducer((previous: number) => previous + 1, 0);
  const request = useMemo(
    () => (enabled && workspaceId ? { workspaceId, user, generation } : null),
    [enabled, workspaceId, user, generation],
  );
  const [result, setResult] = useState<{
    request: NonNullable<typeof request>;
    usage: RepositoryUsage[];
  }>();
  useEffect(() => {
    if (!request) return;
    const controller = new AbortController();
    void getRepositoryUsage(request.workspaceId, controller.signal)
      .then((usage) => {
        if (!controller.signal.aborted) setResult({ request, usage });
      })
      .catch(() => {
        // The original list remains usable when history is unavailable.
      });
    return () => controller.abort();
  }, [request]);
  return { usage: result?.request === request ? result.usage : EMPTY, refresh };
}
