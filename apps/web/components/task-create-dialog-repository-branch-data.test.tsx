import { renderHook } from "@testing-library/react";
import { beforeEach, describe, expect, it, vi } from "vitest";
import type { Branch } from "@/lib/types/http";
import type { TaskRepoRow } from "./task-create-dialog-types";
import {
  baseBranchOptionMatches,
  buildBaseBranchOptions,
} from "./task-create-dialog-repo-base-branch";

const WORKSPACE_ID = "workspace-1";
const SAVED_BASE_BRANCH = "origin/develop";

const hostBranches: Branch[] = [{ name: "local-only", type: "local" }];

vi.mock("@/hooks/domains/workspace/use-repository-branches", () => ({
  useBranches: () => ({
    branches: hostBranches,
    isLoading: false,
    refresh: vi.fn(),
    isLoaded: true,
  }),
}));

vi.mock("./task-create-dialog-repo-branch-autoselect", () => ({
  useRepoBranchAutoselect: vi.fn(),
}));

import { useRepositoryBranchData } from "./task-create-dialog-repository-branch-data";
import { useRepoBranchAutoselect } from "./task-create-dialog-repo-branch-autoselect";

beforeEach(() => {
  vi.mocked(useRepoBranchAutoselect).mockClear();
});

const row: TaskRepoRow = {
  key: "row-1",
  repositoryId: "repo-1",
  branch: "main",
};

describe("useRepositoryBranchData remote-origin branches", () => {
  it("does not expose host refs before verified remote branches arrive", () => {
    const { result } = renderHook(() =>
      useRepositoryBranchData({
        row,
        workspaceId: WORKSPACE_ID,
        onBranchChange: vi.fn(),
        remoteBranches: undefined,
        remoteOriginMode: true,
        remoteOriginInspectionLoading: false,
      }),
    );

    expect(result.current.branches).toEqual([]);
    expect(result.current.branchesLoading).toBe(true);
    expect(result.current.branchesLoaded).toBe(false);
  });

  it("uses the refreshed origin refs and ignores host-only refs in remote mode", () => {
    const remoteBranches: Branch[] = [{ name: "main", type: "remote", remote: "origin" }];
    const { result } = renderHook(() =>
      useRepositoryBranchData({
        row,
        workspaceId: WORKSPACE_ID,
        onBranchChange: vi.fn(),
        remoteBranches,
        remoteOriginMode: true,
      }),
    );

    expect(result.current.branches).toEqual(remoteBranches);
    expect(result.current.branches).not.toContainEqual(hostBranches[0]);
    expect(result.current.branchesLoaded).toBe(true);
  });

  it("uses host refs after returning to host execution", () => {
    const staleRemoteBranches: Branch[] = [{ name: "stale", type: "remote", remote: "origin" }];
    const { result } = renderHook(() =>
      useRepositoryBranchData({
        row,
        workspaceId: WORKSPACE_ID,
        onBranchChange: vi.fn(),
        remoteBranches: staleRemoteBranches,
        remoteOriginMode: false,
      }),
    );

    expect(result.current.branches).toEqual(hostBranches);
  });
});

describe("remote-origin base branch matching", () => {
  it("keeps a saved main branch valid when origin inspection returns origin/main", () => {
    const options = buildBaseBranchOptions({
      branches: [{ name: "main", type: "remote", remote: "origin" }],
      branchesLoaded: true,
      savedBaseBranch: "main",
      remoteOriginMode: true,
      defaultBranch: "main",
    });

    expect(baseBranchOptionMatches("origin/main", "main", true)).toBe(true);
    expect(options.some((option) => option.value === "main" && option.disabled)).toBe(false);
    expect(options.some((option) => option.value === "origin/main")).toBe(true);
  });

  it("keeps local refs and other remote names distinct", () => {
    expect(baseBranchOptionMatches("origin/main", "main")).toBe(false);
    expect(baseBranchOptionMatches("upstream/main", "main", true)).toBe(false);
  });
});

describe("useRepositoryBranchData saved base passthrough", () => {
  it("passes the row's saved base branch to branch autoselect", () => {
    const setRow: TaskRepoRow = {
      key: "row-2",
      repositoryId: "repo-1",
      branch: "",
      baseBranch: SAVED_BASE_BRANCH,
    };

    renderHook(() =>
      useRepositoryBranchData({
        row: setRow,
        workspaceId: WORKSPACE_ID,
        onBranchChange: vi.fn(),
      }),
    );

    expect(useRepoBranchAutoselect).toHaveBeenCalledWith(
      expect.objectContaining({ savedBaseBranch: SAVED_BASE_BRANCH }),
    );
  });

  it("keeps saved bases out of Local checkout autoselection for multiple rows", () => {
    const localRows: TaskRepoRow[] = [
      {
        key: "row-local-1",
        repositoryId: "repo-1",
        branch: "",
        baseBranch: SAVED_BASE_BRANCH,
      },
      {
        key: "row-local-2",
        repositoryId: "repo-2",
        branch: "",
        baseBranch: "origin/release",
      },
    ];

    localRows.forEach((localRow) => {
      renderHook(() =>
        useRepositoryBranchData({
          row: localRow,
          workspaceId: WORKSPACE_ID,
          onBranchChange: vi.fn(),
          isLocalExecutor: true,
        }),
      );
    });

    expect(useRepoBranchAutoselect).toHaveBeenNthCalledWith(
      1,
      expect.objectContaining({ rowBranch: "", savedBaseBranch: undefined }),
    );
    expect(useRepoBranchAutoselect).toHaveBeenNthCalledWith(
      2,
      expect.objectContaining({ rowBranch: "", savedBaseBranch: undefined }),
    );
  });

  it("keeps an explicit Local checkout branch in the autoselect input", () => {
    const localRow: TaskRepoRow = {
      key: "row-local-explicit",
      repositoryId: "repo-1",
      branch: "feature/work",
      baseBranch: SAVED_BASE_BRANCH,
    };

    renderHook(() =>
      useRepositoryBranchData({
        row: localRow,
        workspaceId: WORKSPACE_ID,
        onBranchChange: vi.fn(),
        isLocalExecutor: true,
      }),
    );

    expect(useRepoBranchAutoselect).toHaveBeenLastCalledWith(
      expect.objectContaining({ rowBranch: "feature/work", savedBaseBranch: undefined }),
    );
  });
});
