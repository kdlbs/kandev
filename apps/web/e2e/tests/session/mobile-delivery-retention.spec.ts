import {
  createRetentionCapacityProfile,
  assertCapacityContinuationAfterPruning,
} from "../../helpers/delivery-retention-capacity";
import { test } from "../../fixtures/test-base";
import {
  assertRetentionRecoveryControls,
  deleteRetentionTaskAfterTest,
  pruneSavedDelivery,
} from "../../helpers/delivery-retention";
import { assertNoDocumentHorizontalOverflow } from "../../helpers/layout-assertions";
import { useLegacyMockAgent } from "../../helpers/legacy-mock-agent";

useLegacyMockAgent();

test("preserves phone history and touch recovery after actual delivery cleanup", async ({
  testPage,
  apiClient,
  seedData,
  backend,
}) => {
  test.setTimeout(300_000);
  const capacity = await createRetentionCapacityProfile(apiClient, backend);
  let taskId: string | undefined;
  try {
    const { task, session, sessionId } = await pruneSavedDelivery(
      testPage,
      apiClient,
      seedData,
      backend,
      { profileId: capacity.profileId, historicalGap: true },
    );
    taskId = task.id;
    await assertCapacityContinuationAfterPruning(apiClient, backend, session, {
      taskId: task.id,
      sessionId,
      tracePath: capacity.tracePath,
    });
    await assertNoDocumentHorizontalOverflow(testPage);
    await assertRetentionRecoveryControls(testPage, apiClient, session, sessionId, {
      backend,
      touch: true,
    });
    await assertNoDocumentHorizontalOverflow(testPage);
  } finally {
    if (taskId) await deleteRetentionTaskAfterTest(apiClient, backend, taskId);
    await apiClient.deleteAgentProfile(capacity.profileId, true);
    await backend.restart();
  }
});
