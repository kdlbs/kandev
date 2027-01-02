import { test } from "../../fixtures/test-base";
import { exerciseRetainedAnswer } from "./clarification-retained-answer-helpers";

test("keeps a started clarification answer across a newer turn", async ({
  testPage,
  apiClient,
  seedData,
  prCapture,
}) => {
  test.setTimeout(90_000);
  await exerciseRetainedAnswer(testPage, apiClient, seedData, prCapture, false);
});
