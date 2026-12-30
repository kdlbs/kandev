import { test } from "../../fixtures/test-base";
import { expectStopRecoversAfterLateTurnEnd } from "../../helpers/stop-late-turn-end";

test.describe("Stop with a late turn end (mobile)", () => {
  test.describe.configure({ retries: 0 });

  // @covers AC-AGENTS-ACP-PROMPT-CANCELLATION-003.4
  test("the session is ready for the next prompt after the agent ends", async ({
    backend,
    testPage,
    apiClient,
    seedData,
    prCapture,
  }) => {
    test.setTimeout(180_000);
    await expectStopRecoversAfterLateTurnEnd({ backend, testPage, apiClient, seedData, prCapture });
  });
});
