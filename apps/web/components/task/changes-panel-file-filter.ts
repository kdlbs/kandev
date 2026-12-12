"use client";

import { useCallback, useDeferredValue, useMemo, useRef, useState } from "react";
import type { ChangeEvent } from "react";
import type { ChangedFile } from "./changes-panel-helpers";
import type { PRChangedFile } from "./changes-panel-timeline";

/** The minimum file shape needed to match a Changes row against the query. */
export type ChangesFileFilterItem = {
  path: string;
  oldPath?: string;
};

type ChangesFileFilterSnapshot = {
  contextKey: string;
  active: boolean;
  query: string;
  hasOpened: boolean;
};

export type RepositoryFileCounts = Record<string, number>;

export type FilteredChangesTimelineProps = {
  unstagedFiles: ChangedFile[];
  stagedFiles: ChangedFile[];
  prFiles: PRChangedFile[];
  hasUnstaged: boolean;
  hasStaged: boolean;
  hasPRFiles: boolean;
  /** Section counts keep reporting the complete collection. */
  unstagedCount: number;
  stagedCount: number;
  prFileCount: number;
  unstagedRepositoryCounts: RepositoryFileCounts;
  stagedRepositoryCounts: RepositoryFileCounts;
  prRepositoryCounts: RepositoryFileCounts;
};

type FilterableChangesTimelineProps = Pick<
  FilteredChangesTimelineProps,
  "unstagedFiles" | "stagedFiles" | "prFiles"
>;

const CLOSED_FILTER: Omit<ChangesFileFilterSnapshot, "contextKey"> = {
  active: false,
  query: "",
  hasOpened: false,
};

export function normalizeChangesFileQuery(query: string): string {
  return query.trim().toLowerCase();
}

function matchesNormalizedChangesFileQuery(
  file: ChangesFileFilterItem,
  normalizedQuery: string,
): boolean {
  if (!normalizedQuery) return true;
  if (file.path.toLowerCase().includes(normalizedQuery)) return true;
  return Boolean(file.oldPath?.toLowerCase().includes(normalizedQuery));
}

export function matchesChangesFileQuery(file: ChangesFileFilterItem, query: string): boolean {
  return matchesNormalizedChangesFileQuery(file, normalizeChangesFileQuery(query));
}

/** Returns the input array by identity when the query is empty. */
export function filterChangesFiles<T extends ChangesFileFilterItem>(
  files: T[],
  query: string,
): T[] {
  const normalizedQuery = normalizeChangesFileQuery(query);
  if (!normalizedQuery) return files;
  return files.filter((file) => matchesNormalizedChangesFileQuery(file, normalizedQuery));
}

/**
 * The filtered projection and its section flags. Counts, actions, and review
 * progress stay on the unfiltered data.
 */
function countFilesByRepository<T>(
  files: T[],
  repositoryName: (file: T) => string | undefined,
): RepositoryFileCounts {
  const counts: RepositoryFileCounts = {};
  for (const file of files) {
    const name = repositoryName(file) ?? "";
    counts[name] = (counts[name] ?? 0) + 1;
  }
  return counts;
}

export function useFilteredTimelineProps(
  props: FilterableChangesTimelineProps,
  fileQuery: string,
): FilteredChangesTimelineProps {
  return useMemo(() => {
    const unstagedFiles = filterChangesFiles(props.unstagedFiles, fileQuery);
    const stagedFiles = filterChangesFiles(props.stagedFiles, fileQuery);
    const prFiles = filterChangesFiles(props.prFiles, fileQuery);
    return {
      unstagedFiles,
      stagedFiles,
      prFiles,
      hasUnstaged: unstagedFiles.length > 0,
      hasStaged: stagedFiles.length > 0,
      hasPRFiles: prFiles.length > 0,
      unstagedCount: props.unstagedFiles.length,
      stagedCount: props.stagedFiles.length,
      prFileCount: props.prFiles.length,
      unstagedRepositoryCounts: countFilesByRepository(
        props.unstagedFiles,
        (file) => file.repositoryName,
      ),
      stagedRepositoryCounts: countFilesByRepository(
        props.stagedFiles,
        (file) => file.repositoryName,
      ),
      prRepositoryCounts: countFilesByRepository(props.prFiles, (file) => file.repository_name),
    };
  }, [fileQuery, props.prFiles, props.stagedFiles, props.unstagedFiles]);
}

export type ChangesFileFilter = ReturnType<typeof useChangesFileFilter>;

/**
 * Owns the Changes search bar state. The state resets to closed and empty when
 * the task/session/environment context key changes; nothing is persisted.
 */
export function useChangesFileFilter(contextKey: string) {
  const [snapshot, setSnapshot] = useState<ChangesFileFilterSnapshot>(() => ({
    contextKey,
    ...CLOSED_FILTER,
  }));
  // Adjust state during render so switching away from a context overwrites the
  // stored query. Deriving a closed value alone would resurrect the old state
  // when the user returns to a previously visited context.
  if (snapshot.contextKey !== contextKey) {
    setSnapshot({ contextKey, ...CLOSED_FILTER });
  }
  const current = snapshot.contextKey === contextKey ? snapshot : { contextKey, ...CLOSED_FILTER };
  const searchInputRef = useRef<HTMLInputElement>(null);
  const searchButtonRef = useRef<HTMLButtonElement>(null);
  const deferredQuery = useDeferredValue(current.active ? current.query : "");
  const update = useCallback(
    (active: boolean, query: string, hasOpened: boolean) => {
      setSnapshot({ contextKey, active, query, hasOpened });
    },
    [contextKey],
  );
  const open = useCallback(() => update(true, "", true), [update]);
  const close = useCallback(() => {
    update(false, "", true);
    const focusSearchButton = () => searchButtonRef.current?.focus();
    if (typeof requestAnimationFrame === "function") {
      requestAnimationFrame(focusSearchButton);
    } else {
      focusSearchButton();
    }
  }, [update]);
  const onQueryChange = useCallback(
    (event: ChangeEvent<HTMLInputElement>) => update(true, event.target.value, true),
    [update],
  );

  return {
    active: current.active,
    query: current.query,
    hasOpened: current.hasOpened,
    deferredQuery: current.active ? deferredQuery : "",
    searchInputRef,
    searchButtonRef,
    open,
    close,
    onQueryChange,
  };
}
