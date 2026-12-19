import { describe, expect, it } from "vitest";
import { renderToStaticMarkup } from "react-dom/server";
import { CreateTaskRenderer } from "./task-renderers";

function renderCreateTask(result: unknown) {
  return renderToStaticMarkup(
    <CreateTaskRenderer args={{ title: "Fix login" }} result={result} status="complete" />,
  );
}

describe("create task launch summary", () => {
  it("shows the effective agent and inherited environment in the always-visible summary", () => {
    const markup = renderCreateTask({
      id: "task-1",
      launch: {
        agent_profile_name: "Copilot",
        executor_name: "Docker",
        executor_profile_name: "default",
        inherited: true,
        deferred: false,
      },
    });

    expect(markup).toContain("Copilot");
    expect(markup).toContain("Runs on Docker · default");
    expect(markup).toContain("inherited from the creating session");
  });

  it("shows workflow-overridden profile names and queued launch state", () => {
    const markup = renderCreateTask({
      id: "task-2",
      launch: {
        agent_profile_name: "Workflow agent",
        executor_name: "K8s",
        executor_profile_name: "Dev",
        inherited: false,
        deferred: true,
      },
    });

    expect(markup).toContain("Workflow agent");
    expect(markup).toContain("Will run on K8s · Dev");
  });

  it("keeps the existing result when no launch was requested", () => {
    const markup = renderCreateTask({ id: "task-3" });

    expect(markup).toContain("task-3");
    expect(markup).not.toContain("Runs on");
    expect(markup).not.toContain("Will run on");
  });
});
