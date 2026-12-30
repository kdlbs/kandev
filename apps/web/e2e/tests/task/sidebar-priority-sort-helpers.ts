import type { SeedData } from "../../fixtures/test-base";
import type { ApiClient } from "../../helpers/api-client";
import type { TaskPriority } from "../../../lib/types/http";

export type SidebarPriorityScenario = {
  conversationId: string;
  conversationText: string;
  ids: {
    firstCritical: string;
    firstMedium: string;
    firstLow: string;
    secondHigh: string;
    secondMediumA: string;
    secondMediumB: string;
  };
  allIds: string[];
};

/** Creates two step groups whose newest tasks have the lowest priorities. */
export async function seedSidebarPriorityScenario(
  api: ApiClient,
  seed: SeedData,
  token: string,
): Promise<SidebarPriorityScenario> {
  const secondStep = seed.steps.find((step) => step.id !== seed.startStepId);
  if (!secondStep) throw new Error("the seeded workflow needs a second step");
  const create = async (title: string, priority: TaskPriority, stepId: string) => {
    const task = await api.createTask(seed.workspaceId, `${token} ${title}`, {
      workflow_id: seed.workflowId,
      workflow_step_id: stepId,
      priority,
    });
    return task.id;
  };
  const firstCritical = await create("payment outage", "critical", seed.startStepId);
  const firstMedium = await create("update the guide", "medium", seed.startStepId);
  const firstLow = await create("rename a label", "low", seed.startStepId);
  const secondHigh = await create("login fix", "high", secondStep.id);
  const secondMediumB = await create("search tweak", "medium", secondStep.id);
  const secondMediumA = await create("export tweak", "medium", secondStep.id);

  const conversation = await api.createTask(seed.workspaceId, "Priority sort conversation", {
    workflow_id: seed.workflowId,
    workflow_step_id: seed.startStepId,
  });
  const { session_id: sessionId } = await api.seedTaskSession(conversation.id, {
    state: "COMPLETED",
    agentProfileId: seed.agentProfileId,
    completedAt: new Date().toISOString(),
  });
  await api.setPrimarySession(sessionId);
  const conversationText = "Priority sort keeps this conversation open";
  await api.seedSessionMessage(sessionId, { type: "message", content: conversationText });

  const ids = { firstCritical, firstMedium, firstLow, secondHigh, secondMediumA, secondMediumB };
  return {
    conversationId: conversation.id,
    conversationText,
    ids,
    allIds: Object.values(ids),
  };
}

/** Saves a grouped newest-first view. Including archived tasks forces server-side sorting. */
export async function saveSidebarNewestFirstView(
  api: ApiClient,
  seed: SeedData,
  viewId: string,
  token: string,
  source: "local" | "server",
): Promise<void> {
  const filters: Array<Record<string, unknown>> = [
    { id: "priority-token", dimension: "titleMatch", op: "matches", value: token },
  ];
  if (source === "server")
    filters.push({ id: "archived", dimension: "archived", op: "in", value: [false, true] });
  await api.saveUserSettings({
    sidebar_view_state: {
      workspace_id: seed.workspaceId,
      views: [
        {
          id: viewId,
          name: `${token} view`,
          filters,
          sort: { key: "updatedAt", direction: "desc" },
          group: "workflowStep",
          collapsed_groups: [],
        },
      ],
      active_view_id: viewId,
      draft: null,
    },
  });
}
