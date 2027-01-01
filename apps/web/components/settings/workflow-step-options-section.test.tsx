import { cleanup, fireEvent, render, screen, within } from "@testing-library/react";
import { TooltipProvider } from "@kandev/ui/tooltip";
import { useState } from "react";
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
  SessionConfigEditor: () => <div data-testid="override-editor" />,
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

const DONE = step({ id: "done", name: "Done", position: 9 });
const EARLY_STOP_OPTION = "continue-after-early-stop";

/** Renders the panel with live state and returns the latest step. */
function renderPanel(initial: Partial<WorkflowStep> = {}, others = [DONE], readOnly = false) {
  const latest = { step: step(initial) };
  function Editor() {
    const [current, setCurrent] = useState(latest.step);
    latest.step = current;
    return (
      <StepConfigPanel
        step={current}
        steps={[...others, current].sort((left, right) => left.position - right.position)}
        onUpdate={(updates) => setCurrent({ ...current, ...updates })}
        onRemove={vi.fn()}
        readOnly={readOnly}
      />
    );
  }
  render(
    <TooltipProvider>
      <Editor />
    </TooltipProvider>,
  );
  return latest;
}

const optionTitles = () =>
  within(screen.getByTestId("workflow-step-settings"))
    .queryAllByRole("listitem")
    .map((row) => row.querySelector("p")?.textContent);

function offeredOptions() {
  fireEvent.click(screen.getByTestId("workflow-step-add-option"));
  return [...document.querySelectorAll('[data-testid^="review-add-option-"]')].map((option) =>
    option.getAttribute("data-testid")?.replace("review-add-option-", ""),
  );
}

function addOption(id: string) {
  fireEvent.click(screen.getByTestId("workflow-step-add-option"));
  fireEvent.click(screen.getByTestId(`review-add-option-${id}`));
}

describe("step settings", () => {
  it("lists only the options that differ from a new step", () => {
    renderPanel({ show_in_command_panel: true });
    expect(screen.getByText("All defaults")).toBeTruthy();
    expect(optionTitles()).toEqual([]);
    cleanup();

    renderPanel({
      wip_limit: 3,
      pull_from_step_id: "done",
      allow_manual_move: false,
      show_in_command_panel: false,
      auto_archive_after_hours: 24,
      stage_type: "hold",
      auto_advance_requires_signal: true,
      early_stop: { max_continues: 3, then: "initial_agent" },
      cancel_triggers_turn_complete: true,
      events: {
        on_enter: [{ type: "enable_plan_mode" }, { type: "reset_agent_context" }],
        on_turn_complete: [{ type: "move_to_next" }],
      },
    });
    expect(screen.queryByText("All defaults")).toBeNull();
    expect(optionTitles()).toEqual([
      "Plan mode",
      "Start with a clean context",
      "Continue after an early stop",
      "Move on after I cancel a turn",
      "Block manual moves",
      "Task limit",
      "Pull tasks from",
      "Hidden from command panel",
      "Archive automatically",
      "Hold step",
    ]);
  });

  it("offers only the options that the step can use", () => {
    renderPanel();
    expect(offeredOptions()).toEqual([
      "plan-mode",
      "clean-context",
      "agent-overrides",
      "block-manual-moves",
      "task-limit",
      "pull-from",
      "hide-command-panel",
      "auto-archive",
      "hold",
    ]);
    cleanup();

    renderPanel(
      {
        agent_profile_id: "a",
        wip_limit: 1,
        auto_advance_requires_signal: true,
        events: { on_turn_complete: [{ type: "move_to_next" }] },
      },
      [],
    );
    expect(offeredOptions()).toEqual([
      "plan-mode",
      EARLY_STOP_OPTION,
      "continue-after-cancel",
      "block-manual-moves",
      "complete-task",
      "hide-command-panel",
      "auto-archive",
      "hold",
    ]);
    cleanup();

    renderPanel({
      auto_advance_requires_signal: false,
      events: { on_turn_complete: [{ type: "move_to_next" }] },
    });
    expect(offeredOptions()).not.toContain(EARLY_STOP_OPTION);
    cleanup();

    renderPanel({
      auto_advance_requires_signal: true,
      complete_task_on_enter: true,
      events: { on_turn_complete: [{ type: "move_to_next" }] },
    });
    expect(offeredOptions()).not.toContain(EARLY_STOP_OPTION);
    cleanup();

    renderPanel({
      auto_advance_requires_signal: true,
      events: {
        on_turn_complete: [{ type: "move_to_next", config: { requires_approval: true } }],
      },
    });
    expect(offeredOptions()).not.toContain(EARLY_STOP_OPTION);
  });
});

describe("changing step settings", () => {
  it("adds an option with a usable value and restores the default when removed", () => {
    const latest = renderPanel({
      stage_type: "review",
      auto_advance_requires_signal: true,
      events: { on_turn_complete: [{ type: "move_to_next" }] },
    });
    addOption(EARLY_STOP_OPTION);
    expect(latest.step.early_stop).toEqual({ max_continues: 5, then: "user" });
    addOption("task-limit");
    expect(latest.step.wip_limit).toBe(1);
    addOption("pull-from");
    expect(latest.step.pull_from_step_id).toBe("done");
    addOption("hold");
    expect(latest.step.stage_type).toBe("hold");

    fireEvent.click(screen.getByRole("button", { name: "Remove Task limit" }));
    fireEvent.click(screen.getByRole("button", { name: "Remove Pull tasks from" }));
    fireEvent.click(screen.getByRole("button", { name: "Remove Continue after an early stop" }));
    expect(latest.step.wip_limit).toBe(0);
    expect(latest.step.pull_from_step_id).toBe("");
    expect(latest.step.early_stop).toBeNull();
    expect(optionTitles()).toEqual(["Hold step"]);
  });

  it("edits the early stop limit and recipient", () => {
    const latest = renderPanel({
      auto_advance_requires_signal: true,
      events: { on_turn_complete: [{ type: "move_to_next" }] },
      early_stop: { max_continues: 5, then: "user" },
    });
    const input = screen.getByTestId("review-early-stop-max-continues-input") as HTMLInputElement;
    expect(input.value).toBe("5");
    fireEvent.change(input, { target: { value: "12" } });
    expect(latest.step.early_stop).toEqual({ max_continues: 12, then: "user" });

    fireEvent.click(screen.getByRole("combobox", { name: "Ask after the limit" }));
    fireEvent.click(screen.getByRole("option", { name: "Task's initial agent" }));
    expect(latest.step.early_stop).toEqual({ max_continues: 12, then: "initial_agent" });
  });

  it("keeps early stop continuations within the supported range", () => {
    const latest = renderPanel({
      auto_advance_requires_signal: true,
      events: { on_turn_complete: [{ type: "move_to_next" }] },
      early_stop: { max_continues: 5, then: "user" },
    });
    const input = screen.getByTestId("review-early-stop-max-continues-input") as HTMLInputElement;
    fireEvent.change(input, { target: { value: "21" } });
    expect(latest.step.early_stop).toEqual({ max_continues: 5, then: "user" });
    fireEvent.blur(input);
    expect(input.value).toBe("5");
  });

  it("keeps the limit while its field is being retyped", () => {
    const latest = renderPanel({ wip_limit: 3 });
    const input = screen.getByTestId("review-wip-limit-input") as HTMLInputElement;
    fireEvent.change(input, { target: { value: "" } });
    expect(latest.step.wip_limit).toBe(3);
    fireEvent.change(input, { target: { value: "12" } });
    expect(latest.step.wip_limit).toBe(12);
    fireEvent.change(input, { target: { value: "0" } });
    fireEvent.blur(input);
    expect(input.value).toBe("12");
  });

  it("turns plan mode on together with its exit and lets the exit be turned off", () => {
    const latest = renderPanel();
    addOption("plan-mode");
    expect(latest.step.events?.on_exit).toEqual([{ type: "disable_plan_mode" }]);
    fireEvent.click(screen.getByLabelText("Turn off when the task leaves"));
    expect(latest.step.events?.on_exit).toEqual([]);
    expect(latest.step.events?.on_enter).toEqual([{ type: "enable_plan_mode" }]);
  });

  it("does not change a read-only step", () => {
    renderPanel(
      {
        wip_limit: 2,
        auto_advance_requires_signal: true,
        events: { on_turn_complete: [{ type: "move_to_next" }] },
        early_stop: { max_continues: 2, then: "user" },
      },
      [DONE],
      true,
    );
    const disabled = (testId: string) => screen.getByTestId(testId).hasAttribute("disabled");
    expect(disabled("workflow-step-add-option")).toBe(true);
    expect(disabled("review-option-task-limit-remove")).toBe(true);
    expect(disabled("review-wip-limit-input")).toBe(true);
    expect(disabled("review-early-stop-max-continues-input")).toBe(true);
    expect(disabled("review-early-stop-recipient-select")).toBe(true);
  });
});

describe("agent overrides", () => {
  it("summarizes the overrides beside the agent choice and opens their editor", () => {
    const latest = renderPanel({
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
    });
    const summary = screen.getByTestId("session-override-summary");
    expect(summary.textContent).toContain("ClaudeOpus 5 / High");
    expect(summary.textContent).toContain("CodexRestores original settings");
    expect(summary.textContent).toContain("goneold-model");
    expect(screen.getByTestId("agent-rules-off").textContent).toContain("agent overrides");

    const editor = screen.getByTestId("override-editor").parentElement;
    expect(editor?.hidden).toBe(true);
    fireEvent.click(screen.getByTestId("session-override-edit"));
    expect(editor?.hidden).toBe(false);

    fireEvent.click(screen.getByTestId("session-override-remove"));
    expect(latest.step.events?.on_enter).toEqual([]);
    expect(screen.queryByTestId("session-override-summary")).toBeNull();
  });

  it("adds an override and opens it for editing", () => {
    const latest = renderPanel();
    addOption("agent-overrides");
    expect(latest.step.events?.on_enter?.[0]).toMatchObject({
      type: "configure_session",
      config: { rules: [{ agent_name: "codex", operation: "set" }] },
    });
    expect(screen.getByTestId("override-editor").parentElement?.hidden).toBe(false);
  });
});

describe("step header", () => {
  it("renames the step from its name and sets the start step", () => {
    const latest = renderPanel();
    fireEvent.click(screen.getByRole("button", { name: "Rename Review" }));
    expect(document.activeElement).toBe(screen.getByPlaceholderText("Step name"));
    fireEvent.click(screen.getByLabelText("Start step"));
    expect(latest.step.is_start_step).toBe(true);
  });
});

describe("moves", () => {
  it("changes a move's trigger and says when the task stays", () => {
    renderPanel({ events: { on_turn_start: [{ type: "move_to_next" }] } });
    const moves = within(screen.getByTestId("workflow-step-event-rules"));
    expect(moves.getByRole("combobox", { name: "Turn-complete destination" }).textContent).toBe(
      "stay in this step",
    );
    expect(moves.getAllByText("move to")).toHaveLength(1);
    expect(
      moves.getByRole("combobox", { name: "Trigger: a message is sent" }).textContent,
    ).toContain("a message is sent");
  });
});
