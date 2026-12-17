import { useEffect, type ReactNode } from "react";
import type { StoreApi } from "zustand";
import { act, cleanup, fireEvent, render, screen } from "@testing-library/react";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { TooltipProvider } from "@kandev/ui/tooltip";
import { StateProvider, useAppStoreApi } from "@/components/state-provider";
import type { AppState } from "@/lib/state/store";
import type { ChangesHistoryTimelineRow } from "./changes-timeline-model";
import {
  changedFile,
  OwnedChangesPanelBody,
  panelProps,
  type BodyTestProps,
} from "./changes-panel-body-test-helpers";

const mocks = vi.hoisted(() => ({
  requestCommitDetail: vi.fn(),
  toast: vi.fn(),
  workingTreeProps: null as Record<string, unknown> | null,
  workingTreeMounts: 0,
}));

vi.mock("@/components/toast-provider", () => ({
  useToast: () => ({ toast: mocks.toast }),
}));

vi.mock("./commit-detail-request", () => ({
  requestCommitDetail: mocks.requestCommitDetail,
  CommitDetailProtocolError: class CommitDetailProtocolError extends Error {
    constructor() {
      super("Invalid commit detail response");
    }
  },
}));

vi.mock("./changes-panel-dialogs", () => ({
  DiscardDialog: () => null,
  AmendDialog: () => null,
  ResetDialog: () => null,
}));

vi.mock("./changes-panel-timeline", () => ({
  ReviewProgressBar: () => null,
}));

vi.mock("./changes-timeline-working-tree", () => ({
  ChangesWorkingTree: (props: {
    historyRowsBefore?: ChangesHistoryTimelineRow[];
    historyRowsAfter?: ChangesHistoryTimelineRow[];
    renderHistoryRow?: (row: ChangesHistoryTimelineRow) => ReactNode;
  }) => {
    mocks.workingTreeProps = props;
    useEffect(() => {
      mocks.workingTreeMounts += 1;
    }, []);
    return (
      <div data-testid="history-owner">
        {[...(props.historyRowsBefore ?? []), ...(props.historyRowsAfter ?? [])].map((row) =>
          props.renderHistoryRow?.(row),
        )}
      </div>
    );
  },
}));

const COMMIT_SECTION_TOGGLE = "commits-section-collapse-toggle";
const INLINE_DIRECTORY = "commit-file-tree-dir-src";
const INLINE_FILE = "commit-file-src-file.ts";
const FRONTEND_REPOSITORY = "frontend";
const FRONTEND_COMMIT = "frontend-commit";
const TASK_A_CONTEXT = ["task-a", "session-a", "environment-a"] as const;
const TASK_A_SIBLING_CONTEXT = ["task-a", "session-a-sibling", "environment-a"] as const;
const TASK_B_CONTEXT = ["task-b", "session-b", "environment-b"] as const;
const TASK_B_NEW_ENVIRONMENT_CONTEXT = ["task-b", "session-b", "environment-c"] as const;
const ARIA_EXPANDED = "aria-expanded";
const EXPANDED = "true";
const COLLAPSED = "false";
const NO_MATCH_ZZZ = 'No files match "zzz"';
const WEB_BUTTON = "apps/web/button.tsx";
const WEB_CARD = "apps/web/card.tsx";
const DOCS_BUTTON = "docs/button.md";
const PR_COMMIT: BodyTestProps["prCommits"][number] = {
  sha: "abcdef1234567890",
  message: "PR commit message",
  additions: 1,
  deletions: 0,
  workspace_id: "workspace-1",
  owner: "acme",
  repo: "widgets",
};
const PR_FILE: BodyTestProps["prFiles"][number] = {
  path: "docs/readme.md",
  status: "modified",
  plus: 1,
  minus: 0,
  oldPath: undefined,
};

let appStore: StoreApi<AppState>;

function deferred<T>() {
  let resolve!: (value: T) => void;
  let reject!: (reason: unknown) => void;
  const promise = new Promise<T>((resolvePromise, rejectPromise) => {
    resolve = resolvePromise;
    reject = rejectPromise;
  });
  return { promise, resolve, reject };
}

function StoreCapture() {
  appStore = useAppStoreApi();
  return null;
}

function setContext(taskId: string, sessionId: string, environmentId: string) {
  act(() => {
    appStore.setState((state) => ({
      ...state,
      tasks: { ...state.tasks, activeTaskId: taskId, activeSessionId: sessionId },
      environmentIdBySessionId: {
        ...state.environmentIdBySessionId,
        [sessionId]: environmentId,
      },
    }));
  });
}

function expandedRepository(name: string): HTMLElement {
  const row = screen
    .getAllByTestId("commits-repo-header")
    .find((element) => element.textContent?.includes(name));
  if (!row) throw new Error(`Missing ${name} history repository`);
  return row;
}

function expandedCommit(sha: string): HTMLElement {
  return screen
    .getByTestId(`commit-row-${sha.slice(0, 7)}`)
    .querySelector("[data-testid='commit-toggle']")!;
}

beforeEach(() => {
  mocks.toast.mockReset();
  mocks.requestCommitDetail.mockReset();
  mocks.workingTreeProps = null;
  mocks.workingTreeMounts = 0;
  mocks.requestCommitDetail.mockResolvedValue({
    source: "local",
    success: true,
    files: {
      "src/file.ts": {
        path: "src/file.ts",
        status: "modified",
        staged: false,
        additions: 1,
        deletions: 0,
      },
    },
  });
});

afterEach(cleanup);

describe("ChangesPanelBody environment session ownership", () => {
  it("keeps cached details and uses the selected session for new requests", async () => {
    render(
      <TooltipProvider>
        <StateProvider>
          <OwnedChangesPanelBody {...panelProps()} />
          <StoreCapture />
        </StateProvider>
      </TooltipProvider>,
    );
    setContext(...TASK_A_CONTEXT);

    fireEvent.click(expandedCommit(FRONTEND_COMMIT));
    expect(await screen.findByTestId(INLINE_FILE)).toBeTruthy();
    expect(mocks.requestCommitDetail).toHaveBeenCalledWith(
      expect.objectContaining({
        local: expect.objectContaining({ sessionId: "session-a" }),
      }),
    );

    setContext(...TASK_A_SIBLING_CONTEXT);

    expect(expandedCommit(FRONTEND_COMMIT).getAttribute(ARIA_EXPANDED)).toBe(EXPANDED);
    expect(screen.getByTestId(INLINE_FILE)).toBeTruthy();
    expect(mocks.requestCommitDetail).toHaveBeenCalledOnce();

    act(() => {
      appStore.setState((state) => ({
        ...state,
        sessionAgentctl: {
          ...state.sessionAgentctl,
          itemsBySessionId: {
            ...state.sessionAgentctl.itemsBySessionId,
            "session-a": { status: "error" },
            "session-a-sibling": { status: "ready", agentExecutionId: "execution-sibling" },
          },
        },
      }));
    });

    mocks.requestCommitDetail.mockResolvedValueOnce({
      source: "local",
      success: true,
      files: {
        "backend/file.ts": {
          path: "backend/file.ts",
          status: "modified",
          staged: false,
          additions: 1,
          deletions: 0,
        },
      },
    });
    fireEvent.click(expandedCommit("backend-commit"));
    expect(await screen.findByTestId("commit-file-backend-file.ts")).toBeTruthy();
    expect(mocks.requestCommitDetail).toHaveBeenLastCalledWith(
      expect.objectContaining({
        local: {
          sessionId: "session-a-sibling",
          taskId: "task-a",
          agentctlReady: true,
        },
      }),
    );
  });
});

describe("ChangesPanelBody history context ownership", () => {
  it("keeps a failed local commit detail request retryable", async () => {
    mocks.requestCommitDetail
      .mockReset()
      .mockResolvedValueOnce({ source: "local", success: false })
      .mockResolvedValueOnce({
        source: "local",
        success: true,
        files: {
          "src/file.ts": {
            path: "src/file.ts",
            status: "modified",
            staged: false,
            additions: 1,
            deletions: 0,
          },
        },
      });
    render(
      <TooltipProvider>
        <StateProvider>
          <OwnedChangesPanelBody {...panelProps()} />
          <StoreCapture />
        </StateProvider>
      </TooltipProvider>,
    );
    setContext(...TASK_A_CONTEXT);
    act(() => {
      appStore.setState((state) => ({
        ...state,
        userSettings: { ...state.userSettings, changesPanelLayout: "tree" },
      }));
    });

    fireEvent.click(expandedCommit(FRONTEND_COMMIT));
    const failure = await screen.findByRole("alert");
    expect(failure.textContent).not.toContain("No files in this commit");
    expect(mocks.requestCommitDetail).toHaveBeenCalledTimes(1);

    fireEvent.click(screen.getByRole("button", { name: /retry/i }));
    expect(await screen.findByTestId(INLINE_FILE)).toBeTruthy();
    expect(mocks.requestCommitDetail).toHaveBeenCalledTimes(2);
  });

  it("resets historical section, repository, and inline-directory expansion across task and environment changes", async () => {
    render(
      <TooltipProvider>
        <StateProvider>
          <OwnedChangesPanelBody {...panelProps()} />
          <StoreCapture />
        </StateProvider>
      </TooltipProvider>,
    );
    setContext(...TASK_A_CONTEXT);
    act(() => {
      appStore.setState((state) => ({
        ...state,
        userSettings: { ...state.userSettings, changesPanelLayout: "tree" },
      }));
    });

    const sectionToggle = screen.getByTestId(COMMIT_SECTION_TOGGLE);
    expect(sectionToggle.getAttribute(ARIA_EXPANDED)).toBe(EXPANDED);
    fireEvent.click(sectionToggle);
    expect(sectionToggle.getAttribute(ARIA_EXPANDED)).toBe(COLLAPSED);
    fireEvent.click(sectionToggle);

    const frontendRepository = expandedRepository(FRONTEND_REPOSITORY);
    fireEvent.click(frontendRepository);
    expect(frontendRepository.getAttribute(ARIA_EXPANDED)).toBe(COLLAPSED);
    fireEvent.click(frontendRepository);

    fireEvent.click(expandedCommit(FRONTEND_COMMIT));
    const inlineDirectory = await screen.findByTestId(INLINE_DIRECTORY);
    fireEvent.click(inlineDirectory);
    expect(screen.queryByTestId(INLINE_FILE)).toBeNull();

    setContext(...TASK_B_CONTEXT);
    const taskBSection = screen.getByTestId(COMMIT_SECTION_TOGGLE);
    expect(taskBSection.getAttribute(ARIA_EXPANDED)).toBe(EXPANDED);
    for (const repository of screen.getAllByTestId("commits-repo-header")) {
      expect(repository.getAttribute(ARIA_EXPANDED)).toBe(EXPANDED);
    }

    fireEvent.click(expandedCommit(FRONTEND_COMMIT));
    const taskBDirectory = await screen.findByTestId(INLINE_DIRECTORY);
    expect(taskBDirectory.getAttribute(ARIA_EXPANDED)).toBe(EXPANDED);
    expect(screen.getByTestId(INLINE_FILE)).toBeTruthy();

    fireEvent.click(taskBSection);
    expect(taskBSection.getAttribute(ARIA_EXPANDED)).toBe(COLLAPSED);
    setContext(...TASK_B_NEW_ENVIRONMENT_CONTEXT);
    expect(screen.getByTestId(COMMIT_SECTION_TOGGLE).getAttribute(ARIA_EXPANDED)).toBe(EXPANDED);
  });
});

describe("ChangesPanelBody Git status presentation", () => {
  const EMPTY_MESSAGE = "Your changed files will appear here";
  it("keeps refresh failure feedback out of the Changes body", () => {
    render(
      <TooltipProvider>
        <StateProvider>
          <OwnedChangesPanelBody
            {...panelProps()}
            gitStatus={{ ...panelProps().gitStatus, unavailable: true }}
          />
          <StoreCapture />
        </StateProvider>
      </TooltipProvider>,
    );

    expect(screen.queryByTestId("git-status-notice")).toBeNull();
    expect(screen.queryByRole("button", { name: "Retry" })).toBeNull();
    expect(screen.queryByText(EMPTY_MESSAGE)).toBeNull();
  });

  it("shows the clean message only after initial commits and membership are ready", () => {
    const renderPanel = (gitStatusMembershipReady: boolean, commitsInitialLoading = false) =>
      render(
        <TooltipProvider>
          <StateProvider>
            <OwnedChangesPanelBody
              {...panelProps()}
              hasAnything={false}
              hasCommits={false}
              commitsInitialLoading={commitsInitialLoading}
              gitStatus={{
                ...panelProps().gitStatus,
                membershipReady: gitStatusMembershipReady,
                showEmpty: gitStatusMembershipReady,
              }}
            />
            <StoreCapture />
          </StateProvider>
        </TooltipProvider>,
      );

    const view = renderPanel(false);
    expect(screen.queryByText(EMPTY_MESSAGE)).toBeNull();
    view.unmount();

    const pending = renderPanel(true, true);
    expect(screen.queryByText(EMPTY_MESSAGE)).toBeNull();
    expect(screen.getByRole("status").textContent).toBe("Loading changes...");
    pending.unmount();

    renderPanel(true);
    expect(screen.getByText(EMPTY_MESSAGE)).toBeTruthy();
  });

  it("shows root files instead of the empty state and opens them without a repository", () => {
    const onEditFile = vi.fn();
    render(
      <TooltipProvider>
        <StateProvider>
          <OwnedChangesPanelBody
            {...panelProps()}
            hasAnything={false}
            hasCommits={false}
            onEditFile={onEditFile}
            gitStatus={{ ...panelProps().gitStatus, membershipReady: true, showEmpty: true }}
          />
          <StoreCapture />
        </StateProvider>
      </TooltipProvider>,
    );
    setContext(...TASK_A_CONTEXT);
    act(() => {
      appStore.getState().setWorkspaceRootFiles("environment-a", {
        supported: true,
        files: [{ path: "dashboard.json", size: 12, modified_at: "2026-11-19T10:00:00Z" }],
        truncated: false,
        destinations: [],
      });
    });

    expect(screen.getByTestId("changes-workspace-root-files")).toBeTruthy();
    expect(screen.queryByText(EMPTY_MESSAGE)).toBeNull();
    fireEvent.click(screen.getByRole("button", { name: "dashboard.json" }));
    expect(onEditFile).toHaveBeenCalledWith("dashboard.json", undefined);
  });
});

describe("ChangesPanelBody inline request retirement", () => {
  it("does not normalize inline files returned after the panel changes context", async () => {
    const request = deferred<unknown>();
    mocks.requestCommitDetail.mockReturnValueOnce(request.promise);
    const staleFilesRead = vi.fn();
    const staleFiles = new Proxy(
      {
        "src/stale.ts": {
          path: "src/stale.ts",
          status: "modified",
          staged: false,
          additions: 1,
          deletions: 0,
        },
      },
      {
        ownKeys(target) {
          staleFilesRead();
          return Reflect.ownKeys(target);
        },
      },
    );
    render(
      <TooltipProvider>
        <StateProvider>
          <OwnedChangesPanelBody {...panelProps()} />
          <StoreCapture />
        </StateProvider>
      </TooltipProvider>,
    );
    setContext(...TASK_A_CONTEXT);
    fireEvent.click(expandedCommit(FRONTEND_COMMIT));
    expect(mocks.requestCommitDetail).toHaveBeenCalledOnce();

    setContext(...TASK_B_CONTEXT);
    await act(async () => {
      request.resolve({ source: "local", success: true, files: staleFiles });
      await request.promise;
      await Promise.resolve();
    });

    expect(staleFilesRead).not.toHaveBeenCalled();
    expect(screen.queryByTestId("commit-file-stale-file.ts")).toBeNull();
  });

  it("does not show an error toast for an inline request rejected after unmount", async () => {
    const request = deferred<unknown>();
    mocks.requestCommitDetail.mockReturnValueOnce(request.promise);
    const view = render(
      <TooltipProvider>
        <StateProvider>
          <OwnedChangesPanelBody {...panelProps()} />
          <StoreCapture />
        </StateProvider>
      </TooltipProvider>,
    );
    setContext(...TASK_A_CONTEXT);
    fireEvent.click(expandedCommit(FRONTEND_COMMIT));
    expect(mocks.requestCommitDetail).toHaveBeenCalledOnce();

    view.unmount();
    await act(async () => {
      request.reject(new Error("stale request failed"));
      await request.promise.catch(() => undefined);
      await Promise.resolve();
    });

    expect(mocks.toast).not.toHaveBeenCalled();
  });
});

describe("ChangesPanelBody file query", () => {
  it("filters working-tree sections before they reach the row model", () => {
    render(
      <TooltipProvider>
        <StateProvider>
          <OwnedChangesPanelBody
            {...panelProps()}
            hasUnstaged
            hasStaged
            unstagedFiles={[changedFile(WEB_BUTTON), changedFile(WEB_CARD)]}
            stagedFiles={[changedFile(DOCS_BUTTON)]}
            fileQuery="BUTTON"
          />
          <StoreCapture />
        </StateProvider>
      </TooltipProvider>,
    );

    expect(mocks.workingTreeProps?.unstagedFiles).toEqual([changedFile(WEB_BUTTON)]);
    expect(mocks.workingTreeProps?.stagedFiles).toEqual([changedFile(DOCS_BUTTON)]);
    expect(mocks.workingTreeProps?.unstagedCount).toBe(2);
    expect(mocks.workingTreeProps?.stagedCount).toBe(1);
    expect(mocks.workingTreeProps?.hasUnstaged).toBe(true);
    expect(mocks.workingTreeProps?.hasStaged).toBe(true);
    expect(screen.getByTestId("commits-section-collapse-toggle")).toBeTruthy();
  });

  it("shows a no-match commit status without requesting the detail again", async () => {
    const view = render(
      <TooltipProvider>
        <StateProvider>
          <OwnedChangesPanelBody {...panelProps()} fileQuery="zzz" />
          <StoreCapture />
        </StateProvider>
      </TooltipProvider>,
    );
    setContext(...TASK_A_CONTEXT);

    fireEvent.click(expandedCommit(FRONTEND_COMMIT));

    expect(await screen.findByText("No files match the search")).toBeTruthy();
    expect(mocks.requestCommitDetail).toHaveBeenCalledOnce();

    view.rerender(
      <TooltipProvider>
        <StateProvider>
          <OwnedChangesPanelBody {...panelProps()} fileQuery="still-zzz" />
          <StoreCapture />
        </StateProvider>
      </TooltipProvider>,
    );

    expect(await screen.findByText("No files match the search")).toBeTruthy();
    expect(mocks.requestCommitDetail).toHaveBeenCalledOnce();
  });

  it("shows the panel empty state with the query when nothing matches and no commit exists", () => {
    render(
      <TooltipProvider>
        <StateProvider>
          <OwnedChangesPanelBody
            {...panelProps()}
            hasAnything
            hasCommits={false}
            commits={[]}
            hasUnstaged
            unstagedFiles={[changedFile(WEB_CARD)]}
            fileQuery="zzz"
          />
          <StoreCapture />
        </StateProvider>
      </TooltipProvider>,
    );

    expect(screen.getByText(NO_MATCH_ZZZ)).toBeTruthy();
    expect(screen.getByRole("status").textContent).toContain(NO_MATCH_ZZZ);
    expect(mocks.workingTreeMounts).toBe(1);
  });
});

describe("ChangesPanelBody no-match disclosure and provider history", () => {
  it("keeps the working-tree disclosure owner mounted through the no-match state", () => {
    const view = render(
      <TooltipProvider>
        <StateProvider>
          <OwnedChangesPanelBody
            {...panelProps()}
            hasAnything
            hasCommits={false}
            commits={[]}
            hasUnstaged
            unstagedFiles={[changedFile(WEB_BUTTON)]}
            fileQuery=""
          />
          <StoreCapture />
        </StateProvider>
      </TooltipProvider>,
    );
    expect(mocks.workingTreeMounts).toBe(1);

    view.rerender(
      <TooltipProvider>
        <StateProvider>
          <OwnedChangesPanelBody
            {...panelProps()}
            hasAnything
            hasCommits={false}
            commits={[]}
            hasUnstaged
            unstagedFiles={[changedFile(WEB_BUTTON)]}
            fileQuery="zzz"
          />
          <StoreCapture />
        </StateProvider>
      </TooltipProvider>,
    );
    expect(screen.getByText(NO_MATCH_ZZZ)).toBeTruthy();
    expect(mocks.workingTreeMounts).toBe(1);

    view.rerender(
      <TooltipProvider>
        <StateProvider>
          <OwnedChangesPanelBody
            {...panelProps()}
            hasAnything
            hasCommits={false}
            commits={[]}
            hasUnstaged
            unstagedFiles={[changedFile(WEB_BUTTON)]}
            fileQuery=""
          />
          <StoreCapture />
        </StateProvider>
      </TooltipProvider>,
    );
    expect(screen.queryByText(NO_MATCH_ZZZ)).toBeNull();
    expect(mocks.workingTreeMounts).toBe(1);
  });

  it("keeps PR commit rows visible when a query matches no PR file", () => {
    render(
      <TooltipProvider>
        <StateProvider>
          <OwnedChangesPanelBody
            {...panelProps()}
            hasAnything
            hasCommits={false}
            commits={[]}
            hasPRCommits
            prCommits={[PR_COMMIT]}
            hasPRFiles
            prFiles={[PR_FILE]}
            fileQuery="zzz"
          />
          <StoreCapture />
        </StateProvider>
      </TooltipProvider>,
    );

    expect(screen.queryByText(NO_MATCH_ZZZ)).toBeNull();
    const toggle = screen.getByTestId("commits-section-collapse-toggle");
    if (toggle.getAttribute("aria-expanded") === "false") fireEvent.click(toggle);
    expect(screen.getByText("PR commit message")).toBeTruthy();
  });
});
