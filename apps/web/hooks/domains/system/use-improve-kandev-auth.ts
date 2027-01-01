import { useEffect, useRef, useState } from "react";

import { fetchSystemHealth } from "@/lib/api/domains/health-api";
import type { HealthIssue, SystemHealthResponse } from "@/lib/types/health";
import { t as tStatic } from "@/lib/i18n";

export type ImproveKandevAuthState =
  | { kind: "checking" }
  | { kind: "ok" }
  | { kind: "missing"; message: string; fixUrl: string; fixLabel: string };

type ResolvedAuth = {
  generation: number;
  auth: ImproveKandevAuthState;
};

const CHECKING: ImproveKandevAuthState = { kind: "checking" };
const GITHUB_SETUP_URL = "/settings/integrations/github";

export function useImproveKandevAuth(
  open: boolean,
  workspaceId: string | null,
): ImproveKandevAuthState {
  const lifetime = useRef({ open, workspaceId, generation: 0 });
  if (lifetime.current.open !== open || lifetime.current.workspaceId !== workspaceId) {
    lifetime.current = {
      open,
      workspaceId,
      generation: lifetime.current.generation + 1,
    };
  }
  const generation = lifetime.current.generation;
  const [resolved, setResolved] = useState<ResolvedAuth>({ generation, auth: CHECKING });

  useEffect(() => {
    if (!open || !workspaceId) return;
    const controller = new AbortController();
    const isCurrent = () =>
      !controller.signal.aborted && lifetime.current.generation === generation;

    void fetchSystemHealth({ cache: "no-store", init: { signal: controller.signal } }).then(
      (health) => {
        if (isCurrent()) {
          setResolved({ generation, auth: resolveGitHubAuth(health, workspaceId) });
        }
      },
      () => {
        if (isCurrent()) setResolved({ generation, auth: { kind: "ok" } });
      },
    );

    return () => controller.abort();
  }, [generation, open, workspaceId]);

  if (!open || !workspaceId || resolved.generation !== generation) return CHECKING;
  return resolved.auth;
}

function resolveGitHubAuth(
  health: SystemHealthResponse,
  workspaceId: string,
): ImproveKandevAuthState {
  const issues = health.issues ?? [];
  const unauthenticated = issues.find((issue) => issue.id === "github_not_authenticated");
  const unavailable = issues.find((issue) => issue.id === "github_unavailable");

  switch (health.github_authentication) {
    case "available":
      return { kind: "ok" };
    case "not_configured":
    case "unusable":
      return missingAuth(unauthenticated, workspaceId);
    case "unknown":
      return unavailable ? missingAuth(unavailable, workspaceId) : { kind: "ok" };
    default:
      return unauthenticated || unavailable
        ? missingAuth(unauthenticated ?? unavailable, workspaceId)
        : { kind: "ok" };
  }
}

function missingAuth(issue: HealthIssue | undefined, workspaceId: string): ImproveKandevAuthState {
  const fallbackMessage = tStatic("common:configureGithubWorkspaceConnection");
  const fallbackLabel = tStatic("common:configureGithub");
  const message = issue?.message?.trim() ? issue.message : fallbackMessage;
  const fixUrl = issue?.fix_url?.trim()
    ? issue.fix_url.replace("{workspaceId}", workspaceId)
    : GITHUB_SETUP_URL;
  const fixLabel = issue?.fix_label?.trim() ? issue.fix_label : fallbackLabel;
  return { kind: "missing", message, fixUrl, fixLabel };
}
