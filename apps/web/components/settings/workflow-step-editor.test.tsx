import { cleanup, fireEvent, render, screen } from "@testing-library/react";
import { afterEach, describe, expect, it, vi } from "vitest";
import type { WorkflowStep } from "@/lib/types/http";
import { workflowId } from "@/lib/types/ids";
import { WorkflowStepRulesEditor } from "./workflow-step-rules-editor";

vi.mock("react-i18next", () => ({
  useTranslation: () => ({
    t: (key: string, values?: Record<string, unknown>) => {
      const labels: Record<string, string> = {
        "workflows:stepRuleStart": "Start",
        "workflows:stepRuleStartMode": "Start mode",
        "workflows:stepRuleAutomatic": "automatically",
        "workflows:stepRuleManual": "manually",
        "workflows:stepRuleMoveWhen": "Move when",
        "workflows:stepRuleWhen": "When",
        "workflows:stepRuleMoveTo": "move to",
        "workflows:stepRuleConditionLabel": `Completion condition: ${values?.condition ?? ""}`,
        "workflows:stepRuleTurnEnds": "the turn ends",
        "workflows:stepRuleAgentSignals": "the agent signals completion",
        "workflows:stepRuleOpenPR": "an open PR exists",
        "workflows:stepRuleDraftPR": "a draft PR exists",
        "workflows:stepRuleReadyPR": "a PR is ready for review",
        "workflows:stepRuleReadyCI": "a PR is ready and checks pass",
        "workflows:stepRuleCustom": "Custom conditions…",
        "workflows:stepRuleCustomTitle": "Custom conditions",
        "workflows:stepRulePRState": "PR state",
        "workflows:stepRulePolicyOpen": "PR is open",
        "workflows:stepRulePolicyDraft": "PR is a draft",
        "workflows:stepRulePolicyReady": "PR is ready for review",
        "workflows:stepRuleAlsoRequire": "Also require",
        "workflows:stepRuleChecksPass": "required checks pass",
        "workflows:stepRuleThreadsResolved": "review threads are resolved",
        "workflows:stepRuleHumanApproval": "human approval is recorded",
        "workflows:stepRuleBack": "Back",
        "workflows:stepRuleDone": "Done",
        "workflows:stepRuleReset": "Reset",
        "workflows:stepRuleMenuTitle": "Completion rule",
        "workflows:stepRuleAnd": "and",
        "workflows:stepRuleNextStep": "next step",
        "workflows:doNothingWaitForUser": "wait for the user",
        "workflows:stepRulePrimaryDestination": "Turn-complete destination",
        "workflows:stepRuleConflictPRMove": "These rules conflict. PR checks need an open PR.",
        "workflows:stepRuleUnsaved": "Unsaved",
      };
      return labels[key] ?? key;
    },
  }),
}));

vi.mock("@/hooks/use-responsive-breakpoint", () => ({
  useResponsiveBreakpoint: () => ({ isMobile: false, isFinePointer: true }),
}));

afterEach(cleanup);

function makeStep(overrides: Partial<WorkflowStep> = {}): WorkflowStep {
  return {
    id: "step-working",
    workflow_id: workflowId("workflow-1"),
    name: "Working",
    position: 0,
    color: "bg-blue-500",
    events: { on_turn_complete: [{ type: "move_to_next" }] },
    created_at: "",
    updated_at: "",
    ...overrides,
  };
}

function renderRules(step: WorkflowStep, onUpdate = vi.fn()) {
  render(
    <WorkflowStepRulesEditor
      step={step}
      steps={[step, { ...step, id: "step-review", name: "Review", position: step.position + 1 }]}
      onUpdate={onUpdate}
      readOnly={false}
      isFinalStep={false}
    />,
  );
  return onUpdate;
}

describe("WorkflowStepRulesEditor", () => {
  it("does not write while opening the condition menu and preserves signal timing for presets", () => {
    const onUpdate = renderRules(makeStep({ auto_advance_requires_signal: true }));

    fireEvent.click(screen.getByTestId("workflow-step-completion-condition"));
    expect(onUpdate).not.toHaveBeenCalled();
    fireEvent.click(screen.getByRole("menuitemradio", { name: "a PR is ready and checks pass" }));

    expect(onUpdate).toHaveBeenCalledWith({
      completion_conditions: {
        version: 1,
        state: "ready",
        required_ci: true,
        resolved_threads: false,
        human_approval: false,
      },
    });
  });

  it("keeps custom conditions unchanged until a field is edited or reset", () => {
    const onUpdate = renderRules(makeStep({ auto_advance_requires_signal: true }));

    fireEvent.click(screen.getByTestId("workflow-step-completion-condition"));
    fireEvent.click(screen.getByRole("menuitem", { name: /Custom conditions/ }));
    expect(onUpdate).not.toHaveBeenCalled();
    fireEvent.click(screen.getByRole("button", { name: "Back" }));
    expect(onUpdate).not.toHaveBeenCalled();

    fireEvent.click(screen.getByRole("menuitem", { name: /Custom conditions/ }));
    fireEvent.click(screen.getByRole("checkbox", { name: "required checks pass" }));
    expect(onUpdate).toHaveBeenCalledWith({
      completion_conditions: {
        version: 1,
        state: "open",
        required_ci: true,
        resolved_threads: false,
        human_approval: false,
      },
    });
    fireEvent.click(screen.getByRole("button", { name: "Reset" }));

    expect(onUpdate).toHaveBeenLastCalledWith({ completion_conditions: null });
    expect(onUpdate).toHaveBeenCalledTimes(2);
  });

  it("changes signal timing inside a custom PR rule without dropping checks", () => {
    const policy = {
      version: 1 as const,
      state: "ready" as const,
      required_ci: true,
      resolved_threads: true,
      human_approval: false,
    };
    const onUpdate = renderRules(
      makeStep({ completion_conditions: policy, auto_advance_requires_signal: true }),
    );
    fireEvent.click(screen.getByTestId("workflow-step-completion-condition"));
    fireEvent.click(screen.getByRole("menuitem", { name: /Custom conditions/ }));
    fireEvent.click(
      screen.getByRole("checkbox", { name: "workflows:waitForAgentCompletionSignal" }),
    );
    expect(onUpdate).toHaveBeenCalledWith({
      completion_conditions: policy,
      auto_advance_requires_signal: false,
    });
  });

  it("keeps an incompatible PR-close move visible with a repair message", () => {
    renderRules(
      makeStep({
        completion_conditions: {
          version: 1,
          state: "ready",
          required_ci: true,
          resolved_threads: false,
          human_approval: false,
        },
        events: {
          on_turn_complete: [{ type: "move_to_next" }],
          on_pr_closed: [{ type: "move_to_previous" }],
        },
      }),
    );

    expect(screen.getByTestId("workflow-step-rule-conflict").textContent).toContain(
      "These rules conflict. PR checks need an open PR.",
    );
    expect(screen.getByText("Unsaved")).toBeTruthy();
  });
});
