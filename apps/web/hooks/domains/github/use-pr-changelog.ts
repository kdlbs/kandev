import { useCallback, useEffect, useRef, useState } from "react";
import {
  getPRChangelog,
  prChangelogError,
  putPRChangelog,
  type PRChangelogFragment,
  type PRChangelogView,
} from "@/lib/api/domains/github-pr-changelog-api";
import type { TaskPR } from "@/lib/types/github";

function normalize(fragment: PRChangelogFragment | null) {
  if (!fragment) return null;
  return {
    schemaVersion: fragment.schemaVersion,
    category: fragment.category,
    summary: fragment.summary?.trim() ?? "",
    media: fragment.media && { url: fragment.media.url, alt: fragment.media.alt.trim() },
  };
}

function matchesIntendedWrite(
  current: PRChangelogView,
  intended: { fragment: PRChangelogFragment | null } | null,
) {
  return (
    intended !== null &&
    !current.invalid &&
    JSON.stringify(normalize(current.fragment)) === JSON.stringify(normalize(intended.fragment))
  );
}

type Draft = {
  fragment: PRChangelogFragment;
  head: string;
};

function rebaseDraft(previous: Draft | null, head: string, saved?: PRChangelogFragment) {
  return previous && previous.fragment !== saved ? { ...previous, head } : null;
}

type ChangelogError = "load" | "save" | "conflict" | "invalid" | "disabled" | null;

function useChangelogLoader(
  read: (signal?: AbortSignal) => Promise<PRChangelogView>,
  writeInFlight: { current: boolean },
  applyLoaded: (current: PRChangelogView, refresh: boolean) => void,
  setError: (error: ChangelogError) => void,
) {
  const [loading, setLoading] = useState(true);
  const readGeneration = useRef(0);
  const load = useCallback(
    async (signal?: AbortSignal, refresh = false) => {
      const generation = ++readGeneration.current;
      const isCurrent = () => !signal?.aborted && generation === readGeneration.current;
      setLoading(true);
      try {
        const current = await read(signal);
        if (!isCurrent() || writeInFlight.current) return;
        applyLoaded(current, refresh);
        setError(null);
      } catch (error) {
        if (isCurrent() && !writeInFlight.current) {
          setError(prChangelogError(error) === "pr_changelog_disabled" ? "disabled" : "load");
        }
      } finally {
        if (isCurrent()) setLoading(false);
      }
    },
    [applyLoaded, read, setError, writeInFlight],
  );
  return {
    load,
    loading,
    invalidateRead: () => {
      ++readGeneration.current;
      setLoading(false);
    },
  };
}

export function usePRChangelog(workspaceId: string, taskPR: TaskPR) {
  const { owner, repo, pr_number: number, github_host: expected_host, head_sha: head } = taskPR;
  const [view, setView] = useState<PRChangelogView | null>(null);
  const [draft, setDraft] = useState<Draft | null>(null);
  const [error, setError] = useState<ChangelogError>(null);
  const [saving, setSaving] = useState(false);
  const [failedWrite, setFailedWrite] = useState(false);
  const intended = useRef<{ fragment: PRChangelogFragment | null; draft: Draft } | null>(null);
  const writeInFlight = useRef(false);
  const read = useCallback(
    (signal?: AbortSignal) =>
      getPRChangelog(workspaceId, { owner, repo, number, expected_host }, signal),
    [workspaceId, owner, repo, number, expected_host],
  );

  const applyLoaded = useCallback((current: PRChangelogView, refresh: boolean) => {
    if (refresh) {
      const attempted = intended.current;
      const saved = matchesIntendedWrite(current, attempted);
      setDraft((previous) =>
        rebaseDraft(previous, current.head, saved ? attempted?.draft.fragment : undefined),
      );
      setFailedWrite(false);
      intended.current = null;
    }
    setView(current);
  }, []);
  const { load, loading, invalidateRead } = useChangelogLoader(
    read,
    writeInFlight,
    applyLoaded,
    setError,
  );
  const busy = loading || saving;

  useEffect(() => {
    const controller = new AbortController();
    void load(controller.signal);
    return () => controller.abort();
  }, [load, head]);

  async function save(fragment: PRChangelogFragment | null) {
    if (
      !draft ||
      busy ||
      writeInFlight.current ||
      failedWrite ||
      draft.head !== view?.head ||
      !view.writable
    )
      return;
    writeInFlight.current = true;
    setSaving(true);
    setError(null);
    intended.current = { fragment, draft };
    try {
      const saved = await putPRChangelog(
        workspaceId,
        { owner, repo, number, expected_host },
        draft.head,
        fragment,
      );
      setView(saved);
      setDraft((previous) => rebaseDraft(previous, saved.head, draft.fragment));
      intended.current = null;
    } catch (error) {
      const code = prChangelogError(error);
      if (code === "pr_changelog_invalid") {
        setError("invalid");
        intended.current = null;
      } else {
        setFailedWrite(true);
        setError(code === "pr_changelog_conflict" ? "conflict" : "save");
      }
    } finally {
      invalidateRead();
      writeInFlight.current = false;
      setSaving(false);
    }
  }

  return {
    view,
    draft,
    busy,
    error,
    save,
    needsRefresh: failedWrite || (draft !== null && draft.head !== view?.head),
    refresh: () => load(undefined, true),
    edit: () => {
      if (view?.writable)
        setDraft({ fragment: view.fragment ?? { schemaVersion: 2 }, head: view.head });
    },
    cancel: () => {
      setDraft(null);
      setFailedWrite(false);
      intended.current = null;
      setError(null);
    },
    update: (fragment: PRChangelogFragment) =>
      setDraft((previous) => previous && { ...previous, fragment }),
  };
}
