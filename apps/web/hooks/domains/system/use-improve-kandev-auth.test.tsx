import { act, renderHook, waitFor } from "@testing-library/react";
import { afterEach, describe, expect, it, vi } from "vitest";

import { useImproveKandevAuth } from "./use-improve-kandev-auth";
import type { HealthIssue, SystemHealthResponse } from "@/lib/types/health";

const fetchHealthMock = vi.hoisted(() => vi.fn());
const WORKSPACE_A = "workspace-a";
const WORKSPACE_B = "workspace-b";
const WORKSPACE_C = "workspace-c";
const GITHUB_SETUP_URL = "/settings/integrations/github";
const GITHUB_SETUP_LABEL = "Configure GitHub";
const FALLBACK_MESSAGE = "translated:common:configureGithubWorkspaceConnection";
const FALLBACK_LABEL = "translated:common:configureGithub";

vi.mock("@/lib/api/domains/health-api", () => ({
  fetchSystemHealth: fetchHealthMock,
}));

vi.mock("@/lib/i18n", () => ({
  t: (key: string) => `translated:${key}`,
}));

afterEach(() => {
  fetchHealthMock.mockReset();
});

function response(
  authentication?: SystemHealthResponse["github_authentication"],
  issues: HealthIssue[] = [],
): SystemHealthResponse {
  return {
    healthy: issues.length === 0,
    issues,
    checks: [],
    ...(authentication ? { github_authentication: authentication } : {}),
  };
}

function issue(id: string, values: Partial<HealthIssue> = {}): HealthIssue {
  return {
    id,
    category: "github",
    title: "GitHub",
    message: "Configure a GitHub connection for a workspace.",
    severity: "warning",
    fix_url: GITHUB_SETUP_URL,
    fix_label: GITHUB_SETUP_LABEL,
    ...values,
  };
}

describe("useImproveKandevAuth", () => {
  it("uses explicit setup state before falling back to legacy issue semantics", async () => {
    fetchHealthMock.mockResolvedValueOnce(response("not_configured"));
    const notConfigured = renderHook(() => useImproveKandevAuth(true, WORKSPACE_A));
    await waitFor(() => expect(notConfigured.result.current.kind).toBe("missing"));
    expect(notConfigured.result.current).toEqual({
      kind: "missing",
      message: FALLBACK_MESSAGE,
      fixUrl: GITHUB_SETUP_URL,
      fixLabel: FALLBACK_LABEL,
    });
    notConfigured.unmount();

    fetchHealthMock.mockResolvedValueOnce(
      response(undefined, [
        issue("github_not_authenticated", {
          message: "Reconnect the workspace connection.",
          fix_url: "/workspaces/{workspaceId}/settings/github",
          fix_label: "Reconnect GitHub",
        }),
      ]),
    );
    const legacy = renderHook(() => useImproveKandevAuth(true, WORKSPACE_B));
    await waitFor(() => expect(legacy.result.current.kind).toBe("missing"));
    expect(legacy.result.current).toEqual({
      kind: "missing",
      message: "Reconnect the workspace connection.",
      fixUrl: `/workspaces/${WORKSPACE_B}/settings/github`,
      fixLabel: "Reconnect GitHub",
    });
  });

  it("prefers available metadata over unrelated GitHub warnings", async () => {
    const auth = await resolveAuth(
      response("available", [
        issue("github_workspace_connections_unhealthy"),
        issue("github_rate_limit_core"),
      ]),
    );
    expect(auth).toEqual({ kind: "ok" });
  });

  it("preserves unusable issue fields and falls back when the issue is absent", async () => {
    const issueAuth = await resolveAuth(
      response("unusable", [
        issue("github_not_authenticated", {
          message: "No working GitHub connection: all 2 configured connections need attention.",
        }),
      ]),
    );
    expect(issueAuth).toMatchObject({
      kind: "missing",
      message: "No working GitHub connection: all 2 configured connections need attention.",
      fixUrl: GITHUB_SETUP_URL,
      fixLabel: GITHUB_SETUP_LABEL,
    });

    expect(await resolveAuth(response("unusable"))).toEqual({
      kind: "missing",
      message: FALLBACK_MESSAGE,
      fixUrl: GITHUB_SETUP_URL,
      fixLabel: FALLBACK_LABEL,
    });
  });

  it("uses the fallback for unknown unavailable metadata with incomplete fields", async () => {
    const auth = await resolveAuth(
      response("unknown", [
        issue("github_unavailable", { message: "", fix_label: "", fix_url: "" }),
      ]),
      WORKSPACE_C,
    );
    expect(auth).toEqual({
      kind: "missing",
      message: FALLBACK_MESSAGE,
      fixUrl: GITHUB_SETUP_URL,
      fixLabel: FALLBACK_LABEL,
    });
  });

  it("fails open for unknown status errors without a blocking issue", async () => {
    expect(await resolveAuth(response("unknown", [issue("github_status_unavailable")]))).toEqual({
      kind: "ok",
    });
    expect(await resolveAuth(response("unknown"))).toEqual({ kind: "ok" });
  });
});

describe("useImproveKandevAuth request lifetime", () => {
  it("keeps legacy issue behavior and fails open on request errors", async () => {
    const legacyUnavailable = await resolveAuth(
      response(undefined, [
        issue("github_unavailable", {
          message: "GitHub provider unavailable.",
          fix_url: "/workspaces/{workspaceId}/settings/github",
          fix_label: "Set up GitHub",
        }),
      ]),
      WORKSPACE_C,
    );
    expect(legacyUnavailable).toMatchObject({
      kind: "missing",
      message: "GitHub provider unavailable.",
      fixUrl: `/workspaces/${WORKSPACE_C}/settings/github`,
      fixLabel: "Set up GitHub",
    });

    fetchHealthMock.mockRejectedValueOnce(new Error("request failed"));
    const { result, unmount } = renderHook(() => useImproveKandevAuth(true, WORKSPACE_A));
    await waitFor(() => expect(result.current.kind).toBe("ok"));
    unmount();
  });

  it("sends no-store abortable requests and ignores responses from old lifetimes", async () => {
    const first = deferred<SystemHealthResponse>();
    const second = deferred<SystemHealthResponse>();
    const third = deferred<SystemHealthResponse>();
    fetchHealthMock
      .mockReturnValueOnce(first.promise)
      .mockReturnValueOnce(second.promise)
      .mockReturnValueOnce(third.promise);
    const { result, rerender } = renderHook(
      ({ open, workspaceId }: { open: boolean; workspaceId: string | null }) =>
        useImproveKandevAuth(open, workspaceId),
      { initialProps: { open: true, workspaceId: WORKSPACE_A } },
    );
    await waitFor(() => expect(fetchHealthMock).toHaveBeenCalledTimes(1));
    const firstOptions = fetchHealthMock.mock.calls[0][0];
    expect(firstOptions).toMatchObject({
      cache: "no-store",
      init: { signal: expect.any(AbortSignal) },
    });

    rerender({ open: true, workspaceId: WORKSPACE_B });
    expect(result.current.kind).toBe("checking");
    await waitFor(() => expect(fetchHealthMock).toHaveBeenCalledTimes(2));
    expect(firstOptions.init.signal.aborted).toBe(true);
    await act(async () => second.resolve(response("available")));
    await waitFor(() => expect(result.current.kind).toBe("ok"));
    await act(async () => first.resolve(response("not_configured")));
    expect(result.current.kind).toBe("ok");

    rerender({ open: false, workspaceId: WORKSPACE_B });
    expect(result.current.kind).toBe("checking");
    rerender({ open: true, workspaceId: WORKSPACE_B });
    expect(result.current.kind).toBe("checking");
    await waitFor(() => expect(fetchHealthMock).toHaveBeenCalledTimes(3));
    await act(async () => third.resolve(response("not_configured")));
    await waitFor(() => expect(result.current.kind).toBe("missing"));
  });
});

function deferred<T>() {
  let resolve!: (value: T) => void;
  const promise = new Promise<T>((next) => {
    resolve = next;
  });
  return { promise, resolve };
}

async function resolveAuth(health: SystemHealthResponse, workspaceId = WORKSPACE_A) {
  fetchHealthMock.mockResolvedValueOnce(health);
  const { result, unmount } = renderHook(() => useImproveKandevAuth(true, workspaceId));
  await waitFor(() => expect(result.current.kind).not.toBe("checking"));
  const auth = result.current;
  unmount();
  return auth;
}
