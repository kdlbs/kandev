import { cleanup, render, screen } from "@testing-library/react";
import { afterEach, expect, it, vi } from "vitest";
import type { WorkflowStep } from "@/lib/types/http";
import { WorkflowStepCards } from "./workflow-step-cards";

vi.mock("@/hooks/domains/settings/use-healthy-agent-profiles", () => ({
  useHealthyAgentProfiles: () => [{ id: "b", label: "Claude • Review", agent_name: "claude" }],
}));

afterEach(cleanup);

const auto = { type: "auto_start_agent" as const };
const STEPS = [
  { id: "backlog", name: "Backlog", events: { on_turn_start: [{ type: "move_to_next" }] } },
  {
    id: "work",
    name: "Work",
    is_start_step: true,
    wip_limit: 3,
    events: {
      on_enter: [
        auto,
        {
          type: "select_agent_profile",
          config: { rules: [{ initial_agent_name: "codex", agent_profile_id: "b" }] },
        },
      ],
      on_turn_complete: [{ type: "move_to_next" }],
    },
  },
  {
    id: "review",
    name: "Review",
    agent_profile_id: "b",
    events: {
      on_enter: [auto],
      on_turn_start: [{ type: "move_to_step", config: { step_id: "work" } }],
    },
  },
  { id: "fix", name: "Fix", session_target: { kind: "step", step_id: "work" } },
  { id: "done", name: "Done", complete_task_on_enter: true },
].map((step, position) => ({ color: "bg-blue-500", position, ...step })) as WorkflowStep[];

function renderCards(stacked: boolean) {
  render(
    <WorkflowStepCards
      steps={STEPS}
      savedStepsById={new Map()}
      affectedStepIds={new Set()}
      selectedStepId="review"
      onSelectStep={vi.fn()}
      onRemoveStep={vi.fn()}
      onAddStep={vi.fn()}
      readOnly={false}
      stacked={stacked}
    />,
  );
  return {
    cards: screen.getAllByTestId("workflow-step-card-select").map((card) => card.textContent),
    connectors: screen.getAllByTestId("workflow-step-connector").map((item) => item.textContent),
  };
}

it("describes each step's agent and settings without opening it", () => {
  const { cards, connectors } = renderCards(false);
  expect(cards).toEqual([
    "BacklogNo agent",
    "WorkStartDefault agent, automatic1 agent rule, limit 3",
    "ReviewClaude • ReviewAutomatic",
    "FixContinues Work",
    "DoneNo agentCompletes the task",
  ]);
  expect(connectors).toEqual(["message sent", "turn ends", "manual", "manual"]);
  expect(screen.getByTestId("workflow-step-flow-label").textContent).toBe(
    "Review to Work: message sent",
  );
});

it("writes the other moves on stacked cards instead of drawing them", () => {
  const { cards } = renderCards(true);
  expect(cards[2]).toBe("ReviewClaude • ReviewAutomaticmessage sent: Work");
  expect(screen.queryByTestId("workflow-step-flow-lanes")).toBeNull();
});
