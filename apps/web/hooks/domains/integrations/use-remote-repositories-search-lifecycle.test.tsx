import { act, cleanup, renderHook } from "@testing-library/react";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";

const mocks = vi.hoisted(() => ({
  fetchAccessibleRepos: vi.fn(),
  fetchGitHubScopeEditorRepos: vi.fn(),
  listUserProjects: vi.fn(),
  searchProjects: vi.fn(),
  useGitHubStatus: vi.fn(),
  useGitHubEnabled: vi.fn(),
  useGitLabStatus: vi.fn(),
  useGitLabEnabled: vi.fn(),
}));

vi.mock("@/lib/api/domains/github-api", () => ({
  fetchAccessibleRepos: mocks.fetchAccessibleRepos,
  fetchGitHubScopeEditorRepos: mocks.fetchGitHubScopeEditorRepos,
}));
vi.mock("@/lib/api/domains/gitlab-api", () => ({
  listUserProjects: mocks.listUserProjects,
  searchProjects: mocks.searchProjects,
}));
vi.mock("@/hooks/domains/github/use-github-status", () => ({
  useGitHubStatus: mocks.useGitHubStatus,
}));
vi.mock("@/hooks/domains/github/use-github-enabled", () => ({
  useGitHubEnabled: mocks.useGitHubEnabled,
}));
vi.mock("@/hooks/domains/gitlab/use-gitlab-status", () => ({
  useGitLabStatus: mocks.useGitLabStatus,
}));
vi.mock("@/hooks/domains/gitlab/use-gitlab-enabled", () => ({
  useGitLabEnabled: mocks.useGitLabEnabled,
}));

import { useRemoteRepositories } from "./use-remote-repositories";

type SearchArgs = { workspaceId?: string; q?: string; refresh?: boolean };

const WS_A = "workspace-a";
const WS_B = "workspace-b";
const DEBOUNCE_MS = 250;
const GITLAB_HOST = "https://gitlab.example.test";
const QUIET_NAME = "acme/quiet-archive";
const PORTAL_FULL_NAME = "acme/portal";
const SEARCH_DOWN = "search down";
const GITLAB_STATUS = {
  authenticated: true,
  token_configured: true,
  host: GITLAB_HOST,
  auth_method: "pat",
};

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

// The recent list holds 100 newer repositories; the quiet one is absent.
const RECENT = Array.from({ length: 100 }, (_, i) => repo(`acme/recent-${i}`));
const QUIET = repo(QUIET_NAME, "2020-01-01T00:00:00Z");
const GITLAB_PROJECT = {
  id: 7,
  path_with_namespace: PORTAL_FULL_NAME,
  namespace: "acme",
  path: "portal",
  name: "Billing Portal",
  visibility: "private",
  web_url: "https://gitlab.example.test/acme/portal",
  default_branch: "main",
  last_activity_at: "2026-01-01T00:00:00Z",
};

function deferred<T>() {
  let resolve!: (value: T) => void;
  const promise = new Promise<T>((done) => {
    resolve = done;
  });
  return { promise, resolve };
}

function setGitHubStatus(loading = false) {
  mocks.useGitHubStatus.mockReturnValue({
    status: { authenticated: true, token_configured: true },
    loaded: true,
    loading,
    refresh: vi.fn(),
  });
  mocks.useGitHubEnabled.mockReturnValue({ enabled: true, loaded: true });
}

function setGitLabStatus(loading = false) {
  mocks.useGitLabStatus.mockReturnValue({
    status: GITLAB_STATUS,
    loading,
    refresh: vi.fn(),
  });
  mocks.useGitLabEnabled.mockReturnValue({ enabled: true, loaded: true });
}

/** Advances fake timers and flushes pending promise callbacks inside act. */
async function flush(ms = 0) {
  await act(async () => {
    await vi.advanceTimersByTimeAsync(ms);
  });
}

function names(repos: { fullName: string }[]) {
  return repos.map((entry) => entry.fullName);
}

function searchCalls() {
  return mocks.fetchAccessibleRepos.mock.calls
    .map((call) => call[0] as SearchArgs)
    .filter((args) => args.q !== undefined && args.q !== "");
}

beforeEach(() => {
  vi.useFakeTimers();
  setGitHubStatus();
  setGitLabStatus();
  mocks.fetchAccessibleRepos.mockImplementation(async ({ q }: SearchArgs) =>
    q ? [QUIET] : RECENT,
  );
  mocks.fetchGitHubScopeEditorRepos.mockImplementation(async ({ q }: SearchArgs) =>
    q ? [QUIET] : RECENT,
  );
  mocks.listUserProjects.mockResolvedValue({ projects: [] });
  mocks.searchProjects.mockResolvedValue({ projects: [] });
});

afterEach(() => {
  cleanup();
  vi.useRealTimers();
  vi.resetAllMocks();
});

describe("useRemoteRepositories search lifecycle", () => {
  it("drops the previous workspace's search rows as soon as the workspace changes", async () => {
    const { result, rerender } = renderHook(
      ({ workspaceId }: { workspaceId: string }) => useRemoteRepositories(workspaceId),
      { initialProps: { workspaceId: WS_A } },
    );
    await flush();
    act(() => result.current.search("quiet"));
    await flush(DEBOUNCE_MS);
    expect(names(result.current.repos)).toContain(QUIET_NAME);

    const pending = deferred<(typeof RECENT)[number][]>();
    mocks.fetchAccessibleRepos.mockImplementation(async ({ workspaceId, q }: SearchArgs) => {
      if (q && workspaceId === WS_B) return pending.promise;
      return q ? [QUIET] : RECENT;
    });
    rerender({ workspaceId: WS_B });
    await flush();

    expect(names(result.current.repos)).not.toContain(QUIET_NAME);
    await act(async () => pending.resolve([]));
  });

  // Regression for "settled and empty" flashing before a debounced search starts.
  it("never reports settled and empty between typing and the search settling", async () => {
    const renders: { loading: boolean; matches: boolean }[] = [];
    const { result } = renderHook(() => {
      const value = useRemoteRepositories(WS_A);
      renders.push({
        loading: value.loading,
        matches: value.repos.some((entry) => entry.fullName === QUIET_NAME),
      });
      return value;
    });
    await flush();
    const pending = deferred<(typeof RECENT)[number][]>();
    mocks.fetchAccessibleRepos.mockImplementation(async ({ q }: SearchArgs) =>
      q ? pending.promise : RECENT,
    );

    const start = renders.length;
    act(() => result.current.search("quiet"));
    await flush(DEBOUNCE_MS);
    await act(async () => pending.resolve([QUIET]));
    await flush();

    const seen = renders.slice(start);
    const firstMatch = seen.findIndex((render) => render.matches);
    expect(firstMatch).toBeGreaterThan(0);
    expect(seen.slice(0, firstMatch).filter((render) => !render.loading)).toEqual([]);
  });

  // Regression for a status toggle that resent the search with the same providers.
  it("sends one GitLab search when a status refresh only toggles loading", async () => {
    const { result, rerender } = renderHook(() =>
      useRemoteRepositories(WS_A, { requireProviderReadiness: true }),
    );
    await flush();
    act(() => result.current.search("quiet"));
    await flush(DEBOUNCE_MS);
    expect(mocks.searchProjects).toHaveBeenCalledTimes(1);

    setGitLabStatus(true);
    rerender();
    await flush();
    setGitLabStatus(false);
    rerender();
    await flush();

    expect(mocks.searchProjects).toHaveBeenCalledTimes(1);
    expect(searchCalls().filter((args) => args.q === "quiet")).toHaveLength(1);
    expect(names(result.current.repos)).toContain(QUIET_NAME);
  });
});

describe("useRemoteRepositories search clearing and refresh", () => {
  // Regression for search rows that outlived the cleared input by the debounce.
  it("hides search rows as soon as the input is cleared", async () => {
    const { result } = renderHook(() => useRemoteRepositories(WS_A));
    await flush();
    act(() => result.current.search("quiet"));
    await flush(DEBOUNCE_MS);
    expect(names(result.current.repos)).toContain(QUIET_NAME);

    act(() => result.current.search(""));

    expect(names(result.current.repos)).not.toContain(QUIET_NAME);
  });

  it("hides search errors as soon as the input is cleared", async () => {
    mocks.fetchAccessibleRepos.mockImplementation(async ({ q }: SearchArgs) => {
      if (q) throw new Error(SEARCH_DOWN);
      return RECENT;
    });
    const { result } = renderHook(() => useRemoteRepositories(WS_A, { providers: ["github"] }));
    await flush();
    act(() => result.current.search("quiet"));
    await flush(DEBOUNCE_MS);
    expect(result.current.error?.message).toBe(SEARCH_DOWN);

    act(() => result.current.search(""));

    expect(result.current.sourceErrors ?? []).toEqual([]);
    expect(result.current.error).toBeNull();
  });

  // Regression for every newer search during a long read sending refresh=true.
  it("sends refresh only with the search that was dispatched after the refresh", async () => {
    const { result } = renderHook(() => useRemoteRepositories(WS_A, { providers: ["github"] }));
    await flush();
    const slow = deferred<(typeof RECENT)[number][]>();
    mocks.fetchAccessibleRepos.mockImplementation(async ({ q }: SearchArgs) => {
      if (q === "quiet") return slow.promise;
      return q ? [QUIET] : RECENT;
    });
    act(() => result.current.search("quiet"));
    await flush(DEBOUNCE_MS);
    act(() => result.current.refresh?.());
    await flush();
    act(() => result.current.search("quiet-x"));
    await flush(DEBOUNCE_MS);

    const later = searchCalls().filter((args) => args.q === "quiet-x");
    expect(later.length).toBeGreaterThan(0);
    expect(later[0]?.refresh).toBe(false);
    await act(async () => slow.resolve([QUIET]));
  });
});

describe("useRemoteRepositories search coverage", () => {
  it("finds a GitLab project by its display name when the path lacks the text", async () => {
    mocks.searchProjects.mockResolvedValue({ projects: [GITLAB_PROJECT] });
    const { result } = renderHook(() => useRemoteRepositories(WS_A));
    await flush();

    act(() => result.current.search("billing"));
    await flush(DEBOUNCE_MS);

    const match = result.current.repos.find((entry) => entry.fullName === PORTAL_FULL_NAME);
    expect(match?.displayName).toBe("Billing Portal");
    expect(
      result.current.repos.filter((entry) => entry.fullName === PORTAL_FULL_NAME),
    ).toHaveLength(1);
  });

  it("lists a repository present in both the recent list and the search result once", async () => {
    mocks.fetchAccessibleRepos.mockImplementation(async ({ q }: SearchArgs) =>
      q ? [RECENT[0], QUIET] : RECENT,
    );
    const { result } = renderHook(() => useRemoteRepositories(WS_A, { providers: ["github"] }));
    await flush();

    act(() => result.current.search("recent-0"));
    await flush(DEBOUNCE_MS);

    expect(names(result.current.repos).filter((name) => name === "acme/recent-0")).toHaveLength(1);
  });

  it("sends no GitLab search when the providers are restricted to GitHub", async () => {
    const { result } = renderHook(() => useRemoteRepositories(WS_A, { providers: ["github"] }));
    await flush();

    act(() => result.current.search("quiet"));
    await flush(DEBOUNCE_MS);

    expect(mocks.searchProjects).not.toHaveBeenCalled();
    expect(names(result.current.repos)).toContain(QUIET_NAME);
  });

  it("searches only the scope-editor endpoint for GitHub when that source is requested", async () => {
    const { result } = renderHook(() =>
      useRemoteRepositories(WS_A, { githubRepositorySource: "scope-editor" }),
    );
    await flush();

    act(() => result.current.search("quiet"));
    await flush(DEBOUNCE_MS);

    expect(mocks.fetchGitHubScopeEditorRepos).toHaveBeenCalledWith(
      expect.objectContaining({ q: "quiet" }),
    );
    expect(searchCalls().filter((args) => args.q === "quiet")).toEqual([]);
    expect(names(result.current.repos)).toContain(QUIET_NAME);
  });
});

describe("useRemoteRepositories search refresh and failures", () => {
  it("repeats the text search on refresh, keeps its matches, and sends refresh once", async () => {
    const { result } = renderHook(() => useRemoteRepositories(WS_A, { providers: ["github"] }));
    await flush();
    act(() => result.current.search("quiet"));
    await flush(DEBOUNCE_MS);
    expect(names(result.current.repos)).toContain(QUIET_NAME);

    const refreshed = deferred<(typeof RECENT)[number][]>();
    mocks.fetchAccessibleRepos.mockImplementation(async ({ q, refresh }: SearchArgs) => {
      if (q && refresh) return refreshed.promise;
      return q ? [QUIET] : RECENT;
    });
    act(() => result.current.refresh?.());
    await flush();

    expect(result.current.loading).toBe(true);
    expect(names(result.current.repos)).toContain(QUIET_NAME);

    await act(async () => refreshed.resolve([QUIET]));
    await flush();

    expect(result.current.loading).toBe(false);
    expect(names(result.current.repos)).toContain(QUIET_NAME);
    expect(
      searchCalls().filter((args) => args.q === "quiet" && args.refresh === true),
    ).toHaveLength(1);
  });

  it("reports one error for a failed provider beside the other provider's match", async () => {
    mocks.fetchAccessibleRepos.mockImplementation(async ({ q }: SearchArgs) => {
      if (q) throw new Error("github search down");
      return RECENT;
    });
    mocks.searchProjects.mockResolvedValue({ projects: [GITLAB_PROJECT] });
    const { result } = renderHook(() => useRemoteRepositories(WS_A));
    await flush();

    act(() => result.current.search("billing"));
    await flush(DEBOUNCE_MS);

    expect((result.current.sourceErrors ?? []).map((entry) => entry.provider)).toEqual(["github"]);
    expect(result.current.error?.message).toBe("github search down");
    expect(names(result.current.repos)).toContain(PORTAL_FULL_NAME);
  });

  it("keeps only the search error when the recent list and the search both fail for one provider", async () => {
    mocks.fetchAccessibleRepos.mockImplementation(async ({ q }: SearchArgs) => {
      throw new Error(q ? SEARCH_DOWN : "recent down");
    });
    const { result } = renderHook(() => useRemoteRepositories(WS_A, { providers: ["github"] }));
    await flush();

    act(() => result.current.search("quiet"));
    await flush(DEBOUNCE_MS);

    expect(result.current.sourceErrors ?? []).toHaveLength(1);
    expect((result.current.sourceErrors ?? [])[0]?.provider).toBe("github");
    expect(result.current.error?.message).toBe(SEARCH_DOWN);
  });
});

describe("useRemoteRepositories search ordering", () => {
  it("sends one search per provider after several quick keystrokes", async () => {
    const { result } = renderHook(() => useRemoteRepositories(WS_A));
    await flush();

    for (const text of ["q", "qu", "qui", "quie", "quiet"]) {
      act(() => result.current.search(text));
      await flush(100);
    }
    await flush(DEBOUNCE_MS);

    expect(searchCalls().map((args) => args.q)).toEqual(["quiet"]);
    expect(mocks.searchProjects.mock.calls.map((call) => call[1])).toEqual(["quiet"]);
  });

  it("ignores a late response from the previous workspace after a switch", async () => {
    const late = deferred<(typeof RECENT)[number][]>();
    mocks.fetchAccessibleRepos.mockImplementation(async ({ workspaceId, q }: SearchArgs) => {
      if (q && workspaceId === WS_A) return late.promise;
      return q ? [] : RECENT;
    });
    const { result, rerender } = renderHook(
      ({ workspaceId }: { workspaceId: string }) => useRemoteRepositories(workspaceId),
      { initialProps: { workspaceId: WS_A } },
    );
    await flush();
    act(() => result.current.search("quiet"));
    await flush(DEBOUNCE_MS);

    rerender({ workspaceId: WS_B });
    await flush();
    await act(async () => late.resolve([QUIET]));
    await flush();

    expect(names(result.current.repos)).not.toContain(QUIET_NAME);
    expect(result.current.loading).toBe(false);
  });

  it("clears an earlier search error as soon as the user types a different query", async () => {
    mocks.fetchAccessibleRepos.mockImplementation(async ({ q }: SearchArgs) => {
      if (q === "billing") throw new Error(SEARCH_DOWN);
      return q ? [QUIET] : RECENT;
    });
    const { result } = renderHook(() => useRemoteRepositories(WS_A, { providers: ["github"] }));
    await flush();
    act(() => result.current.search("billing"));
    await flush(DEBOUNCE_MS);
    expect(result.current.error?.message).toBe(SEARCH_DOWN);

    const pending = deferred<(typeof RECENT)[number][]>();
    mocks.fetchAccessibleRepos.mockImplementation(async ({ q }: SearchArgs) => {
      if (q === "portal") return pending.promise;
      return q ? [QUIET] : RECENT;
    });
    act(() => result.current.search("portal"));

    // During debounce
    expect(result.current.sourceErrors ?? []).toEqual([]);
    expect(result.current.error).toBeNull();

    // While the new search is in flight
    await flush(DEBOUNCE_MS);
    expect(result.current.loading).toBe(true);
    expect(result.current.sourceErrors ?? []).toEqual([]);
    expect(result.current.error).toBeNull();

    await act(async () => pending.resolve([QUIET]));
  });

  it("retries a failed search after the input is cleared and retyped", async () => {
    let attempts = 0;
    mocks.fetchAccessibleRepos.mockImplementation(async ({ q }: SearchArgs) => {
      if (!q) return RECENT;
      attempts += 1;
      if (attempts === 1) throw new Error(SEARCH_DOWN);
      return [QUIET];
    });
    const { result } = renderHook(() => useRemoteRepositories(WS_A, { providers: ["github"] }));
    await flush();
    act(() => result.current.search("quiet"));
    await flush(DEBOUNCE_MS);
    expect(result.current.error?.message).toBe(SEARCH_DOWN);

    act(() => result.current.search(""));
    await flush();
    act(() => result.current.search("quiet"));
    await flush(DEBOUNCE_MS);

    expect(attempts).toBe(2);
    expect(result.current.error).toBeNull();
    expect(names(result.current.repos)).toContain(QUIET_NAME);
  });

  it("marks a provider available when its search succeeds despite a failed recent list", async () => {
    mocks.fetchAccessibleRepos.mockImplementation(async ({ q }: SearchArgs) => {
      if (!q) throw new Error("recent down");
      return [QUIET];
    });
    const { result } = renderHook(() => useRemoteRepositories(WS_A));
    await flush();
    expect(result.current.availableProviders).not.toContain("github");

    act(() => result.current.search("quiet"));
    await flush(DEBOUNCE_MS);

    expect(result.current.availableProviders).toContain("github");
    expect(names(result.current.repos)).toContain(QUIET_NAME);
  });
});
