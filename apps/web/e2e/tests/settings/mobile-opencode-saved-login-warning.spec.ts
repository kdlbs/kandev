import { test } from "../../fixtures/test-base";
import {
  createOpenCodeSavedLoginFixture,
  exerciseOpenCodeSavedLoginWarning,
  installOpenCodeSavedLoginProbe,
} from "./opencode-saved-login-warning-helpers";

test.describe("OpenCode saved-login warning on phone", () => {
  test("keeps the warning readable and hidden for stale settings without overflow", async ({
    testPage,
    apiClient,
    prCapture,
  }) => {
    const fixture = await createOpenCodeSavedLoginFixture(apiClient);
    try {
      await installOpenCodeSavedLoginProbe(testPage, fixture.agentName);
      await exerciseOpenCodeSavedLoginWarning(testPage, fixture, true, prCapture);
    } finally {
      await apiClient.deleteAgentProfile(fixture.profileId, true);
    }
  });
});
