import { afterEach, describe, expect, it } from "vitest";
import { cleanup, render } from "@testing-library/react";
import {
  WorkflowStepMessageBadge,
  workflowMessageInfoFromMetadata,
} from "./workflow-step-message-badge";

afterEach(cleanup);

describe("WorkflowStepMessageBadge", () => {
  it.each(["bg-amber-500", "bg-violet-500"])(
    "keeps the built-in workflow color %s",
    (workflowStepColor) => {
      const { container } = render(
        <WorkflowStepMessageBadge
          workflow={{ stepName: "Review", stepColor: workflowStepColor }}
        />,
      );

      expect(container.querySelector("[data-testid='workflow-message-dot']")?.className).toContain(
        workflowStepColor,
      );
    },
  );

  it("labels a subscription wake without a workflow step", () => {
    const workflow = workflowMessageInfoFromMetadata({
      origin: "agent_subscription",
      workflow_message: true,
      workflow_step_name: "Subscription",
    });

    const { getByTestId } = render(<WorkflowStepMessageBadge workflow={workflow!} />);

    expect(getByTestId("workflow-message-badge").textContent).toBe("Subscription");
  });
});
