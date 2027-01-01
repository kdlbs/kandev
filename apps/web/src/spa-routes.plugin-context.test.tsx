import { act, cleanup, fireEvent, render, screen, waitFor } from "@testing-library/react";
import { afterEach, describe, expect, it, vi } from "vitest";
import { StateProvider, useAppStoreApi } from "@/components/state-provider";
import { buildPluginContextApi } from "@/lib/plugins/plugin-context-api";
import { pluginRegistry } from "@/lib/plugins/registry";
import { defaultFeatureFlags } from "@/lib/state/slices/features/types";
import { workflowId } from "@/lib/types/ids";
import { registerWorkflowsHandlers } from "@/lib/ws/handlers/workflows";
import { SpaRoutes } from "./spa-routes";

const reads = vi.hoisted(() => ({ steps: vi.fn(), workflows: vi.fn(), repositories: vi.fn() }));
vi.mock("@/hooks/journey-metadata-resources", async (original) => ({
  ...(await original<typeof import("@/hooks/journey-metadata-resources")>()),
  readJourneyWorkspaceWorkflowSteps: reads.steps,
  readJourneyWorkflows: reads.workflows,
  readJourneyRepositoryInventory: reads.repositories,
}));
vi.mock("./task-detail-route", () => ({ TaskDetailRoute: () => <div>Task detail</div> }));

const workspaceId = "shared";
const workflow = { id: workflowId("workflow"), workspace_id: workspaceId, name: "Team" };
const step = { id: "inbox", workflow_id: workflow.id, name: "Inbox", position: 0 };
const updated = { ...step, name: "Incoming", state: "review", color: "blue" };
const timestamp = "2026-01-01T00:00:00Z";
const path = "/plugins/draft";
const plugin = "draft-test";

function mount(url: string, kanban: boolean, bootSteps: boolean) {
  let store!: ReturnType<typeof useAppStoreApi>;
  function CaptureStore() {
    store = useAppStoreApi();
    return null;
  }
  window.history.pushState({}, "", url);
  reads.workflows.mockResolvedValue({ workflows: [workflow] });
  reads.repositories.mockResolvedValue(undefined);
  reads.steps.mockResolvedValue({ steps: [updated] });
  render(
    <StateProvider
      initialState={{
        features: { ...defaultFeatureFlags, workbench: true },
        workspaces: {
          activeId: workspaceId,
          items: [
            {
              id: workspaceId,
              name: "Shared",
              owner_id: "owner",
              created_at: timestamp,
              updated_at: timestamp,
              app_preferences: { enabled: { kanban } },
            },
          ],
        },
        workflows: {
          activeId: workflow.id,
          items: [{ ...workflow, workspaceId }],
          creationSteps: bootSteps ? { workspaceId, items: [step] } : undefined,
        },
      }}
    >
      <CaptureStore />
      <SpaRoutes />
    </StateProvider>,
  );
  const handlers = registerWorkflowsHandlers(store);
  const api = buildPluginContextApi(store);
  return {
    context: () => api.getTaskCreationContext(workspaceId),
    edit: () =>
      act(() => {
        handlers["workflow.step.updated"]?.({
          id: "message",
          type: "notification",
          action: "workflow.step.updated",
          timestamp,
          payload: { step: updated },
        });
      }),
  };
}

afterEach(() => {
  cleanup();
  pluginRegistry.unregisterPlugin(plugin);
  window.history.pushState({}, "", "/");
  vi.clearAllMocks();
});

describe("workspace plugin metadata", () => {
  it("keeps a filled form mounted when the workflow socket handler invalidates steps", async () => {
    pluginRegistry.forPlugin(plugin).registerRoute(path, () => <input aria-label="Draft" />);
    const { context, edit } = mount(path, false, true);
    const input = screen.getByLabelText("Draft");
    fireEvent.change(input, { target: { value: "Pending" } });
    expect(context()?.steps[0].title).toBe("Inbox");
    edit();
    expect(context()?.steps[0].title).toBe("Inbox");
    await waitFor(() => expect(context()?.steps[0].title).toBe("Incoming"));
    expect(screen.getByDisplayValue("Pending")).toBe(input);
  });

  it("fills task slot context on direct entry and refreshes it after a step event", async () => {
    const { context, edit } = mount("/t/task-1", false, false);
    expect(screen.getByText("Task detail")).toBeTruthy();
    await waitFor(() => expect(context()?.defaultStepId).toBe(step.id));
    reads.steps.mockResolvedValue({ steps: [{ ...updated, name: "Edited again" }] });
    edit();
    await waitFor(() => expect(context()?.steps[0].title).toBe("Edited again"));
  });

  it("retries a failed refresh on the next edit", async () => {
    const { context, edit } = mount("/t/task-1", false, true);
    reads.steps.mockRejectedValueOnce(new Error("offline"));
    await act(async () => {
      edit();
    });
    edit();
    await waitFor(() => expect(context()?.steps[0].title).toBe("Incoming"));
    expect(reads.steps).toHaveBeenCalledTimes(2);
  });

  it("ignores an older response when another edit arrives in flight", async () => {
    const { context, edit } = mount("/t/task-1", false, true);
    let resolve!: (value: { steps: (typeof step)[] }) => void;
    reads.steps.mockReturnValueOnce(
      new Promise((done) => {
        resolve = done;
      }),
    );
    edit();
    edit();
    await act(async () => {
      resolve({ steps: [{ ...step, name: "Stale" }] });
    });
    await waitFor(() => expect(context()?.steps[0].title).toBe("Incoming"));
    expect(reads.steps).toHaveBeenCalledTimes(2);
  });

  it("adds no shell metadata requests when Kanban is enabled", () => {
    const { edit } = mount("/t/task-1", true, true);
    edit();
    for (const read of Object.values(reads)) expect(read).not.toHaveBeenCalled();
  });
});
