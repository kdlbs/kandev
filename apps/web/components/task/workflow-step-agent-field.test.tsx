import { cleanup, fireEvent, render, screen } from "@testing-library/react";
import { afterEach, describe, expect, it, vi } from "vitest";
import type { WorkflowMovePreviewStepAgent } from "@/lib/api";
import type { AgentProfileOption } from "@/lib/state/slices";
import { WORKFLOW_DEFAULT_AGENT_VALUE, WorkflowStepAgentField } from "./workflow-step-agent-field";

const storeState = vi.hoisted(() => ({
  value: {
    kanban: { tasks: [] as Array<{ id: string; primaryExecutorProfileId?: string }> },
    executors: { items: [] as Array<{ profiles?: Array<{ id: string }> }> },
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
  useCompatibleAgentProfiles: (profiles: AgentProfileOption[]) =>
    profiles.filter((item) => item.enabled !== false),
}));
vi.mock("@/components/task-create-dialog-options", () => ({
  useAgentProfileOptions: (profiles: AgentProfileOption[]) =>
    profiles.map((item) => ({ value: item.id, label: item.label, renderLabel: () => item.label })),
}));

afterEach(cleanup);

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
    expect(screen.queryByText("Only for this task")).toBeNull();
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
    expect(onChange).toHaveBeenCalledWith("profile-b");

    cleanup();
    render(
      <WorkflowStepAgentField
        taskId="task-1"
        stepAgent={makeStepAgent()}
        draftValue="profile-b"
        onDraftValueChange={onChange}
        isTouchSurface
      />,
    );
    expect(screen.getByText("Only for this task")).toBeTruthy();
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
    expect(screen.getByText("Only for this task")).toBeTruthy();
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
