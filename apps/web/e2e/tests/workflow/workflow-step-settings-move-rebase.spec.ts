import { expect, test } from "../../fixtures/test-base";
import {
  seedMoveOverrideFixture,
  waitForMoveRequest,
} from "./workflow-step-move-overrides-helpers";
import {
  chooseMoveModel,
  chooseMoveProfile,
  expandStepSettings,
  MOVE_MODEL_ID,
} from "./workflow-step-settings-move-helpers";

const SMART_PROFILE_NAME = "Move Smart QA";

/** @covers AC-TASKS-WORKFLOW-MOVE-STEP-OVERRIDES-006.4 */
test("drops a drafted model once a chosen profile already uses it", async ({
  testPage,
  apiClient,
  seedData,
}) => {
  const { agents } = await apiClient.listAgents();
  const agent = agents.find((candidate) =>
    candidate.profiles?.some((profile) => profile.id === seedData.agentProfileId),
  );
  if (!agent) throw new Error("seeded agent profile has no owning agent");
  const smartProfile = await apiClient.createAgentProfile(agent.id, SMART_PROFILE_NAME, {
    model: MOVE_MODEL_ID,
  });
  try {
    const fixture = await seedMoveOverrideFixture(testPage, apiClient, seedData, "Desktop Rebase");
    await testPage.getByTestId("proceed-next-step").hover();
    await expect(testPage.getByTestId("proceed-next-step-options")).toBeVisible();
    await expandStepSettings(testPage);
    const header = testPage.getByTestId("workflow-move-step-settings-toggle");

    await chooseMoveModel(testPage, /Mock Smart/);
    await expect(header).toContainText("1 changed");

    await chooseMoveProfile(testPage, SMART_PROFILE_NAME);
    await expect(header).toContainText("1 changed");
    await expect(testPage.getByTestId("workflow-move-model-reset")).toBeHidden();

    await testPage.getByTestId("workflow-move-agent-profile-reset").click();
    await expect(header).not.toContainText("changed");

    await chooseMoveProfile(testPage, SMART_PROFILE_NAME);
    const moveRequest = waitForMoveRequest(testPage, fixture.taskId);
    await testPage.getByTestId("workflow-move-submit").click();
    const payload = (await moveRequest).postDataJSON() as { entry_options?: unknown };
    expect(payload.entry_options).toEqual({ agent_profile_id: smartProfile.id });
  } finally {
    await apiClient.deleteAgentProfile(smartProfile.id, true).catch(() => undefined);
  }
});
