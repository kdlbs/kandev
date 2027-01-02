import { test } from "../../fixtures/test-base";
import { exerciseRestartedClarificationAnswers } from "./clarification-restart-answer-helpers";

test("answers an Inbox question during session recovery on phone", async ({
  testPage,
  apiClient,
  seedData,
  backend,
  prCapture,
}) => {
  test.setTimeout(180_000);
  await exerciseRestartedClarificationAnswers({
    page: testPage,
    api: apiClient,
    seed: seedData,
    backend,
    capture: prCapture,
    phone: true,
  });
});
