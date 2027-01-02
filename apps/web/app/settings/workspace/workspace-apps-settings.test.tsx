import { cleanup, fireEvent, render, screen, waitFor } from "@testing-library/react";
import { afterEach, describe, expect, it, vi } from "vitest";
import type { WorkspaceItem } from "@/lib/state/slices/workspace/selectors";
import { WorkspaceAppsSettings } from "./workspace-apps-settings";

const listRoutinesMock = vi.hoisted(() => vi.fn());
vi.mock("@/lib/api/domains/office-api", () => ({
  listRoutines: (...args: unknown[]) => listRoutinesMock(...args),
}));
vi.mock("@/hooks/domains/features/use-feature", () => ({ useFeature: () => true }));

const OFFICE_SWITCH = "workspace-office-switch";
const TURN_OFF_DESCRIPTION = "workspace-office-turn-off-description";
const TURN_OFF_CONFIRM = "workspace-office-turn-off-confirm";
const OFFICE_WORKSPACE: WorkspaceItem = {
  id: "office-1",
  name: "Office",
  owner_id: "owner",
  office_workflow_id: "wf-office",
  created_at: "2026-01-01T00:00:00Z",
  updated_at: "2026-01-01T00:00:00Z",
};

const KANBAN_WORKSPACE: WorkspaceItem = {
  ...OFFICE_WORKSPACE,
  id: "kanban-1",
  office_workflow_id: null,
};

function renderSettings(
  workspace: WorkspaceItem,
  {
    enabled = true,
    onChange = vi.fn(),
  }: { enabled?: boolean; onChange?: (value: boolean) => void } = {},
) {
  return {
    onChange,
    ...render(
      <WorkspaceAppsSettings
        workspace={workspace}
        enabled={enabled}
        canConfigure
        isDirty={false}
        onChange={onChange}
      />,
    ),
  };
}

afterEach(() => {
  cleanup();
  listRoutinesMock.mockReset();
});

describe("WorkspaceAppsSettings", () => {
  it("shows the active routine count and confirms turning Office off", async () => {
    listRoutinesMock.mockResolvedValue({
      routines: [{ status: "active" }, { status: "paused" }, { status: "active" }],
    });
    const { onChange } = renderSettings(OFFICE_WORKSPACE);
    expect(screen.getByTestId("workspace-office-icon")).toBeTruthy();
    const toggle = screen.getByTestId(OFFICE_SWITCH);
    expect(toggle.getAttribute("aria-checked")).toBe("true");

    fireEvent.click(toggle);
    expect((screen.getByTestId(TURN_OFF_CONFIRM) as HTMLButtonElement).disabled).toBe(true);
    await waitFor(() =>
      expect(screen.getByTestId(TURN_OFF_DESCRIPTION).textContent).toBe(
        "2 active routines will pause. Work already running will finish. Runs missed while Office is off are skipped.",
      ),
    );
    expect((screen.getByTestId(TURN_OFF_CONFIRM) as HTMLButtonElement).disabled).toBe(false);
    expect(onChange).not.toHaveBeenCalled();
    expect(toggle.getAttribute("aria-checked")).toBe("true");

    fireEvent.click(screen.getByTestId(TURN_OFF_CONFIRM));
    expect(onChange).toHaveBeenCalledWith(false);
    expect(screen.queryByRole("alertdialog")).toBeNull();
  });

  it("accepts zero active routines as a valid count", async () => {
    listRoutinesMock.mockResolvedValue({ routines: [{ status: "paused" }] });
    renderSettings(OFFICE_WORKSPACE);
    fireEvent.click(screen.getByTestId(OFFICE_SWITCH));
    await waitFor(() =>
      expect(screen.getByTestId(TURN_OFF_DESCRIPTION).textContent).toBe(
        "Work already running will finish. Runs missed while Office is off are skipped.",
      ),
    );
  });

  it("keeps the switch on when turning off is cancelled", async () => {
    listRoutinesMock.mockResolvedValue({ routines: [{ status: "active" }] });
    const { onChange } = renderSettings(OFFICE_WORKSPACE);
    const toggle = screen.getByTestId(OFFICE_SWITCH);
    fireEvent.click(toggle);
    await waitFor(() =>
      expect((screen.getByTestId(TURN_OFF_CONFIRM) as HTMLButtonElement).disabled).toBe(false),
    );
    fireEvent.click(screen.getByTestId("workspace-office-turn-off-cancel"));
    expect(onChange).not.toHaveBeenCalled();
    expect(toggle.getAttribute("aria-checked")).toBe("true");
    expect(screen.queryByRole("alertdialog")).toBeNull();
  });

  it("shows the notice without a number and allows confirming when the read fails", async () => {
    listRoutinesMock.mockRejectedValue(new Error("unavailable"));
    const { onChange } = renderSettings(OFFICE_WORKSPACE);
    fireEvent.click(screen.getByTestId(OFFICE_SWITCH));
    await waitFor(() =>
      expect(screen.getByTestId(TURN_OFF_DESCRIPTION).textContent).toBe(
        "Active routines will pause. Work already running will finish. Runs missed while Office is off are skipped.",
      ),
    );
    const confirm = screen.getByTestId(TURN_OFF_CONFIRM);
    expect((confirm as HTMLButtonElement).disabled).toBe(false);
    fireEvent.click(confirm);
    expect(onChange).toHaveBeenCalledWith(false);
  });

  it("turns Office on without a dialog", () => {
    const { onChange } = renderSettings(OFFICE_WORKSPACE, { enabled: false });
    fireEvent.click(screen.getByTestId(OFFICE_SWITCH));
    expect(onChange).toHaveBeenCalledWith(true);
    expect(screen.queryByRole("alertdialog")).toBeNull();
    expect(listRoutinesMock).not.toHaveBeenCalled();
  });

  it("keeps the Kanban row for ordinary workspaces", () => {
    const { onChange } = renderSettings(KANBAN_WORKSPACE);
    expect(screen.getByTestId("workspace-kanban-icon")).toBeTruthy();
    expect(screen.getByText("Boards, lists and threads for your tasks")).toBeTruthy();
    const toggle = screen.getByRole("switch", { name: "Kanban" });
    fireEvent.click(toggle);
    expect(onChange).toHaveBeenCalledWith(false);
    expect(screen.queryByRole("alertdialog")).toBeNull();
  });
});
