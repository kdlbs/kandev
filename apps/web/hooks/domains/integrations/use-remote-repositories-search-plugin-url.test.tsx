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
  pluginProviders: [] as {
    id: string;
    label: string;
    listRepositories: ReturnType<typeof vi.fn>;
    inspectURL: ReturnType<typeof vi.fn>;
    matchesURL?: (url: string) => boolean;
  }[],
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
const mockRegistry = {
  getVersion: () => 0,
  getRepositoryProviders: () => mocks.pluginProviders,
  subscribe: () => () => undefined,
};
vi.mock("@/lib/plugins/registry", () => ({
  usePluginRegistry: () => mockRegistry,
}));

import { useRemoteRepositories } from "./use-remote-repositories";

const DEBOUNCE_MS = 250;
const QUIET_NAME = "quiet-archive";
const QUIET = {
  id: `acme/${QUIET_NAME}`,
  owner: "acme",
  name: QUIET_NAME,
  full_name: `acme/${QUIET_NAME}`,
  html_url: `https://github.com/acme/${QUIET_NAME}`,
  pushed_at: "2020-01-01T00:00:00Z",
  default_branch: "main",
  private: false,
  github_host: "github.com",
};

async function flush(ms = 0) {
  await act(async () => {
    await vi.advanceTimersByTimeAsync(ms);
  });
}

beforeEach(() => {
  vi.useFakeTimers();
  mocks.useGitHubStatus.mockReturnValue({
    status: { authenticated: true, token_configured: true },
    loaded: true,
    loading: false,
    refresh: vi.fn(),
  });
  mocks.useGitHubEnabled.mockReturnValue({ enabled: true, loaded: true });
  mocks.useGitLabStatus.mockReturnValue({
    status: { authenticated: true, token_configured: true, host: "https://gitlab.example.test" },
    loading: false,
    refresh: vi.fn(),
  });
  mocks.useGitLabEnabled.mockReturnValue({ enabled: true, loaded: true });
  mocks.fetchAccessibleRepos.mockImplementation(async ({ q }: { q?: string }) =>
    q ? [QUIET] : [],
  );
  mocks.listUserProjects.mockResolvedValue({ projects: [] });
  mocks.searchProjects.mockResolvedValue({ projects: [] });
  mocks.pluginProviders = [
    {
      id: "custom-plugin",
      label: "Custom",
      listRepositories: vi.fn().mockResolvedValue({ repositories: [] }),
      inspectURL: vi.fn().mockResolvedValue(null),
      // Intentionally omits matchesURL: repositoryProviderMatchesURL returns true for every string.
    },
  ];
});

afterEach(() => {
  cleanup();
  vi.useRealTimers();
  vi.resetAllMocks();
});

describe("useRemoteRepositories plugin URL matcher", () => {
  it("still searches GitHub and GitLab when a plugin omits matchesURL", async () => {
    const { result } = renderHook(() => useRemoteRepositories("workspace-a"));
    await flush();

    act(() => result.current.search(QUIET_NAME));
    await flush(DEBOUNCE_MS);

    expect(mocks.fetchAccessibleRepos).toHaveBeenCalledWith(
      expect.objectContaining({ q: QUIET_NAME }),
    );
    expect(mocks.searchProjects).toHaveBeenCalledWith(
      "workspace-a",
      QUIET_NAME,
      expect.any(Object),
    );
    expect(result.current.repos.map((entry) => entry.fullName)).toContain(`acme/${QUIET_NAME}`);
  });

  it("still suppresses text search for explicit custom plugin URLs", async () => {
    const { result } = renderHook(() => useRemoteRepositories("workspace-a"));
    await flush();

    act(() =>
      result.current.search("https://bitbucket.example.test/bitbucket/projects/PLAT/repos/web"),
    );
    await flush(DEBOUNCE_MS);

    expect(mocks.fetchAccessibleRepos.mock.calls.filter((call) => call[0]?.q)).toHaveLength(0);
    expect(mocks.searchProjects).not.toHaveBeenCalled();
  });
});
