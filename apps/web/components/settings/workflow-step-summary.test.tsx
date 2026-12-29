import { cleanup, fireEvent, render, screen, within } from "@testing-library/react";
import { TooltipProvider } from "@kandev/ui/tooltip";
import { afterEach, describe, expect, it, vi } from "vitest";
import type { WorkflowStep } from "@/lib/types/http";
import { workflowId } from "@/lib/types/ids";
import { StepConfigPanel } from "./workflow-pipeline-editor-panels";

vi.mock("@/hooks/domains/settings/use-healthy-agent-profiles", () => ({
  useHealthyAgentProfiles: () => [
    { id: "a", label: "Codex • Fast", agent_name: "codex" },
    { id: "b", label: "Claude • Review", agent_name: "claude" },
  ],
}));
vi.mock("@/hooks/domains/settings/use-available-agents", () => ({
  useAvailableAgents: () => ({
    items: [
      {
        name: "claude",
        model_config: {
          available_models: [{ id: "opus", name: "Opus 5" }],
          config_options: [
            {
              type: "select",
              id: "effort",
              name: "Effort",
              options: [{ value: "h", name: "High" }],
            },
          ],
        },
      },
    ],
  }),
}));
vi.mock("@/components/agent-logo", () => ({ AgentLogo: () => null }));
vi.mock("./workflow-step-prompt-section", () => ({ StepPromptSection: () => null }));
vi.mock("./workflow-step-agent-profile-selector", () => ({
  WorkflowStepAgentProfileSelector: () => null,
}));
vi.mock("./workflow-session-config-editor", () => ({
  SessionConfigEditor: () => null,
  SessionConfigToggle: () => null,
}));

afterEach(cleanup);

function step(overrides: Partial<WorkflowStep> = {}): WorkflowStep {
  return {
    id: "review",
    workflow_id: workflowId("workflow"),
    name: "Review",
    position: 1,
    color: "bg-yellow-500",
    events: {},
    created_at: "",
    updated_at: "",
    ...overrides,
  };
}

function renderPanel(current: WorkflowStep, others: WorkflowStep[] = []) {
  render(
    <TooltipProvider>
      <StepConfigPanel
        step={current}
        steps={[...others, current, step({ id: "done", name: "Done", position: 9 })]}
        onUpdate={vi.fn()}
        onRemove={vi.fn()}
      />
    </TooltipProvider>,
  );
  return within(screen.getByTestId("workflow-step-settings"));
}

const chips = () => screen.queryAllByTestId("step-setting-chip").map((chip) => chip.textContent);

describe("step settings summary", () => {
  it("says that a step without customized settings uses defaults", () => {
    const settings = renderPanel(step({ show_in_command_panel: true }));
    expect(settings.getByText("All defaults")).toBeTruthy();
    expect(chips()).toEqual([]);
    expect(screen.queryByTestId("session-override-summary")).toBeNull();
  });

  it("lists every customized setting while the settings are collapsed", () => {
    renderPanel(
      step({
        wip_limit: 3,
        pull_from_step_id: "backlog",
        is_start_step: true,
        allow_manual_move: false,
        show_in_command_panel: false,
        auto_archive_after_hours: 24,
        stage_type: "hold",
        cancel_triggers_turn_complete: true,
        events: {
          on_enter: [{ type: "enable_plan_mode" }, { type: "reset_agent_context" }],
          on_turn_complete: [{ type: "move_to_next" }],
          on_exit: [{ type: "disable_plan_mode" }],
        },
      }),
      [step({ id: "backlog", name: "Backlog", position: 0 })],
    );
    expect(chips()).toEqual([
      "Plan mode",
      "Reset agent context",
      "Continues after cancel",
      "Leaves plan mode",
      "Limit 3 tasks",
      "Pulls from Backlog",
      "Start step",
      "No manual moves",
      "Hidden from command panel",
      "Archive after 24 hours",
      "Hold step",
    ]);
  });

  it("omits settings that the panel does not show for this step", () => {
    renderPanel(step({ complete_task_on_enter: true, cancel_triggers_turn_complete: true }));
    expect(chips()).toEqual([]);
  });

  it("opens and focuses the group that owns a selected setting", () => {
    const settings = renderPanel(step({ wip_limit: 3 }));
    fireEvent.click(screen.getByTestId("step-setting-chip"));
    const group = settings.getByRole("button", { name: /Capacity & queue/ });
    expect(group.getAttribute("aria-expanded")).toBe("true");
    expect(group.textContent).toContain("Limit 3 tasks");
    expect(document.activeElement).toBe(group);
    expect(settings.getByRole("button", { name: /Board & access/ }).textContent).toContain(
      "Default",
    );
  });
});

it("shows agent overrides beside the agent choice and opens their editor", () => {
  const settings = renderPanel(
    step({
      events: {
        on_enter: [
          {
            type: "configure_session",
            config: {
              rules: [
                {
                  agent_name: "claude",
                  operation: "set",
                  model: "opus",
                  config_options: { effort: "h" },
                },
                { agent_name: "codex", operation: "restore_original" },
                { agent_name: "gone", operation: "set", model: "old-model" },
              ],
            },
          },
        ],
      },
    }),
  );
  const summary = screen.getByTestId("session-override-summary");
  expect(summary.textContent).toContain("ClaudeOpus 5 / High");
  expect(summary.textContent).toContain("CodexRestores original settings");
  expect(summary.textContent).toContain("goneold-model");
  expect(chips()).toEqual(["3 agent overrides"]);
  expect(screen.getByTestId("agent-rules-off").textContent).toContain("agent overrides");

  fireEvent.click(summary);
  const group = settings.getByRole("button", { name: /Agent & conversation/ });
  expect(group.getAttribute("aria-expanded")).toBe("true");
  expect(document.activeElement).toBe(group);
});
