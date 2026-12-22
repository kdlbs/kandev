import { afterEach, describe, expect, it, vi } from "vitest";
import { act, cleanup, renderHook, waitFor } from "@testing-library/react";

const gitlabScope = vi.hoisted(() => ({
  host: "https://gitlab.example.test:8443" as string | undefined,
  authMethod: "pat" as string | undefined,
}));

const fetchRepoBranchesMock = vi.fn();
const listProjectBranchesMock = vi.fn();

vi.mock("@/lib/api/domains/github-api", () => ({
  fetchRepoBranches: (...args: unknown[]) => fetchRepoBranchesMock(...args),
}));
vi.mock("@/lib/api/domains/gitlab-api", () => ({
  listProjectBranches: (...args: unknown[]) => listProjectBranchesMock(...args),
}));
vi.mock("@/components/state-provider", () => ({
  useAppStore: (selector: (state: unknown) => unknown) => {
    const status =
      gitlabScope.host && gitlabScope.authMethod
        ? {
            authenticated: true,
            token_configured: true,
            host: gitlabScope.host,
            auth_method: gitlabScope.authMethod,
          }
        : null;
    return selector({
      githubStatus: { byWorkspaceId: {} },
      gitlabStatus: {
        byWorkspaceId: {
          "workspace-1": { data: status },
          "workspace-2": { data: status },
        },
      },
    });
  },
}));

import { useBranchesByURL } from "./use-branches-by-url";
import { pluginRegistry } from "@/lib/plugins/registry";

const WORKSPACE_ID = "workspace-1";
const WORKSPACE_B = "workspace-2";
const PROVIDER_PLUGIN_ID = "test-gitlab-overlap-provider";
const GITLAB_URL = "https://gitlab.example.test:8443/group/subgroup/project.git";
const GITLAB_PROJECT = "group/subgroup/project";
const GITLAB_ORIGIN = "https://gitlab.example.test:8443";

afterEach(() => {
  cleanup();
  gitlabScope.host = GITLAB_ORIGIN;
  gitlabScope.authMethod = "pat";
  pluginRegistry.unregisterPlugin(PROVIDER_PLUGIN_ID);
  fetchRepoBranchesMock.mockReset();
  listProjectBranchesMock.mockReset();
});

describe("useBranchesByURL configured GitLab routing", () => {
  it("loads branches for a configured self-managed GitLab project", async () => {
    listProjectBranchesMock.mockResolvedValue({ branches: [{ name: "develop" }] });
    const { result } = renderHook(() => useBranchesByURL(WORKSPACE_ID));

    act(() => result.current.ensure(GITLAB_URL));

    await waitFor(() =>
      expect(result.current.branches(GITLAB_URL)).toEqual([{ name: "develop", type: "remote" }]),
    );
    expect(listProjectBranchesMock).toHaveBeenCalledWith(
      WORKSPACE_ID,
      GITLAB_PROJECT,
      expect.objectContaining({
        expectedHost: GITLAB_ORIGIN,
        init: expect.objectContaining({ signal: expect.any(AbortSignal) }),
      }),
    );
    expect(fetchRepoBranchesMock).not.toHaveBeenCalled();
  });

  it("treats a scheme-less project locator as HTTPS on the configured origin", async () => {
    listProjectBranchesMock.mockResolvedValue({ branches: [{ name: "main" }] });
    const url = "gitlab.example.test:8443/group/subgroup/project";
    const { result } = renderHook(() => useBranchesByURL(WORKSPACE_ID));

    act(() => result.current.ensure(url));

    await waitFor(() => expect(result.current.branches(url)).toHaveLength(1));
    expect(listProjectBranchesMock).toHaveBeenCalledWith(
      WORKSPACE_ID,
      GITLAB_PROJECT,
      expect.objectContaining({ expectedHost: GITLAB_ORIGIN }),
    );
  });

  it("keeps an explicit default port in the branch request origin", async () => {
    gitlabScope.host = "https://gitlab.example.test:443";
    listProjectBranchesMock.mockResolvedValue({ branches: [{ name: "main" }] });
    const url = "https://gitlab.example.test:443/group/project";
    const { result } = renderHook(() => useBranchesByURL(WORKSPACE_ID));

    act(() => result.current.ensure(url));

    await waitFor(() => expect(result.current.branches(url)).toHaveLength(1));
    expect(listProjectBranchesMock).toHaveBeenCalledWith(
      WORKSPACE_ID,
      "group/project",
      expect.objectContaining({ expectedHost: "https://gitlab.example.test:443" }),
    );
  });

  it("skips the GitLab request for a mismatched scheme, port, host, or locator", async () => {
    const { result } = renderHook(() => useBranchesByURL(WORKSPACE_ID));

    act(() => {
      result.current.ensure("http://gitlab.example.test:8443/group/project");
      result.current.ensure("https://gitlab.example.test:9443/group/project");
      result.current.ensure("https://gitlab.other.example.test:8443/group/project");
      result.current.ensure("https://gitlab.example.test:8443/group");
    });

    await waitFor(() => {
      expect(result.current.loading("https://gitlab.example.test:9443/group/project")).toBe(false);
    });
    expect(listProjectBranchesMock).not.toHaveBeenCalled();
  });

  it("does not route GitLab branches without an authenticated connection method", async () => {
    gitlabScope.authMethod = "none";
    const { result } = renderHook(() => useBranchesByURL(WORKSPACE_ID));

    act(() => result.current.ensure(GITLAB_URL));

    await waitFor(() => expect(result.current.loading(GITLAB_URL)).toBe(false));
    expect(result.current.branches(GITLAB_URL)).toEqual([]);
    expect(listProjectBranchesMock).not.toHaveBeenCalled();
  });

  it("keeps a connected public GitLab workspace on the existing public parser", async () => {
    gitlabScope.host = "https://gitlab.com";
    listProjectBranchesMock.mockResolvedValue({ branches: [{ name: "main" }] });
    const url = "https://gitlab.com/group/project/-/tree/main";
    const { result } = renderHook(() => useBranchesByURL(WORKSPACE_ID));

    act(() => result.current.ensure(url));

    await waitFor(() => expect(result.current.branches(url)).toHaveLength(1));
    expect(listProjectBranchesMock).toHaveBeenCalledWith(
      WORKSPACE_ID,
      "group/project/-/tree/main",
      expect.objectContaining({ expectedHost: "https://gitlab.com" }),
    );
  });
});

describe("useBranchesByURL GitLab scope changes", () => {
  it("discards a stale GitLab response after the configured origin changes", async () => {
    let resolveOld: ((value: { branches: { name: string }[] }) => void) | undefined;
    let resolveNew: ((value: { branches: { name: string }[] }) => void) | undefined;
    listProjectBranchesMock
      .mockImplementationOnce(
        () =>
          new Promise((resolve) => {
            resolveOld = resolve;
          }),
      )
      .mockImplementationOnce(
        () =>
          new Promise((resolve) => {
            resolveNew = resolve;
          }),
      );
    const { result, rerender } = renderHook(() => useBranchesByURL(WORKSPACE_ID));
    const nextHost = "https://gitlab.other.example.test:8443";
    const nextURL = `${nextHost}/group/project`;

    act(() => result.current.ensure(GITLAB_URL));
    await waitFor(() => expect(listProjectBranchesMock).toHaveBeenCalledTimes(1));

    gitlabScope.host = nextHost;
    rerender();
    act(() => result.current.ensure(nextURL));
    await waitFor(() => expect(listProjectBranchesMock).toHaveBeenCalledTimes(2));

    await act(async () => resolveNew?.({ branches: [{ name: "new-origin" }] }));
    await waitFor(() =>
      expect(result.current.branches(nextURL)).toEqual([{ name: "new-origin", type: "remote" }]),
    );

    await act(async () => resolveOld?.({ branches: [{ name: "old-origin" }] }));
    expect(result.current.branches(GITLAB_URL)).toEqual([]);
    expect(result.current.branches(nextURL)).toEqual([{ name: "new-origin", type: "remote" }]);
  });

  it("does not publish a GitLab response from a previous workspace", async () => {
    let resolveWorkspaceA: ((value: { branches: { name: string }[] }) => void) | undefined;
    let resolveWorkspaceB: ((value: { branches: { name: string }[] }) => void) | undefined;
    listProjectBranchesMock
      .mockImplementationOnce(
        () =>
          new Promise((resolve) => {
            resolveWorkspaceA = resolve;
          }),
      )
      .mockImplementationOnce(
        () =>
          new Promise((resolve) => {
            resolveWorkspaceB = resolve;
          }),
      );
    const { result, rerender } = renderHook(
      ({ workspaceId }: { workspaceId: string }) => useBranchesByURL(workspaceId),
      { initialProps: { workspaceId: WORKSPACE_ID } },
    );

    act(() => result.current.ensure(GITLAB_URL));
    await waitFor(() => expect(listProjectBranchesMock).toHaveBeenCalledTimes(1));

    rerender({ workspaceId: WORKSPACE_B });
    act(() => result.current.ensure(GITLAB_URL));
    await waitFor(() => expect(listProjectBranchesMock).toHaveBeenCalledTimes(2));

    await act(async () => resolveWorkspaceB?.({ branches: [{ name: "workspace-b" }] }));
    await waitFor(() =>
      expect(result.current.branches(GITLAB_URL)).toEqual([
        { name: "workspace-b", type: "remote" },
      ]),
    );

    await act(async () => resolveWorkspaceA?.({ branches: [{ name: "workspace-a" }] }));
    expect(result.current.branches(GITLAB_URL)).toEqual([{ name: "workspace-b", type: "remote" }]);
  });
});

describe("useBranchesByURL GitLab plugin overlap", () => {
  it("falls back to the configured GitLab origin after a definitive plugin no-match", async () => {
    const pluginListBranches = vi.fn().mockResolvedValue([{ name: "wrong" }]);
    pluginRegistry.forPlugin(PROVIDER_PLUGIN_ID).registerRepositoryProvider({
      id: "overlap",
      label: "Overlap",
      listRepositories: async () => [],
      matchesURL: (url) => url.includes("gitlab.example.test:8443"),
      inspectURL: async () => null,
      listBranches: pluginListBranches,
    });
    listProjectBranchesMock.mockResolvedValue({ branches: [{ name: "develop" }] });
    const { result } = renderHook(() => useBranchesByURL(WORKSPACE_ID));

    act(() => result.current.ensure(GITLAB_URL));

    await waitFor(() =>
      expect(result.current.branches(GITLAB_URL)).toEqual([{ name: "develop", type: "remote" }]),
    );
    expect(pluginListBranches).not.toHaveBeenCalled();
    expect(listProjectBranchesMock).toHaveBeenCalledWith(
      WORKSPACE_ID,
      GITLAB_PROJECT,
      expect.objectContaining({ expectedHost: GITLAB_ORIGIN }),
    );
  });

  it("keeps a matching plugin descriptor ahead of the GitLab fallback", async () => {
    const inspection = {
      providerId: "overlap",
      providerHost: GITLAB_ORIGIN,
      ownerOrProject: "group/subgroup",
      repositoryId: "project-42",
      repositoryName: "project",
      cloneUrl: GITLAB_URL,
    };
    const pluginListBranches = vi.fn().mockResolvedValue([{ name: "plugin-branch" }]);
    pluginRegistry.forPlugin(PROVIDER_PLUGIN_ID).registerRepositoryProvider({
      id: "overlap",
      label: "Overlap",
      listRepositories: async () => [],
      matchesURL: (url) => url.includes("gitlab.example.test:8443"),
      inspectURL: async () => inspection,
      listBranches: pluginListBranches,
    });
    const { result } = renderHook(() => useBranchesByURL(WORKSPACE_ID));

    act(() => result.current.ensure(GITLAB_URL));

    await waitFor(() =>
      expect(result.current.branches(GITLAB_URL)).toEqual([
        { name: "plugin-branch", type: "remote" },
      ]),
    );
    expect(pluginListBranches).toHaveBeenCalledOnce();
    expect(listProjectBranchesMock).not.toHaveBeenCalled();
  });
});
