import { test } from "../../fixtures/test-base";
import {
  createOpenCodeSavedLoginFixture,
  exerciseOpenCodeSavedLoginWarning,
  installOpenCodeSavedLoginProbe,
} from "./opencode-saved-login-warning-helpers";

test.describe("OpenCode saved-login warning on desktop", () => {
  test("shows the warning without blocking Save and hides it for stale settings", async ({
    testPage,
    apiClient,
    prCapture,
  }) => {
    const fixture = await createOpenCodeSavedLoginFixture(apiClient);
    try {
      await installOpenCodeSavedLoginProbe(testPage, fixture.agentName);
      await exerciseOpenCodeSavedLoginWarning(testPage, fixture, false, prCapture);
    } finally {
      await apiClient.deleteAgentProfile(fixture.profileId, true);
    }
  });
});
