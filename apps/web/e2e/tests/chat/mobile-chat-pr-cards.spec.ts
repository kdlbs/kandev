import { test } from "../../fixtures/test-base";
import { verifyChatPrCards } from "./chat-pr-cards-helpers";

test.describe("Mobile chat PR cards", () => {
  // @covers AC-INTEGRATIONS-CHAT-PR-001.1
  // @covers AC-INTEGRATIONS-CHAT-PR-001.2
  // @covers AC-INTEGRATIONS-CHAT-PR-001.3
  // @covers AC-INTEGRATIONS-CHAT-PR-001.4
  // @covers AC-INTEGRATIONS-CHAT-PR-001.5
  test("renders wrapping PR cards and opens the canonical PR by touch", async ({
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
      mobile: true,
      prCapture,
    });
  });
});
