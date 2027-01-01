import { act, cleanup, renderHook, waitFor } from "@testing-library/react";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";

const mocks = vi.hoisted(() => ({
  fetchAccessibleRepos: vi.fn(),
  listUserProjects: vi.fn(),
  searchProjects: vi.fn(),
  useGitHubStatus: vi.fn(),
  useGitLabStatus: vi.fn(),
}));

vi.mock("@/lib/api/domains/github-api", () => ({
  fetchAccessibleRepos: mocks.fetchAccessibleRepos,
}));
vi.mock("@/lib/api/domains/gitlab-api", () => ({
  listUserProjects: mocks.listUserProjects,
  searchProjects: mocks.searchProjects,
}));
vi.mock("@/hooks/domains/github/use-github-status", () => ({
  useGitHubStatus: mocks.useGitHubStatus,
}));
vi.mock("@/hooks/domains/gitlab/use-gitlab-status", () => ({
  useGitLabStatus: mocks.useGitLabStatus,
}));

import { useRemoteRepositories } from "./use-remote-repositories";

const WORKSPACE_ID = "workspace-1";
const GITLAB_HOST = "https://gitlab.example.test";

function repo(fullName: string, pushedAt = "2026-01-01T00:00:00Z") {
  const [owner, name] = fullName.split("/");
  return {
    id: fullName,
    owner,
    name,
    full_name: fullName,
    html_url: `https://github.com/${fullName}`,
    pushed_at: pushedAt,
    default_branch: "main",
    private: false,
    github_host: "github.com",
  };
}

function setBuiltInAvailability() {
  mocks.useGitHubStatus.mockReturnValue({
    status: { authenticated: true, token_configured: true },
    loaded: true,
    loading: false,
    refresh: vi.fn(),
  });
  mocks.useGitLabStatus.mockReturnValue({
    status: { authenticated: true, token_configured: true, host: GITLAB_HOST, auth_method: "pat" },
    loading: false,
    refresh: vi.fn(),
  });
}

function deferred<T>() {
  let resolve!: (value: T) => void;
  const promise = new Promise<T>((done) => {
    resolve = done;
  });
  return { promise, resolve };
}

// The recent list holds 100 newer repositories; the quiet one is absent.
const RECENT = Array.from({ length: 100 }, (_, i) => repo(`acme/recent-${i}`));
const QUIET_NAME = "acme/quiet-archive";
const QUIET = repo(QUIET_NAME, "2020-01-01T00:00:00Z");

beforeEach(() => {
  setBuiltInAvailability();
  mocks.listUserProjects.mockResolvedValue({ projects: [] });
  mocks.searchProjects.mockResolvedValue({ projects: [] });
  mocks.fetchAccessibleRepos.mockImplementation(async ({ q }: { q?: string }) =>
    q ? [QUIET] : RECENT,
  );
});

afterEach(() => {
  cleanup();
  vi.resetAllMocks();
});

describe("useRemoteRepositories search", () => {
  it("finds a repository outside the recent list by typing", async () => {
    const { result } = renderHook(() => useRemoteRepositories(WORKSPACE_ID));
    await waitFor(() => expect(result.current.loading).toBe(false));

    act(() => result.current.search(QUIET_NAME));

    await waitFor(() => expect(result.current.repos.map((r) => r.fullName)).toContain(QUIET_NAME));
    expect(mocks.fetchAccessibleRepos).toHaveBeenCalledWith(
      expect.objectContaining({ workspaceId: WORKSPACE_ID, q: QUIET_NAME }),
    );
  });

  it("reports loading from the first keystroke until the search settles", async () => {
    const { result } = renderHook(() => useRemoteRepositories(WORKSPACE_ID));
    await waitFor(() => expect(result.current.loading).toBe(false));
    const pending = deferred<ReturnType<typeof repo>[]>();
    mocks.fetchAccessibleRepos.mockImplementation(async ({ q }: { q?: string }) =>
      q ? pending.promise : RECENT,
    );

    act(() => result.current.search("quiet"));
    expect(result.current.loading).toBe(true);

    await act(async () => pending.resolve([QUIET]));
    await waitFor(() => expect(result.current.loading).toBe(false));
    expect(result.current.repos.map((r) => r.fullName)).toContain(QUIET_NAME);
  });

  it("clears back to the recent list without a request", async () => {
    const { result } = renderHook(() => useRemoteRepositories(WORKSPACE_ID));
    await waitFor(() => expect(result.current.loading).toBe(false));
    act(() => result.current.search("quiet"));
    await waitFor(() => expect(result.current.repos.map((r) => r.fullName)).toContain(QUIET_NAME));

    const callsBeforeClear = mocks.fetchAccessibleRepos.mock.calls.length;
    act(() => result.current.search(""));

    await waitFor(() => expect(result.current.repos.length).toBe(RECENT.length));
    expect(mocks.fetchAccessibleRepos.mock.calls.length).toBe(callsBeforeClear);
  });

  it("does not search when the typed text is a repository URL", async () => {
    const { result } = renderHook(() => useRemoteRepositories(WORKSPACE_ID));
    await waitFor(() => expect(result.current.loading).toBe(false));
    const callsBefore = mocks.fetchAccessibleRepos.mock.calls.length;

    vi.useFakeTimers();
    try {
      act(() => result.current.search("https://github.com/acme/quiet-archive"));
      await act(async () => {
        await vi.advanceTimersByTimeAsync(300);
      });
    } finally {
      vi.useRealTimers();
    }
    expect(mocks.fetchAccessibleRepos.mock.calls.length).toBe(callsBefore);
  });

  it("ignores a late response for earlier text", async () => {
    const { result } = renderHook(() => useRemoteRepositories(WORKSPACE_ID));
    await waitFor(() => expect(result.current.loading).toBe(false));
    const first = deferred<ReturnType<typeof repo>[]>();
    const second = deferred<ReturnType<typeof repo>[]>();
    mocks.fetchAccessibleRepos.mockImplementation(async ({ q }: { q?: string }) => {
      if (q === "quiet-a") return first.promise;
      if (q === "quiet-archive") return second.promise;
      return RECENT;
    });

    act(() => result.current.search("quiet-a"));
    await waitFor(() =>
      expect(mocks.fetchAccessibleRepos).toHaveBeenCalledWith(
        expect.objectContaining({ q: "quiet-a" }),
      ),
    );
    act(() => result.current.search("quiet-archive"));
    await waitFor(() =>
      expect(mocks.fetchAccessibleRepos).toHaveBeenCalledWith(
        expect.objectContaining({ q: "quiet-archive" }),
      ),
    );

    await act(async () => second.resolve([QUIET]));
    await act(async () => first.resolve([repo("acme/quiet-a")]));

    await waitFor(() => expect(result.current.loading).toBe(false));
    expect(result.current.repos.map((r) => r.fullName)).toEqual([QUIET_NAME]);
  });
});
