import { test } from "../../fixtures/test-base";
import { checkCodexRichOutput } from "./codex-rich-output-helpers";

test("shows update-first Codex MCP image output live and after reload", async ({
  testPage,
  backend,
  apiClient,
  seedData,
  prCapture,
}, testInfo) => {
  await checkCodexRichOutput({
    page: testPage,
    backend,
    apiClient,
    seedData,
    capture: async (state) => {
      await testPage.screenshot({ path: testInfo.outputPath(`codex-${state}.png`) });
      await prCapture.screenshot(`task-${state}`, {
        caption:
          "Task chat renders one durable rich output card with its adjacent message content.",
      });
    },
  });
});

test("ordered publication without a tool echo", async ({
  testPage,
  backend,
  apiClient,
  seedData,
}, testInfo) => {
  await checkCodexRichOutput({
    page: testPage,
    backend,
    apiClient,
    seedData,
    capture: async (state) => {
      await testPage.screenshot({ path: testInfo.outputPath(state + ".png") });
    },
    noEcho: true,
  });
});
