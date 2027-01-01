import { createElement, useSyncExternalStore } from "react";
import { act, cleanup, fireEvent, render, screen } from "@testing-library/react";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import {
  MRTopbarButton,
  mrTriggerClass,
  openDesktopMRReview,
  openMobileMRReview,
} from "./mr-topbar-button";
import type { TaskMR } from "@/lib/types/gitlab";

afterEach(cleanup);

const OPEN_DELAY_MS = 150;
const TRIGGER_TESTID = "mr-topbar-button";
const POPOVER_STUB_TESTID = "mr-ci-popover-stub";

const gitlabMocks = vi.hoisted(() => ({ mrs: [] as TaskMR[] }));
const touchMocks = vi.hoisted(() => ({ usesTouchDrawer: false }));
const dockviewMocks = vi.hoisted(() => {
  const listeners = new Set<() => void>();
  const state = {
    addMRPanel: vi.fn(),
    api: {} as object | null,
    currentLayoutEnvId: null as string | null,
    isRestoringLayout: false,
  };
  return {
    state,
    listeners,
    get addMRPanel() {
      return state.addMRPanel;
    },
    get isRestoringLayout() {
      return state.isRestoringLayout;
    },
    set(patch: Partial<typeof state>) {
      Object.assign(state, patch);
      listeners.forEach((listener) => listener());
    },
  };
});

vi.mock("@/lib/state/dockview-store", () => ({
  useDockviewStore: (selector: (state: unknown) => unknown) =>
    useSyncExternalStore(
      (onChange: () => void) => {
        dockviewMocks.listeners.add(onChange);
        return () => dockviewMocks.listeners.delete(onChange);
      },
      () => selector(dockviewMocks.state),
    ),
}));

vi.mock("@/components/state-provider", () => ({
  useAppStore: (selector: (state: unknown) => unknown) =>
    selector({
      tasks: { activeTaskId: "task-1", activeSessionId: "session-1" },
      workspaces: { activeId: "workspace-1" },
      repositories: { itemsByWorkspaceId: { "workspace-1": [] } },
      removeTaskMR: vi.fn(),
      setMobileSessionReview: vi.fn(),
    }),
}));

vi.mock("@/hooks/domains/gitlab/use-task-mr", () => ({
  useGitLabAvailable: () => true,
  useTaskMRs: () => gitlabMocks.mrs,
  useUnlinkTaskMR: () => vi.fn(async () => {}),
  useWorkspaceMRs: vi.fn(),
}));

vi.mock("@/hooks/domains/kanban/use-task-by-id", () => ({
  useTaskById: () => ({ id: "task-1", repositories: [] }),
}));

vi.mock("@/components/toast-provider", () => ({
  useToast: () => ({ toast: vi.fn() }),
}));

vi.mock("./task-mr-link-dialog", () => ({ TaskMRLinkDialog: () => null }));
vi.mock("./mr-automation-controls", () => ({ MRAutomationControls: () => null }));
vi.mock("./mr-ci-popover", () => ({
  MRCIPopover: ({ mr }: { mr: TaskMR }) => (
    <div data-testid="mr-ci-popover-stub">popover for !{mr.mr_iid}</div>
  ),
}));

vi.mock("@/hooks/use-compact-task-chrome", () => ({
  useTouchDrawer: () => touchMocks.usesTouchDrawer,
}));

function singleMR(overrides: Partial<TaskMR> = {}): TaskMR {
  return {
    id: "association-1",
    task_id: "task-1",
    host: "https://gitlab.example",
    project_path: "group/project",
    mr_iid: 81,
    mr_url: "https://gitlab.example/group/project/-/merge_requests/81",
    mr_title: "Test MR",
    head_branch: "feature",
    base_branch: "main",
    author_username: "alice",
    state: "opened",
    approval_state: "",
    pipeline_state: "",
    merge_status: "",
    draft: false,
    approval_count: 0,
    required_approvals: 0,
    pipeline_jobs_total: 0,
    pipeline_jobs_pass: 0,
    reviewer_count: 0,
    unapproved_reviewers: 0,
    unresolved_discussions: 0,
    created_at: "",
    updated_at: "",
    ...overrides,
  } as TaskMR;
}

describe("MRTopbarButton hover preview", () => {
  beforeEach(() => {
    vi.useFakeTimers();
    touchMocks.usesTouchDrawer = false;
    dockviewMocks.addMRPanel.mockClear();
    dockviewMocks.set({ api: {}, isRestoringLayout: false });
  });

  afterEach(() => {
    cleanup();
    vi.useRealTimers();
  });

  it("AC23: opens the popover after hovering the trigger past the open delay", () => {
    gitlabMocks.mrs = [singleMR()];
    render(createElement(MRTopbarButton));
    const trigger = screen.getByTestId(TRIGGER_TESTID);

    expect(screen.queryByTestId(POPOVER_STUB_TESTID)).toBeNull();
    act(() => {
      fireEvent.mouseEnter(trigger);
    });
    expect(screen.queryByTestId("mr-topbar-popover")).toBeNull();
    act(() => {
      vi.advanceTimersByTime(OPEN_DELAY_MS);
    });
    expect(screen.getByTestId(POPOVER_STUB_TESTID).textContent).toContain("!81");

    act(() => {
      fireEvent.mouseLeave(trigger);
      vi.advanceTimersByTime(OPEN_DELAY_MS);
    });
    expect(screen.queryByTestId(POPOVER_STUB_TESTID)).toBeNull();
  });

  it("AC25: clicking the trigger opens the MR detail panel directly, closing any open hover popover", () => {
    gitlabMocks.mrs = [singleMR()];
    render(createElement(MRTopbarButton));
    const trigger = screen.getByTestId(TRIGGER_TESTID);

    act(() => {
      fireEvent.mouseEnter(trigger);
      vi.advanceTimersByTime(OPEN_DELAY_MS);
    });
    expect(screen.getByTestId(POPOVER_STUB_TESTID)).toBeTruthy();

    fireEvent.pointerDown(trigger, { button: 0, pointerId: 1, pointerType: "mouse" });
    fireEvent.pointerUp(trigger, { button: 0, pointerId: 1, pointerType: "mouse" });
    fireEvent.click(trigger);
    // Single-MR desktop click has no dropdown to open — it goes straight to
    // the MR detail panel (mirrors GitHub's PRSingleButton), so there is no
    // aria-expanded dropdown state to assert here, only the panel call and
    // the hover popover closing.
    expect(dockviewMocks.addMRPanel).toHaveBeenCalledTimes(1);
    expect(screen.queryByTestId(POPOVER_STUB_TESTID)).toBeNull();
  });

  it("keeps a direct click pending until the Dockview layout has settled", () => {
    dockviewMocks.set({ isRestoringLayout: true });
    gitlabMocks.mrs = [singleMR()];
    const view = render(createElement(MRTopbarButton));
    const trigger = screen.getByTestId(TRIGGER_TESTID);

    act(() => {
      fireEvent.click(trigger);
    });
    expect(dockviewMocks.addMRPanel).not.toHaveBeenCalled();

    dockviewMocks.set({ currentLayoutEnvId: "env-1", isRestoringLayout: false });
    act(() => {
      view.rerender(createElement(MRTopbarButton, { compact: true }));
    });
    expect(dockviewMocks.addMRPanel).toHaveBeenCalledTimes(1);
  });

  it("AC26: on touch, no hover popover is ever rendered and the dropdown still opens on click", () => {
    touchMocks.usesTouchDrawer = true;
    gitlabMocks.mrs = [singleMR()];
    render(createElement(MRTopbarButton));
    const trigger = screen.getByTestId(TRIGGER_TESTID);

    act(() => {
      fireEvent.mouseEnter(trigger);
      vi.advanceTimersByTime(OPEN_DELAY_MS * 2);
    });
    expect(screen.queryByTestId(POPOVER_STUB_TESTID)).toBeNull();
    expect(screen.queryByTestId("mr-topbar-popover")).toBeNull();

    fireEvent.pointerDown(trigger, { button: 0, pointerId: 1, pointerType: "touch" });
    fireEvent.pointerUp(trigger, { button: 0, pointerId: 1, pointerType: "touch" });
    fireEvent.click(trigger);
    expect(trigger.getAttribute("aria-expanded")).toBe("true");
  });

  it("opens the tabbed popover on hover for the multi-MR case", () => {
    touchMocks.usesTouchDrawer = false;
    gitlabMocks.mrs = [singleMR({ id: "a", mr_iid: 1 }), singleMR({ id: "b", mr_iid: 2 })];
    render(createElement(MRTopbarButton));
    const trigger = screen.getByTestId(TRIGGER_TESTID);

    act(() => {
      fireEvent.mouseEnter(trigger);
      vi.advanceTimersByTime(OPEN_DELAY_MS);
    });
    expect(screen.getAllByRole("tab").map((tab) => tab.textContent)).toEqual(["!1", "!2"]);

    act(() => {
      fireEvent.click(screen.getAllByRole("tab")[1]);
    });
    expect(screen.getByTestId(POPOVER_STUB_TESTID).textContent).toBe("popover for !2");
  });
});

describe("MRTopbarButton desktop review opener — layout settling", () => {
  beforeEach(() => {
    gitlabMocks.mrs = [singleMR()];
    dockviewMocks.addMRPanel.mockClear();
    dockviewMocks.set({ api: {}, currentLayoutEnvId: null, isRestoringLayout: false });
  });

  afterEach(cleanup);

  it("re-opens the panel after the env-switch restore that would have discarded it", () => {
    render(createElement(MRTopbarButton));
    act(() => {
      fireEvent.click(screen.getByTestId(TRIGGER_TESTID));
    });
    expect(dockviewMocks.addMRPanel).toHaveBeenCalled();
    const callsBeforeRestore = dockviewMocks.addMRPanel.mock.calls.length;

    act(() => {
      dockviewMocks.set({ currentLayoutEnvId: "env-1", isRestoringLayout: false });
    });

    expect(dockviewMocks.addMRPanel.mock.calls.length).toBeGreaterThan(callsBeforeRestore);
  });

  it("does not re-open the panel on a later layout change once the env has settled", () => {
    dockviewMocks.set({ currentLayoutEnvId: "env-1" });
    render(createElement(MRTopbarButton));
    act(() => {
      fireEvent.click(screen.getByTestId(TRIGGER_TESTID));
    });
    const callsAfterClick = dockviewMocks.addMRPanel.mock.calls.length;
    expect(callsAfterClick).toBeGreaterThan(0);

    act(() => {
      dockviewMocks.set({ isRestoringLayout: true });
    });
    act(() => {
      dockviewMocks.set({ isRestoringLayout: false });
    });

    expect(dockviewMocks.addMRPanel.mock.calls.length).toBe(callsAfterClick);
  });

  it("retains the intent when a stale env id makes the layout look settled mid-remount", () => {
    dockviewMocks.set({ api: null, currentLayoutEnvId: "stale-env", isRestoringLayout: false });
    render(createElement(MRTopbarButton));
    act(() => {
      fireEvent.click(screen.getByTestId(TRIGGER_TESTID));
    });
    expect(dockviewMocks.addMRPanel).not.toHaveBeenCalled();

    act(() => {
      dockviewMocks.set({ api: {}, currentLayoutEnvId: "env-1" });
    });
    expect(dockviewMocks.addMRPanel).toHaveBeenCalled();
  });

  it("defers the open until dockview exists when clicked before onReady", () => {
    dockviewMocks.set({ api: null });
    render(createElement(MRTopbarButton));
    act(() => {
      fireEvent.click(screen.getByTestId(TRIGGER_TESTID));
    });
    expect(dockviewMocks.addMRPanel).not.toHaveBeenCalled();

    act(() => {
      dockviewMocks.set({ api: {}, currentLayoutEnvId: "env-1" });
    });
    expect(dockviewMocks.addMRPanel).toHaveBeenCalled();
  });
});

describe("mrTriggerClass", () => {
  afterEach(cleanup);

  it("does not render a generic link control for an unlinked task", () => {
    gitlabMocks.mrs = [];
    render(createElement(MRTopbarButton));

    expect(screen.queryByRole("button", { name: "Link GitLab merge request" })).toBeNull();
  });

  it("keeps the linked merge request status control", () => {
    gitlabMocks.mrs = [
      {
        id: "association-1",
        mr_iid: 81,
        state: "opened",
        project_path: "group/project",
        mr_url: "https://gitlab.example/group/project/-/merge_requests/81",
      } as TaskMR,
    ];
    render(createElement(MRTopbarButton));

    const trigger = screen.getByTestId(TRIGGER_TESTID);
    expect(trigger.getAttribute("data-mr-iid")).toBe("81");
  });

  it("uses a 44px trigger on mobile", () => {
    expect(mrTriggerClass(true, true)).toContain("h-11");
    expect(mrTriggerClass(true, true)).toContain("w-11");
  });

  it("opens the exact selected MR instead of the first linked MR", () => {
    const setReview = vi.fn();
    openMobileMRReview(setReview, "session-1", {
      host: "https://gitlab.example",
      project_path: "group/b",
      mr_iid: 22,
    } as TaskMR);
    expect(setReview).toHaveBeenCalledWith(
      "session-1",
      "gitlab:https%3A%2F%2Fgitlab.example:group%2Fb:22",
    );
  });

  it("confirms desktop MR focus after dockview finishes its layout work", () => {
    const addMRPanel = vi.fn();
    const scheduled: FrameRequestCallback[] = [];
    const schedule = vi.fn((callback: FrameRequestCallback) => {
      scheduled.push(callback);
      return scheduled.length;
    });
    const mr = {
      host: "https://gitlab.example",
      project_path: "group/b",
      mr_iid: 22,
    } as TaskMR;

    openDesktopMRReview(addMRPanel, mr, schedule);
    expect(addMRPanel).toHaveBeenCalledTimes(1);
    scheduled.shift()?.(0);
    expect(addMRPanel).toHaveBeenCalledTimes(1);
    scheduled.shift()?.(0);
    expect(addMRPanel).toHaveBeenLastCalledWith("https://gitlab.example|group/b|22");
    expect(addMRPanel).toHaveBeenCalledTimes(2);
  });
});

describe("MRTopbarButton keyboard activation", () => {
  beforeEach(() => {
    vi.useFakeTimers();
    touchMocks.usesTouchDrawer = false;
  });

  afterEach(() => {
    cleanup();
    vi.useRealTimers();
  });

  it("Enter opens the tabbed popover with focus on the selected tab, so keyboard users reach its actions", () => {
    touchMocks.usesTouchDrawer = false;
    gitlabMocks.mrs = [singleMR({ id: "a", mr_iid: 1 }), singleMR({ id: "b", mr_iid: 2 })];
    render(createElement(MRTopbarButton));
    const trigger = screen.getByTestId(TRIGGER_TESTID);

    act(() => {
      trigger.focus();
      fireEvent.keyDown(trigger, { key: "Enter" });
    });
    const selected = screen
      .getAllByRole("tab")
      .find((tab) => tab.getAttribute("aria-selected") === "true");
    expect(selected?.textContent).toBe("!1");
    expect(document.activeElement).toBe(selected);
    expect(screen.queryByRole("menu")).toBeNull();
  });
});
