import { cleanup, fireEvent, render, screen } from "@testing-library/react";
import { afterEach, describe, expect, it, vi } from "vitest";
import type { WorkflowMovePreviewStepAgent } from "@/lib/api";
import type { AgentProfileOption } from "@/lib/state/slices";
import { WORKFLOW_DEFAULT_AGENT_VALUE, WorkflowStepAgentField } from "./workflow-step-agent-field";

const TASK_ONLY = "Only for this task";
const PROFILE_B = "profile-b";
const storeState = vi.hoisted(() => ({
  value: {
    kanban: { tasks: [] as Array<{ id: string; primaryExecutorProfileId?: string }> },
    kanbanMulti: { snapshots: {} },
    taskOverview: {
      byId: {} as Record<string, { id: string; primaryExecutorProfileId?: string }>,
    },
    executors: { items: [{ profiles: [{ id: "remote" }] }] },
    agentProfiles: {
      items: [
        {
          id: "profile-a",
          label: "Luna A",
          agent_id: "agent",
          agent_name: "Agent",
          cli_passthrough: false,
          enabled: true,
        },
        {
          id: "profile-b",
          label: "Haiku",
          agent_id: "agent",
          agent_name: "Agent",
          cli_passthrough: false,
          enabled: true,
        },
        {
          id: "disabled",
          label: "Off",
          agent_id: "agent",
          agent_name: "Agent",
          cli_passthrough: false,
          enabled: false,
        },
      ],
    },
  },
}));

vi.mock("@/components/state-provider", () => ({
  useAppStore: (selector: (state: typeof storeState.value) => unknown) =>
    selector(storeState.value),
}));
vi.mock("@/hooks/domains/session/use-compatible-agent-profiles", () => ({
  useCompatibleAgentProfiles: (profiles: AgentProfileOption[], executor: { id: string } | null) =>
    profiles.filter(
      (item) => item.enabled !== false && !(executor?.id === "remote" && item.id === PROFILE_B),
    ),
}));
vi.mock("@/components/task-create-dialog-options", () => ({
  useAgentProfileOptions: (profiles: AgentProfileOption[]) =>
    profiles.map((item) => ({ value: item.id, label: item.label, renderLabel: () => item.label })),
}));

afterEach(() => {
  cleanup();
  storeState.value.taskOverview.byId = {};
});

function makeStepAgent(
  overrides: Partial<WorkflowMovePreviewStepAgent> = {},
): WorkflowMovePreviewStepAgent {
  return {
    mode: "choice",
    baseline_profile_id: "profile-a",
    baseline_source: "step",
    has_saved_choice: false,
    effective_profile_id: "profile-a",
    ...overrides,
  };
}

describe("WorkflowStepAgentField", () => {
  it("shows Workflow default with the baseline name and omits the baseline profile", () => {
    render(
      <WorkflowStepAgentField
        taskId="task-1"
        stepAgent={makeStepAgent()}
        draftValue={undefined}
        onDraftValueChange={vi.fn()}
        isTouchSurface={false}
      />,
    );

    expect(screen.getByRole("combobox", { name: "Agent" }).textContent).toContain(
      "Workflow default (Luna A)",
    );
    expect(screen.queryByText(TASK_ONLY)).toBeNull();
    fireEvent.click(screen.getByRole("combobox", { name: "Agent" }));
    expect(screen.getByRole("option", { name: "Haiku" })).toBeTruthy();
    expect(screen.queryByRole("option", { name: "Luna A" })).toBeNull();
  });

  it("sends a chosen profile and marks it as task-only", () => {
    const onChange = vi.fn();
    render(
      <WorkflowStepAgentField
        taskId="task-1"
        stepAgent={makeStepAgent()}
        draftValue={undefined}
        onDraftValueChange={onChange}
        isTouchSurface
      />,
    );

    fireEvent.click(screen.getByRole("combobox", { name: "Agent" }));
    fireEvent.click(screen.getByRole("option", { name: "Haiku" }));
    expect(onChange).toHaveBeenCalledWith(PROFILE_B);

    cleanup();
    render(
      <WorkflowStepAgentField
        taskId="task-1"
        stepAgent={makeStepAgent()}
        draftValue={PROFILE_B}
        onDraftValueChange={onChange}
        isTouchSurface
      />,
    );
    expect(screen.getByText(TASK_ONLY)).toBeTruthy();
  });

  it("keeps a saved choice equal to the baseline distinct and resets it via Workflow default", () => {
    const onChange = vi.fn();
    render(
      <WorkflowStepAgentField
        taskId="task-1"
        stepAgent={makeStepAgent({
          has_saved_choice: true,
          effective_profile_id: "profile-a",
        })}
        draftValue={undefined}
        onDraftValueChange={onChange}
        isTouchSurface={false}
      />,
    );

    expect(screen.getByRole("combobox", { name: "Agent" }).textContent).toContain("Luna A");
    expect(screen.getByText(TASK_ONLY)).toBeTruthy();
    fireEvent.click(screen.getByRole("combobox", { name: "Agent" }));
    expect(screen.getByRole("option", { name: "Luna A" })).toBeTruthy();
    fireEvent.click(screen.getByRole("option", { name: /Workflow default/ }));
    expect(onChange).toHaveBeenCalledWith("");
  });

  it("names an unavailable selected profile and asks for another agent", () => {
    const onChange = vi.fn();
    render(
      <WorkflowStepAgentField
        taskId="task-1"
        stepAgent={makeStepAgent({
          has_saved_choice: true,
          effective_profile_id: "disabled",
        })}
        draftValue={undefined}
        onDraftValueChange={onChange}
        isTouchSurface={false}
      />,
    );

    expect(screen.getByRole("alert").textContent).toContain(
      "Off can't run on this task. Pick another agent.",
    );
    expect(screen.getByRole("combobox", { name: "Agent" }).textContent).toContain("Off");
  });
});

describe("WorkflowStepAgentField refused and incompatible agents", () => {
  it("explains a choice the server refused even when the list still offers it", () => {
    render(
      <WorkflowStepAgentField
        taskId="task-1"
        stepAgent={makeStepAgent()}
        draftValue={PROFILE_B}
        onDraftValueChange={vi.fn()}
        isTouchSurface={false}
        rejected
      />,
    );

    expect(screen.getByRole("alert").textContent).toBe(
      "Haiku can't run on this task. Pick another agent.",
    );
    expect(screen.queryByText(TASK_ONLY)).toBeNull();
  });

  it("checks compatibility for a task that is only in the overview", () => {
    storeState.value.taskOverview.byId["task-1"] = {
      id: "task-1",
      primaryExecutorProfileId: "remote",
    };
    render(
      <WorkflowStepAgentField
        taskId="task-1"
        stepAgent={makeStepAgent()}
        draftValue={undefined}
        onDraftValueChange={vi.fn()}
        isTouchSurface={false}
      />,
    );

    fireEvent.click(screen.getByRole("combobox", { name: "Agent" }));
    expect(screen.queryByRole("option", { name: "Haiku" })).toBeNull();
  });
});

describe("WorkflowStepAgentField baseline labels", () => {
  it("uses the current agent label when no baseline exists", () => {
    render(
      <WorkflowStepAgentField
        taskId="task-1"
        stepAgent={makeStepAgent({
          baseline_profile_id: "",
          baseline_source: "none",
          effective_profile_id: "",
        })}
        draftValue={undefined}
        onDraftValueChange={vi.fn()}
        isTouchSurface={false}
      />,
    );
    expect(screen.getByRole("combobox", { name: "Agent" }).textContent).toContain(
      "Workflow default (Current agent)",
    );
    expect(WORKFLOW_DEFAULT_AGENT_VALUE).toBeTruthy();
  });
});
