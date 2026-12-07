import { useCallback, useEffect, useRef, useState } from "react";
import { useAppStoreApi } from "@/components/state-provider";
import { searchTasks } from "@/lib/api/domains/office-api";
import { generateUUID } from "@/lib/utils";
import type { OfficeTask } from "@/lib/state/slices/office/types";
import {
  beginOfficeTaskSummaryRead,
  releaseOfficeTaskSummaryOwner,
} from "./task-summary-ownership";

const DEBOUNCE_MS = 300;

/**
 * Manages server-side task search with debounce.
 * Returns current search results (null when no active search) and
 * a handler to trigger searches.
 */
export function useServerSearch(workspaceId: string | null) {
  const store = useAppStoreApi();
  const [summaryOwner] = useState(() => `office:task-search:${generateUUID()}`);
  const [results, setResults] = useState<OfficeTask[] | null>(null);
  const debounceRef = useRef<ReturnType<typeof setTimeout> | null>(null);
  const requestGeneration = useRef(0);

  const releaseTaskSummaryOwner = useCallback(() => {
    releaseOfficeTaskSummaryOwner(store, summaryOwner);
  }, [store, summaryOwner]);

  const patchSearchResult = useCallback(
    (taskId: string, patch: Partial<OfficeTask>, shouldKeep?: (task: OfficeTask) => boolean) => {
      setResults(
        (current) =>
          current?.flatMap((task) => {
            if (task.id !== taskId) return [task];
            const updated = { ...task, ...patch };
            return shouldKeep && !shouldKeep(updated) ? [] : [updated];
          }) ?? current,
      );
    },
    [],
  );

  const search = useCallback(
    (query: string) => {
      const generation = ++requestGeneration.current;
      if (debounceRef.current) clearTimeout(debounceRef.current);

      if (!query.trim()) {
        setResults(null);
        releaseTaskSummaryOwner();
        return;
      }
      if (!workspaceId) {
        setResults(null);
        releaseTaskSummaryOwner();
        return;
      }

      debounceRef.current = setTimeout(() => {
        const summaryRead = beginOfficeTaskSummaryRead(store, summaryOwner);
        searchTasks(workspaceId, query)
          .then((res) => {
            if (requestGeneration.current !== generation) return;
            const tasks = res.tasks ?? [];
            summaryRead.accept(tasks);
            setResults(tasks);
          })
          .catch(() => {
            if (requestGeneration.current === generation) {
              setResults(null);
              releaseTaskSummaryOwner();
            }
          })
          .finally(() => summaryRead.finish());
      }, DEBOUNCE_MS);
    },
    [workspaceId, releaseTaskSummaryOwner, store, summaryOwner],
  );

  useEffect(() => {
    setResults(null);
    return () => {
      requestGeneration.current += 1;
      if (debounceRef.current) clearTimeout(debounceRef.current);
      releaseTaskSummaryOwner();
    };
  }, [workspaceId, releaseTaskSummaryOwner]);

  return { searchResults: results, triggerSearch: search, patchSearchResult };
}
