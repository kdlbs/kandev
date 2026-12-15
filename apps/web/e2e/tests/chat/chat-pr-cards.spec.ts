import { test } from "../../fixtures/test-base";
import { verifyChatPrCards } from "./chat-pr-cards-helpers";

test.describe("Chat PR cards", () => {
  // @covers AC-INTEGRATIONS-CHAT-PR-001.1
  // @covers AC-INTEGRATIONS-CHAT-PR-001.2
  // @covers AC-INTEGRATIONS-CHAT-PR-001.3
  // @covers AC-INTEGRATIONS-CHAT-PR-001.4
  // @covers AC-INTEGRATIONS-CHAT-PR-001.5
  test("renders live and replayed PR cards with provider metadata", async ({
    testPage,
    apiClient,
    seedData,
    prCapture,
  }) => {
    test.setTimeout(120_000);
    await verifyChatPrCards({
      page: testPage,
      apiClient,
      seedData,
      mobile: false,
      prCapture,
    });
  });
});
