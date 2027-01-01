import type { ApiClient } from "../../helpers/api-client";
import type { SeedData } from "../../fixtures/test-base";
import {
  refreshAndWaitForInboxPRAttention,
  seedInboxPRAttention,
} from "../../helpers/inbox-pr-attention";

export async function seedFixableInboxPRAttention(apiClient: ApiClient, seedData: SeedData) {
  const task = await seedInboxPRAttention(apiClient, seedData, {
    prOverrides: {
      21: { base_sha: "base-21", mergeable_state: "dirty", requested_reviewers: [] },
      22: { requested_reviewers: [] },
    },
    beforeRefresh: async ({ api, owner, repo }) => {
      await api.mockGitHubSeedPRFeedback({
        owner,
        repo,
        pr_number: 22,
        checks: [{ name: "ci", status: "completed", conclusion: "failure" }],
      });
    },
  });
  if (!task.session_id) throw new Error("PR fixture is missing its current task session");
  const attention = await refreshAndWaitForInboxPRAttention(
    apiClient,
    seedData.workspaceId,
    (page) => {
      const current = page.tasks.find((row) => row.task_id === task.id);
      return Boolean(
        current?.prs.some(
          (pr) =>
            pr.number === 21 &&
            pr.reasons.some((reason) => reason.kind === "merge_conflict" && reason.stale !== true),
        ) &&
        current.prs.some(
          (pr) =>
            pr.number === 22 &&
            pr.reasons.some((reason) => reason.kind === "checks_failed" && reason.stale !== true),
        ),
      );
    },
    "fixable PR fixture should expose a fresh conflict and failed checks",
  );
  return { task, attention };
}
