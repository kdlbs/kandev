import { beforeEach, describe, expect, it, vi } from "vitest";
import { fetchJson } from "../client";
import {
  getWorkflowCompletion,
  retryWorkflowCompletion,
  selectWorkflowCompletionLink,
} from "./workflow-completion-api";

vi.mock("../client", () => ({ fetchJson: vi.fn() }));

const fetchJsonMock = vi.mocked(fetchJson);

beforeEach(() => {
  fetchJsonMock.mockReset();
});

describe("workflow completion recovery API", () => {
  it("loads the task recovery snapshot", async () => {
    const snapshot = {
      summary: { kind: "condition", state: "blocked", version: "v4" },
      version: "v4",
      actions: ["retry"],
      links: [],
    };
    fetchJsonMock.mockResolvedValue(snapshot);

    await expect(getWorkflowCompletion("task/42")).resolves.toEqual(snapshot);
    expect(fetchJsonMock).toHaveBeenCalledWith(
      "/api/v1/tasks/task%2F42/workflow-completion",
      undefined,
    );
  });

  it("sends a versioned retry intent with its operation ID", async () => {
    fetchJsonMock.mockResolvedValue({ operation_id: "operation-1", version: "v5" });

    await retryWorkflowCompletion("task-1", { version: "v4", operationId: "operation-1" });

    expect(fetchJsonMock).toHaveBeenCalledWith("/api/v1/tasks/task-1/workflow-completion/retry", {
      init: {
        method: "POST",
        body: JSON.stringify({ version: "v4", operation_id: "operation-1" }),
      },
    });
  });

  it("sends the selected opaque link ID and never a URL", async () => {
    fetchJsonMock.mockResolvedValue({ operation_id: "operation-2", version: "v5" });

    await selectWorkflowCompletionLink("task-1", {
      version: "v4",
      linkId: "link-opaque-1",
      operationId: "operation-2",
    });

    expect(fetchJsonMock).toHaveBeenCalledWith(
      "/api/v1/tasks/task-1/workflow-completion/selection",
      {
        init: {
          method: "POST",
          body: JSON.stringify({
            version: "v4",
            operation_id: "operation-2",
            link_id: "link-opaque-1",
          }),
        },
      },
    );
  });
});
