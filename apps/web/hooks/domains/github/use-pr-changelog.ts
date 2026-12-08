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

export function usePRChangelog(workspaceId: string, taskPR: TaskPR) {
  const { owner, repo, pr_number: number, github_host: expected_host, head_sha: head } = taskPR;
  const [view, setView] = useState<PRChangelogView | null>(null);
  const [draft, setDraft] = useState<Draft | null>(null);
  const [error, setError] = useState<"load" | "save" | "conflict" | "invalid" | "disabled" | null>(
    null,
  );
  const [busy, setBusy] = useState(true);
  const [failedWrite, setFailedWrite] = useState(false);
  const intended = useRef<{ fragment: PRChangelogFragment | null } | null>(null);
  const read = useCallback(
    (signal?: AbortSignal) =>
      getPRChangelog(workspaceId, { owner, repo, number, expected_host }, signal),
    [workspaceId, owner, repo, number, expected_host],
  );

  const load = useCallback(
    async (signal?: AbortSignal, refresh = false) => {
      setBusy(true);
      try {
        const current = await read(signal);
        if (signal?.aborted) return;
        if (refresh) {
          const saved = matchesIntendedWrite(current, intended.current);
          setDraft((previous) => (previous && !saved ? { ...previous, head: current.head } : null));
          setFailedWrite(false);
          intended.current = null;
        }
        setView(current);
        setError(null);
      } catch (error) {
        if (!signal?.aborted) {
          setError(prChangelogError(error) === "pr_changelog_disabled" ? "disabled" : "load");
        }
      } finally {
        if (!signal?.aborted) setBusy(false);
      }
    },
    [read],
  );

  useEffect(() => {
    const controller = new AbortController();
    void load(controller.signal);
    return () => controller.abort();
  }, [load, head]);

  async function save(fragment: PRChangelogFragment | null) {
    if (!draft || busy || failedWrite || draft.head !== view?.head || !view.writable) return;
    setBusy(true);
    setError(null);
    intended.current = { fragment };
    try {
      setView(
        await putPRChangelog(
          workspaceId,
          { owner, repo, number, expected_host },
          draft.head,
          fragment,
        ),
      );
      setDraft(null);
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
      setBusy(false);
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
