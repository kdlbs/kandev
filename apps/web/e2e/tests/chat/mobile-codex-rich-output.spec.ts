import { test } from "../../fixtures/test-base";
import { checkCodexRichOutput } from "./codex-rich-output-helpers";

test("shows update-first Codex MCP image output on phone after reload", async ({
  testPage,
  backend,
  apiClient,
  seedData,
}, testInfo) => {
  await checkCodexRichOutput(testPage, backend, apiClient, seedData, async (state) => {
    await testPage.screenshot({ path: testInfo.outputPath(`codex-${state}.png`) });
  });
});
