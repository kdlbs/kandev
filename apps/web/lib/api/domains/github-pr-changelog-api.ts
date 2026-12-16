import { ApiError, fetchJson } from "../client";
import type { PRStatusRef } from "./github-pr-api";

export type PRChangelogFragment = {
  schemaVersion: 2;
  summary?: string;
  category?: "warning" | "breaking";
  media?: { url: string; alt: string };
};

export type PRChangelogView = {
  path: string;
  head: string;
  fragment: PRChangelogFragment | null;
  writable: boolean;
  invalid?: boolean;
  read_only_git?: boolean;
};

function changelogURL(workspaceId: string, pr: PRStatusRef) {
  const query = new URLSearchParams({ workspace_id: workspaceId });
  if (pr.expected_host) query.set("expected_host", pr.expected_host);
  return `/api/v1/github/prs/${encodeURIComponent(pr.owner)}/${encodeURIComponent(pr.repo)}/${pr.number}/changelog?${query}`;
}

export function getPRChangelog(workspaceId: string, pr: PRStatusRef, signal?: AbortSignal) {
  return fetchJson<PRChangelogView>(changelogURL(workspaceId, pr), {
    cache: "no-store",
    init: { signal },
  });
}

export function putPRChangelog(
  workspaceId: string,
  pr: PRStatusRef,
  head: string,
  fragment: PRChangelogFragment | null,
) {
  return fetchJson<PRChangelogView>(changelogURL(workspaceId, pr), {
    init: { method: "PUT", body: JSON.stringify({ expected_head: head, fragment }) },
  });
}

export function prChangelogError(error: unknown) {
  if (
    error instanceof ApiError &&
    error.body &&
    typeof error.body === "object" &&
    "code" in error.body
  ) {
    return error.body.code;
  }
}
