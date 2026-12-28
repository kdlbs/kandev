import { cleanup, fireEvent, render, screen } from "@testing-library/react";
import { TooltipProvider } from "@kandev/ui/tooltip";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import type { ReactNode } from "react";
import type { DialogFormState, TaskWorkspaceSelection } from "./task-create-dialog-types";
import type { Repository } from "@/lib/types/http";

const touchDrawer = vi.hoisted(() => ({ enabled: true }));

vi.mock("@/hooks/use-responsive-breakpoint", () => ({
  useResponsiveBreakpoint: () => ({ isMobile: false, isFinePointer: !touchDrawer.enabled }),
}));

vi.mock("@/hooks/domains/integrations/use-remote-repositories", () => ({
  useRemoteRepositories: () => ({
    repos: [],
    availableProviders: [],
    loading: false,
    unavailable: false,
    error: null,
    search: () => undefined,
  }),
}));

vi.mock("@/components/task/mobile/mobile-picker-sheet", () => ({
  MobilePickerSheet: ({
    open,
    title,
    trigger,
    headerAction,
    children,
  }: {
    open: boolean;
    title: string;
    trigger?: ReactNode;
    headerAction?: ReactNode;
    children: ReactNode;
  }) => (
    <>
      {trigger}
      {open ? (
        <div data-testid="mobile-repository-sheet">
          <h2>{title}</h2>
          {headerAction}
          {children}
        </div>
      ) : null}
    </>
  ),
}));

vi.mock("@/components/task-create-dialog-repository-picker", () => ({
  RepositoryPicker: () => <div data-testid="task-repository-picker" />,
  AddRepositoryPicker: () => <div data-testid="legacy-add-repository-picker" />,
}));

vi.mock("@/components/task-create-dialog-workspace-repo-chips", () => ({
  RepoChip: ({
    row,
    repositoryLocked,
    onRemove,
  }: {
    row: { key: string };
    repositoryLocked?: boolean;
    onRemove?: () => void;
  }) => (
    <div data-testid="mixed-local-row">
      {row.key}
      {repositoryLocked ? null : (
        <button type="button" data-testid="mixed-local-remove" onClick={onRemove} />
      )}
    </div>
  ),
  collectExcludedRepoIds: () => new Set<string>(),
  collectSelectedRepoIdentities: () => new Set<string>(),
}));

vi.mock("@/components/task-create-dialog-repository-branch-data", () => ({
  useRepositoryBranchData: () => ({
    branches: [],
    branchesLoading: false,
    branchesLoaded: false,
    refreshBranches: undefined,
  }),
}));

vi.mock("@/components/task-create-dialog-remote-repo-chip", () => ({
  RemoteRepoChip: ({ row }: { row: { key: string } }) => (
    <div data-testid="mixed-remote-row">{row.key}</div>
  ),
  selectedRemoteRepositoryIdentity: () => null,
}));

vi.mock("@/components/folder-picker", () => ({
  FolderPicker: () => <div data-testid="folder-picker" />,
}));

import {
  buildLocalRepositorySelection,
  MixedRepositoryChips,
} from "./task-create-dialog-mixed-repository-chips";

afterEach(() => {
  cleanup();
  touchDrawer.enabled = true;
});

function makeFs(): DialogFormState {
  const local = {
    kind: "local" as const,
    key: "local-1",
    localPath: "/work/kandev",
    branch: "main",
  };
  return {
    repositorySelections: [local],
    repositorySelectionsTouched: false,
    repositories: [local],
    remoteRepos: [],
    discoveredRepositories: [],
    noRepository: false,
    workspacePath: "",
    currentLocalBranch: "main",
    currentLocalBranchLoading: false,
    freshBranchEnabled: false,
    branchesByUrl: {
      branches: () => [],
      loading: () => false,
      error: () => undefined,
      ensure: vi.fn(),
    },
    prInfoByUrl: {
      info: () => undefined,
      error: () => undefined,
      ensure: vi.fn(),
      inspection: () => undefined,
    },
    appendRepositorySelection: vi.fn(),
    setNoRepository: vi.fn(),
    setUseRemote: vi.fn(),
    addRepository: vi.fn(),
    addRemoteRepo: vi.fn(),
    removeRepository: vi.fn(),
    removeRemoteRepo: vi.fn(),
    updateRepository: vi.fn(),
    updateRemoteRepo: vi.fn(),
  } as unknown as DialogFormState;
}

function renderMixed(
  fs = makeFs(),
  options: {
    repositoryLocked?: boolean;
    branchLocked?: boolean;
    onRepositorySelectionRemoved?: (remaining: TaskWorkspaceSelection[]) => void;
    onAllWorkspaceSourcesRemoved?: () => void;
  } = {},
) {
  const buildProps = () =>
    ({
      fs,
      repositories: fs.repositories as unknown as Repository[],
      workspaceId: "workspace-1",
      isLocalExecutor: true,
      onRowRepositoryChange: vi.fn(),
      onRowBranchChange: vi.fn(),
      ...options,
    }) as React.ComponentProps<typeof MixedRepositoryChips>;
  const result = render(
    <TooltipProvider>
      <MixedRepositoryChips {...buildProps()} />
    </TooltipProvider>,
  );
  return {
    ...result,
    rerenderMixed: () =>
      result.rerender(
        <TooltipProvider>
          <MixedRepositoryChips {...buildProps()} />
        </TooltipProvider>,
      ),
  };
}

const localSelection: TaskWorkspaceSelection = {
  kind: "local",
  key: "local-1",
  repositoryId: "repo-1",
  branch: "main",
};
const folderSelection: TaskWorkspaceSelection = {
  kind: "folder",
  key: "folder-1",
  localPath: "/work/assets",
};
const CLEAR_ALL_TESTID = "clear-all-repositories";
const MOBILE_CLEAR_ALL_TESTID = "mobile-repository-clear-all";
const MOBILE_SHEET_TESTID = "mobile-repository-sheet";
const MOBILE_ADD_ROW_TESTID = "mobile-repository-add";

function makeClearableFs(selections: TaskWorkspaceSelection[]) {
  const fs = makeFs();
  fs.repositorySelections = selections;
  fs.repositories = selections.filter(
    (selection): selection is Extract<TaskWorkspaceSelection, { kind: "local" }> =>
      selection.kind === "local",
  );
  fs.clearRepositorySelections = vi.fn();
  return fs;
}

function managerButton() {
  return screen.getByTestId("mobile-repository-manager");
}

describe("Repository summary", () => {
  // @covers AC-TASKS-MIXED-REPOSITORIES-004.10
  it("updates the summary when a branch changes or a folder becomes the first item", () => {
    const fs = makeFs();
    const props = {
      fs,
      repositories: [],
      workspaceId: "workspace-1",
      isLocalExecutor: false,
      onRowRepositoryChange: vi.fn(),
      onRowBranchChange: vi.fn(),
    };
    const { rerender } = render(<MixedRepositoryChips {...props} />);
    const button = managerButton();
    expect(button.textContent).toContain("kandev");
    expect(button.getAttribute("aria-label")).toContain("main");
    const repo = { ...fs.repositories[0], kind: "local" as const, baseBranch: "release" };
    fs.repositorySelections = [repo];
    rerender(<MixedRepositoryChips {...props} />);
    expect(button.textContent).toContain("release");
    fs.repositorySelections = [
      { kind: "folder", key: "assets", localPath: "/example/assets/" },
      repo,
    ];
    rerender(<MixedRepositoryChips {...props} />);
    expect(button.textContent).toBe("assets+1");
    expect(button.getAttribute("aria-label")).toContain("2");
    fs.repositorySelections = fs.repositorySelections.slice(1);
    rerender(<MixedRepositoryChips {...props} />);
    expect(button.textContent).toBe("kandevrelease");
    expect(screen.getByRole("button", { name: /^kandev.*release/ })).toBe(button);
  });

  it.each<[TaskWorkspaceSelection, string]>([
    [
      {
        kind: "remote",
        key: "r",
        url: "https://example.com/o/r",
        fullName: "o/r",
        source: "picker",
        branch: "",
      },
      "o/r",
    ],
    [
      {
        kind: "remote",
        key: "r",
        url: "https://example.com/o/r?token=private",
        source: "paste",
        branch: "",
      },
      "Remote repository",
    ],
    [{ kind: "local", key: "empty", branch: "" }, "Add repository or folder"],
  ])("labels %j without exposing raw input or guessing a branch", (selection, label) => {
    const fs = makeFs();
    fs.repositorySelections = [selection];
    renderMixed(fs);
    const button = managerButton();
    expect(button.textContent).toBe(label);
    expect(button.getAttribute("aria-label")).not.toContain("private");
  });
});

describe("MixedRepositoryChips on touch drawers", () => {
  it("opens one repository sheet and navigates between management and add views", () => {
    renderMixed();

    fireEvent.click(managerButton());
    expect(screen.getByTestId(MOBILE_SHEET_TESTID)).toBeTruthy();
    expect(screen.getByTestId("mixed-local-row")).toBeTruthy();
    expect(screen.getByTestId(MOBILE_ADD_ROW_TESTID).textContent).toBe("Add repository or folder");

    fireEvent.click(screen.getByTestId(MOBILE_ADD_ROW_TESTID));
    expect(screen.getByTestId("workspace-source-menu-options")).toBeTruthy();
    expect(screen.getByTestId("task-repository-picker")).toBeTruthy();
    expect(screen.getByTestId("mobile-repository-back")).toBeTruthy();

    fireEvent.click(screen.getByTestId("mobile-repository-back"));
    expect(screen.getByTestId("mixed-local-row")).toBeTruthy();
    expect(screen.queryByTestId("task-repository-picker")).toBeNull();

    fireEvent.click(screen.getByTestId("mobile-repository-done"));
    expect(screen.queryByTestId(MOBILE_SHEET_TESTID)).toBeNull();
  });

  it("selects the no-repository state when the final row is removed", () => {
    const fs = makeFs();
    renderMixed(fs);

    fireEvent.click(managerButton());
    fireEvent.click(screen.getByTestId("mixed-local-remove"));

    expect(fs.removeRepository).toHaveBeenCalledWith("local-1");
    expect(fs.setNoRepository).toHaveBeenCalledWith(true);
  });

  it("notifies executor transitions when a repository is removed from a folder mix", () => {
    touchDrawer.enabled = false;
    const local = {
      kind: "local" as const,
      key: "local-1",
      repositoryId: "repo-1",
      branch: "main",
    };
    const folder = { kind: "folder" as const, key: "folder-1", localPath: "/work/assets" };
    const fs = makeFs();
    fs.repositorySelections = [local, folder];
    fs.repositories = [local];
    const onRepositorySelectionRemoved = vi.fn();

    renderMixed(fs, { onRepositorySelectionRemoved });

    fireEvent.click(screen.getByTestId("mixed-local-remove"));

    expect(fs.removeRepository).toHaveBeenCalledWith("local-1");
    expect(onRepositorySelectionRemoved).toHaveBeenCalledWith([folder]);
  });

  it("keeps locked repository rows fixed and hides add controls", () => {
    renderMixed(makeFs(), { repositoryLocked: true, branchLocked: true });

    fireEvent.click(managerButton());

    expect(screen.getByTestId("mixed-local-row")).toBeTruthy();
    expect(screen.queryByTestId("mixed-local-remove")).toBeNull();
    expect(screen.queryByTestId(MOBILE_ADD_ROW_TESTID)).toBeNull();
  });
});

describe("local repository selections", () => {
  it.each([
    [{ repositoryId: "repo-1", defaultBranch: "main" }, { repositoryId: "repo-1" }],
    [
      { localPath: "/checkouts/feature", defaultBranch: "main" },
      { localPath: "/checkouts/feature" },
    ],
  ])("leaves the branch unresolved for %j", (choice, expectedIdentity) => {
    expect(buildLocalRepositorySelection(choice)).toEqual({
      kind: "local",
      ...expectedIdentity,
      branch: "",
    });
  });

  it("uses the repository default for a non-local executor", () => {
    expect(
      buildLocalRepositorySelection({ repositoryId: "repo-1", defaultBranch: "develop" }, true),
    ).toEqual({ kind: "local", repositoryId: "repo-1", branch: "" });
    expect(
      buildLocalRepositorySelection({ repositoryId: "repo-1", defaultBranch: "develop" }, false),
    ).toEqual({ kind: "local", repositoryId: "repo-1", branch: "develop" });
  });
});

describe("desktop clear-all control", () => {
  beforeEach(() => {
    touchDrawer.enabled = false;
  });

  // @covers AC-TASKS-CLEAR-REPOSITORIES-001.1
  it("renders only with two or more unlocked rows", () => {
    const scratch = makeClearableFs([]);
    scratch.noRepository = true;
    const scratchView = renderMixed(scratch);
    expect(screen.queryByTestId(CLEAR_ALL_TESTID)).toBeNull();
    scratchView.unmount();

    const single = renderMixed(makeClearableFs([localSelection]));
    expect(screen.queryByTestId(CLEAR_ALL_TESTID)).toBeNull();
    single.unmount();

    const mixed = renderMixed(makeClearableFs([localSelection, folderSelection]));
    const control = screen.getByTestId(CLEAR_ALL_TESTID);
    expect(control.textContent).toContain("Clear all");
    mixed.unmount();

    const locked = renderMixed(makeClearableFs([localSelection, folderSelection]), {
      repositoryLocked: true,
    });
    expect(screen.queryByTestId(CLEAR_ALL_TESTID)).toBeNull();
    locked.unmount();
  });

  // @covers AC-TASKS-CLEAR-REPOSITORIES-002.1
  it("stays hidden when the state shape carries no clear action", () => {
    const fs = makeFs();
    fs.repositorySelections = [localSelection, folderSelection];
    renderMixed(fs);
    expect(screen.queryByTestId(CLEAR_ALL_TESTID)).toBeNull();
  });

  // @covers AC-TASKS-CLEAR-REPOSITORIES-001.2
  it("clears every source, enters scratch, and moves focus to Add", () => {
    const fs = makeClearableFs([localSelection, folderSelection]);
    const onAllWorkspaceSourcesRemoved = vi.fn();
    const { rerenderMixed } = renderMixed(fs, { onAllWorkspaceSourcesRemoved });

    fireEvent.click(screen.getByTestId(CLEAR_ALL_TESTID));

    expect(fs.clearRepositorySelections).toHaveBeenCalledTimes(1);
    expect(fs.setNoRepository).toHaveBeenCalledWith(true);
    // Remote and no-repository are mutually exclusive; staying in Remote mode
    // would let the seed effect refill the cleared draft.
    expect(fs.setUseRemote).toHaveBeenCalledWith(false);
    expect(onAllWorkspaceSourcesRemoved).toHaveBeenCalledTimes(1);
    expect(document.activeElement).toBe(screen.getByTestId("add-repository"));

    fs.repositorySelections = [];
    fs.noRepository = true;
    rerenderMixed();

    expect(screen.queryByTestId(CLEAR_ALL_TESTID)).toBeNull();
    expect(document.activeElement).toBe(screen.getByTestId("add-repository"));
  });
});

describe("phone sheet clear-all row", () => {
  // @covers AC-TASKS-CLEAR-REPOSITORIES-002.2
  it("renders in the sheet only with two or more unlocked rows", () => {
    const scratch = makeClearableFs([]);
    scratch.noRepository = true;
    const scratchView = renderMixed(scratch);
    fireEvent.click(managerButton());
    expect(screen.getByTestId(MOBILE_SHEET_TESTID)).toBeTruthy();
    expect(screen.queryByTestId(MOBILE_CLEAR_ALL_TESTID)).toBeNull();
    scratchView.unmount();

    const single = renderMixed(makeClearableFs([localSelection]));
    fireEvent.click(managerButton());
    expect(screen.getByTestId(MOBILE_SHEET_TESTID)).toBeTruthy();
    expect(screen.queryByTestId(MOBILE_CLEAR_ALL_TESTID)).toBeNull();
    single.unmount();

    const mixed = renderMixed(makeClearableFs([localSelection, folderSelection]));
    fireEvent.click(managerButton());
    const row = screen.getByTestId(MOBILE_CLEAR_ALL_TESTID);
    expect(row.textContent).toContain("Clear all");
    expect(row.className).toContain("min-h-11");
    mixed.unmount();

    const locked = renderMixed(makeClearableFs([localSelection, folderSelection]), {
      repositoryLocked: true,
    });
    fireEvent.click(managerButton());
    expect(screen.queryByTestId(MOBILE_CLEAR_ALL_TESTID)).toBeNull();
    locked.unmount();
  });

  // @covers AC-TASKS-CLEAR-REPOSITORIES-002.3
  it("clears every source from the sheet, keeps it open, and moves focus to Add", () => {
    const fs = makeClearableFs([localSelection, folderSelection]);
    const onAllWorkspaceSourcesRemoved = vi.fn();
    const { rerenderMixed } = renderMixed(fs, { onAllWorkspaceSourcesRemoved });
    fireEvent.click(managerButton());

    fireEvent.click(screen.getByTestId(MOBILE_CLEAR_ALL_TESTID));

    expect(fs.clearRepositorySelections).toHaveBeenCalledTimes(1);
    expect(fs.setNoRepository).toHaveBeenCalledWith(true);
    expect(onAllWorkspaceSourcesRemoved).toHaveBeenCalledTimes(1);
    expect(screen.getByTestId(MOBILE_SHEET_TESTID)).toBeTruthy();
    expect(document.activeElement).toBe(screen.getByTestId(MOBILE_ADD_ROW_TESTID));

    fs.repositorySelections = [];
    fs.noRepository = true;
    rerenderMixed();

    expect(screen.queryByTestId(MOBILE_CLEAR_ALL_TESTID)).toBeNull();
    expect(screen.getByTestId(MOBILE_SHEET_TESTID)).toBeTruthy();
    expect(managerButton().textContent).toBe("Add repository or folder");
    expect(document.activeElement).toBe(screen.getByTestId(MOBILE_ADD_ROW_TESTID));
  });
});
