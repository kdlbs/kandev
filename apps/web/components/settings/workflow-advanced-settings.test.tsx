import { afterEach, describe, expect, it, vi } from "vitest";
import { cleanup, fireEvent, render, screen } from "@testing-library/react";
import { workflowId as toWorkflowId, type Workflow } from "@/lib/types/http";
import { WorkflowAdvancedSettings } from "./workflow-advanced-settings";

const ADVANCED_TRIGGER = "workflow-advanced-settings-trigger";
const FORK_CI_SWITCH = "workflow-auto-approve-fork-ci";

function makeWorkflow(overrides: Partial<Workflow> = {}): Workflow {
  return {
    id: "workflow-1",
    workspace_id: "workspace-1",
    name: "PR Review",
    auto_approve_fork_ci: false,
    created_at: "",
    updated_at: "",
    ...overrides,
  } as Workflow;
}

afterEach(cleanup);

describe("WorkflowAdvancedSettings", () => {
  it("starts collapsed and saves the fork CI opt-in through the workflow update", () => {
    const onUpdate = vi.fn();
    render(
      <WorkflowAdvancedSettings
        workflow={makeWorkflow()}
        savedWorkflow={makeWorkflow()}
        readOnly={false}
        onUpdate={onUpdate}
      />,
    );

    const trigger = screen.getByTestId(ADVANCED_TRIGGER);
    expect(trigger.getAttribute("aria-expanded")).toBe("false");
    expect(screen.queryByTestId(FORK_CI_SWITCH)).toBeNull();

    fireEvent.click(trigger);
    const toggle = screen.getByTestId(FORK_CI_SWITCH);
    expect(toggle.getAttribute("aria-checked")).toBe("false");
    fireEvent.click(toggle);
    expect(onUpdate).toHaveBeenCalledWith(true);
  });

  it("shows the saved policy and reflects a local edit", () => {
    render(
      <WorkflowAdvancedSettings
        workflow={makeWorkflow({ auto_approve_fork_ci: true })}
        savedWorkflow={makeWorkflow()}
        readOnly={false}
        onUpdate={vi.fn()}
      />,
    );
    fireEvent.click(screen.getByTestId(ADVANCED_TRIGGER));
    const toggle = screen.getByTestId(FORK_CI_SWITCH);
    expect(toggle.getAttribute("aria-checked")).toBe("true");
    expect(toggle.getAttribute("data-settings-dirty")).toBe("true");
  });

  it("uses a unique label for each workflow card", () => {
    const firstUpdate = vi.fn();
    const secondUpdate = vi.fn();
    render(
      <>
        <WorkflowAdvancedSettings
          workflow={makeWorkflow({ id: toWorkflowId("workflow-1") })}
          savedWorkflow={makeWorkflow({ id: toWorkflowId("workflow-1") })}
          readOnly={false}
          onUpdate={firstUpdate}
        />
        <WorkflowAdvancedSettings
          workflow={makeWorkflow({ id: toWorkflowId("workflow-2") })}
          savedWorkflow={makeWorkflow({ id: toWorkflowId("workflow-2") })}
          readOnly={false}
          onUpdate={secondUpdate}
        />
      </>,
    );

    const triggers = screen.getAllByTestId(ADVANCED_TRIGGER);
    fireEvent.click(triggers[0]);
    fireEvent.click(triggers[1]);
    const switches = screen.getAllByTestId(FORK_CI_SWITCH);
    expect(switches[0].id).not.toBe(switches[1].id);
    const secondLabel = document.querySelector<HTMLLabelElement>(`label[for="${switches[1].id}"]`);
    expect(secondLabel).not.toBeNull();
    fireEvent.click(secondLabel!);
    expect(secondUpdate).toHaveBeenCalledWith(true);
    expect(firstUpdate).not.toHaveBeenCalled();
  });

  it("keeps the policy read-only for synced workflows", () => {
    render(
      <WorkflowAdvancedSettings
        workflow={makeWorkflow({ source: "github" })}
        savedWorkflow={makeWorkflow({ source: "github" })}
        readOnly={true}
        onUpdate={vi.fn()}
      />,
    );
    fireEvent.click(screen.getByTestId(ADVANCED_TRIGGER));
    expect(screen.getByTestId(FORK_CI_SWITCH).hasAttribute("disabled")).toBe(true);
  });
});
