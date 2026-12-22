import { act, cleanup, fireEvent, render, screen, waitFor } from "@testing-library/react";
import { beforeEach, afterEach, describe, expect, it, vi } from "vitest";
import type { TaskPlan, TaskPlanRevision } from "@/lib/types/http";

const { request, move, mark, metadata } = vi.hoisted(() => ({
  request: vi.fn().mockResolvedValue({}),
  move: vi.fn(),
  mark: vi.fn(),
  metadata: vi.fn(),
}));
const state = {
  taskOverview: { byId: { "task-1": { workflowId: "feature", workflowStepId: "plan" } } },
  kanban: { workflowId: "other", steps: [] },
  kanbanMulti: { snapshots: {} },
  tasks: { activeSessionId: "session-1" },
  taskSessions: { items: {} },
  chatInput: { planModeBySessionId: {} },
  setTaskPlan: vi.fn(),
  setPlanMode: vi.fn(),
  setActiveDocument: vi.fn(),
};
vi.mock("@/components/state-provider", () => ({
  useAppStore: (select: (s: typeof state) => unknown) => select(state),
}));
vi.mock("@/lib/ws/connection", () => ({ getWebSocketClient: () => ({ request }) }));
vi.mock("@/lib/api/domains/kanban-api", () => ({ moveTask: move }));
vi.mock("@/lib/api/domains/plan-api", () => ({ markPlanImplementationStarted: mark }));
vi.mock("@/hooks/domains/kanban/use-workflow-step-metadata", () => ({
  useWorkflowStepMetadata: metadata,
}));
vi.mock("@/hooks/domains/kanban/use-implement-fresh", () => ({ useImplementFresh: () => vi.fn() }));

const { downloadMock, toastMock } = vi.hoisted(() => ({
  downloadMock: vi.fn(),
  toastMock: vi.fn(),
}));
vi.mock("@/lib/utils/file-download", () => ({ triggerFileDownload: downloadMock }));
vi.mock("@/components/toast-provider", () => ({ useToast: () => ({ toast: toastMock }) }));
vi.mock("react-i18next", () => ({ useTranslation: () => ({ t: (key: string) => key }) }));
const current = { id: "plan", position: 0, events: { on_enter: [{ type: "enable_plan_mode" }] } };
const work = { id: "work", position: 1, events: { on_enter: [{ type: "auto_start_agent" }] } };
beforeEach(() => {
  metadata.mockReturnValue([current, work]);
});

vi.mock("./task-plan-revisions", () => ({
  TaskPlanRevisions: () => null,
}));

vi.mock("./chat/implement-plan-button", () => ({
  ImplementPlanButton: ({
    onClick,
    disabled,
  }: {
    onClick: (fresh: boolean) => void;
    disabled?: boolean;
  }) => (
    <button
      type="button"
      data-testid={IMPLEMENT_BUTTON}
      disabled={disabled}
      onClick={() => onClick(false)}
    >
      Implement
    </button>
  ),
}));

import { PlanPanelHeader } from "./task-plan-panel-header";

const IMPLEMENT_BUTTON = "implement-button";
const TASK_1 = "task-1";
const REVISIONS: TaskPlanRevision[] = [];
const DEFAULT_DRAFT = "draft that will be sent";
const DOWNLOAD_LABEL = "task:download";
const SAVED_PLAN = { task_id: TASK_1, content: "saved content", title: "Plan" } as TaskPlan;

afterEach(() => {
  cleanup();
  vi.clearAllMocks();
  downloadMock.mockReset();
  toastMock.mockClear();
});

function header(
  attemptSave: (content: string, title?: string) => Promise<TaskPlan | null>,
  draftContent = DEFAULT_DRAFT,
  activeSessionId: string | null = "session-1",
  plan: TaskPlan | null = null,
) {
  return (
    <PlanPanelHeader
      taskId={TASK_1}
      plan={plan}
      draftContent={draftContent}
      hasUnsavedChanges={true}
      activeSessionId={activeSessionId}
      revisions={REVISIONS}
      isLoadingRevisions={false}
      isSaving={false}
      isAgentBusy={false}
      attemptSave={attemptSave}
      onOpenRevisions={() => {}}
      onRevert={async () => null}
      loadRevisionContent={async () => ""}
      previewRevisionId={null}
      setPreviewRevision={() => {}}
      comparePair={[null, null]}
      toggleCompareSelection={() => {}}
      clearComparePair={() => {}}
    />
  );
}

function renderHeader(attemptSave: (content: string, title?: string) => Promise<TaskPlan | null>) {
  return render(header(attemptSave));
}

it("downloads the current draft without a session, save, or implementation", () => {
  const attemptSave = vi.fn().mockResolvedValue(null);
  const draft = "# Olá 🌍\n\nDraft line\n";
  const view = render(header(attemptSave, draft, null, SAVED_PLAN));

  fireEvent.click(screen.getByRole("button", { name: DOWNLOAD_LABEL }));
  expect(downloadMock).toHaveBeenCalledWith({
    fileName: "plan.md",
    content: draft,
    isBinary: false,
  });
  expect(attemptSave).not.toHaveBeenCalled();
  expect(request).not.toHaveBeenCalled();
  expect(move).not.toHaveBeenCalled();
  const nextDraft = "Updated\n雪";
  view.rerender(header(attemptSave, nextDraft, null, SAVED_PLAN));
  fireEvent.click(screen.getByRole("button", { name: DOWNLOAD_LABEL }));
  expect(downloadMock).toHaveBeenLastCalledWith({
    fileName: "plan.md",
    content: nextDraft,
    isBinary: false,
  });
});

it.each(["", " \n\t "])("disables download for an empty or whitespace draft", (draft) => {
  render(header(vi.fn(), draft, null));
  expect(screen.getByRole("button", { name: DOWNLOAD_LABEL })).toHaveProperty("disabled", true);
});

it("shows localized feedback when the download helper throws", () => {
  downloadMock.mockImplementation(() => {
    throw new Error("failure");
  });
  const attemptSave = vi.fn();
  render(header(attemptSave, "draft", null));
  fireEvent.click(screen.getByRole("button", { name: DOWNLOAD_LABEL }));
  expect(toastMock).toHaveBeenCalledWith({ title: "task:failedToDownloadFile" });
  expect(attemptSave).not.toHaveBeenCalled();
  expect(request).not.toHaveBeenCalled();
  expect(move).not.toHaveBeenCalled();
});

describe("PlanPanelHeader Implement routes through the guarded save entry point", () => {
  it("calls the attemptSave prop, not a separate raw save path, before implementing", async () => {
    // Regression test: handleImplement used to call a raw savePlan prop that
    // bypassed usePlanDraft's attemptSave wrapper, so an oversized draft
    // rejected via the Implement button was never recorded in the autosave
    // suppression ref — the very next autosave tick resubmitted the same
    // rejected content. Routing through attemptSave (whatever the caller
    // passes as this prop) closes that gap; this test pins that the panel's
    // wiring passes the guarded callback and that a rejection here does not
    // proceed to implement.
    const attemptSave = vi.fn().mockResolvedValue(null); // simulates a size rejection
    renderHeader(attemptSave);

    fireEvent.click(screen.getByTestId(IMPLEMENT_BUTTON));

    await waitFor(() => expect(attemptSave).toHaveBeenCalledWith(DEFAULT_DRAFT, undefined));
    expect(request).not.toHaveBeenCalled();
    expect(move).not.toHaveBeenCalled();
  });

  it("proceeds to implement once the guarded save succeeds", async () => {
    const savedPlan: TaskPlan = {
      task_id: TASK_1,
      content: DEFAULT_DRAFT,
      title: "Plan",
    } as TaskPlan;
    const attemptSave = vi.fn().mockResolvedValue(savedPlan);
    renderHeader(attemptSave);

    fireEvent.click(screen.getByTestId(IMPLEMENT_BUTTON));

    await waitFor(() =>
      expect(move).toHaveBeenCalledExactlyOnceWith(
        TASK_1,
        expect.objectContaining({ workflow_step_id: "work" }),
      ),
    );
    expect(request).not.toHaveBeenCalled();
    expect(mark).toHaveBeenCalledWith(TASK_1, "session-1");
    expect(attemptSave).toHaveBeenCalledWith(DEFAULT_DRAFT, undefined);
  });
});

// @covers AC-TASKS-PLAN-IMPLEMENTATION-001.2 AC-TASKS-PLAN-IMPLEMENTATION-001.3
it.each(["destination", "session", "unmount"])(
  "abandons a changed %s during save",
  async (reason) => {
    let finish!: (plan: TaskPlan) => void;
    const save = vi.fn(
      () =>
        new Promise<TaskPlan>((resolve) => {
          finish = resolve;
        }),
    );
    const view = renderHeader(save);
    fireEvent.click(screen.getByTestId(IMPLEMENT_BUTTON));
    expect(move).not.toHaveBeenCalled();
    if (reason === "destination") metadata.mockReturnValue([current, { ...work, id: "changed" }]);
    if (reason === "unmount") view.unmount();
    else
      view.rerender(header(save, DEFAULT_DRAFT, reason === "session" ? "session-2" : "session-1"));
    await act(async () => finish(SAVED_PLAN));
    expect(move).not.toHaveBeenCalled();
    expect(request).not.toHaveBeenCalled();
    expect(mark).not.toHaveBeenCalled();
  },
);

it("waits for workflow data before accepting a panel retry", async () => {
  metadata.mockReturnValue([]);
  const save = vi.fn().mockResolvedValue(SAVED_PLAN);
  const view = renderHeader(save);
  await act(async () => {
    fireEvent.click(screen.getByTestId(IMPLEMENT_BUTTON));
  });
  expect(toastMock).toHaveBeenCalled();
  expect(request).not.toHaveBeenCalled();
  expect(move).not.toHaveBeenCalled();
  metadata.mockReturnValue([current, work]);
  view.rerender(header(save));
  fireEvent.click(screen.getByTestId(IMPLEMENT_BUTTON));
  await waitFor(() => expect(move).toHaveBeenCalledTimes(1));
});

// @covers AC-TASKS-PLAN-IMPLEMENTATION-001.4
it("keeps a panel outside planning on direct delivery", async () => {
  metadata.mockReturnValue([{ ...current, events: {} }, work]);
  renderHeader(vi.fn().mockResolvedValue(SAVED_PLAN));
  fireEvent.click(screen.getByTestId(IMPLEMENT_BUTTON));
  await waitFor(() =>
    expect(request).toHaveBeenCalledExactlyOnceWith(
      "message.add",
      expect.objectContaining({ task_id: TASK_1 }),
      10000,
    ),
  );
  expect(move).not.toHaveBeenCalled();
});
