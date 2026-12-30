import { cleanup, fireEvent, render, screen } from "@testing-library/react";
import { afterEach, expect, it, vi } from "vitest";
import { useState } from "react";
import type { WorkflowStep } from "@/lib/types/http";
import { WorkflowStepAgentRules } from "./workflow-step-agent-rules";
vi.mock("@/hooks/domains/settings/use-healthy-agent-profiles", () => ({
  useHealthyAgentProfiles: () => [
    { id: "a", label: "Codex • Fast", agent_name: "codex" },
    { id: "b", label: "Claude • Review", agent_name: "claude" },
  ],
}));
vi.mock("@/components/agent-logo", () => ({ AgentLogo: () => null }));
afterEach(cleanup);
const ADD_RULE = "add-agent-rule";
function Editor({
  initial,
  readOnly = false,
}: {
  initial: Partial<WorkflowStep>;
  readOnly?: boolean;
}) {
  const [step, setStep] = useState(initial as WorkflowStep);
  return (
    <WorkflowStepAgentRules
      step={step}
      onUpdate={(updates) => setStep({ ...step, ...updates })}
      fallbackLabel="the default agent"
      readOnly={readOnly}
    />
  );
}
it("defaults to another family, exhausts unique choices, and frees a removed family", () => {
  render(<Editor initial={{}} />);
  const add = screen.getByTestId(ADD_RULE);
  fireEvent.click(add);
  expect(screen.getByTestId("agent-rule-profile-0").textContent).toContain("Claude");
  fireEvent.click(add);
  expect(add.hasAttribute("disabled")).toBe(true);
  fireEvent.click(screen.getAllByRole("button", { name: "Remove agent rule" })[0]);
  expect(add.hasAttribute("disabled")).toBe(false);
});
it("preserves unavailable saved choices in a synced step", () => {
  render(
    <Editor
      readOnly
      initial={{
        events: {
          on_enter: [
            {
              type: "select_agent_profile",
              config: { rules: [{ initial_agent_name: "gone", agent_profile_id: "lost" }] },
            },
          ],
        },
      }}
    />,
  );
  expect(screen.getByTestId("agent-rule-profile-0").textContent).toContain("Unavailable");
  expect(screen.getByTestId("agent-rule-family-0").textContent).toContain("gone");
  expect(screen.getByTestId(ADD_RULE).hasAttribute("disabled")).toBe(true);
});
it.each<[string, Partial<WorkflowStep>, string]>([
  ["an explicit target", { session_target: { kind: "initial" } }, "continues another session"],
  [
    "agent overrides",
    {
      events: {
        on_enter: [
          {
            type: "configure_session",
            config: { rules: [{ agent_name: "codex", operation: "keep" }] },
          },
        ],
      },
    },
    "has agent overrides",
  ],
])("explains why rules are off for %s", (_name, initial, reason) => {
  render(<Editor initial={initial} />);
  expect(screen.queryByTestId(ADD_RULE)).toBeNull();
  expect(screen.getByTestId("agent-rules-off").textContent).toContain(reason);
});

it.each([
  [true, "Tasks that start here, and any other agent: the default agent"],
  [false, "Any other agent: the default agent"],
])("names the agent that other tasks get when start step is %s", (is_start_step, note) => {
  render(<Editor initial={{ is_start_step }} />);
  expect(screen.queryByTestId("agent-rules-fallback")).toBeNull();
  fireEvent.click(screen.getByTestId(ADD_RULE));
  expect(screen.getByTestId("agent-rules-fallback").textContent).toBe(note);
});
