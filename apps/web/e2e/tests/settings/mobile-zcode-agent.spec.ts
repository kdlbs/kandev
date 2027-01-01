import { test } from "../../fixtures/test-base";
import { exerciseZCodeProfile } from "./zcode-agent-helpers";

// @covers AC-AGENTS-ZCODE-001.2 AC-AGENTS-ZCODE-002.1 AC-AGENTS-ZCODE-002.2 AC-AGENTS-ZCODE-002.3 AC-AGENTS-ZCODE-002.4
test("ZCode preserves the GLM-5.3 provider across profile and task launches", async ({
  apiClient,
  backend,
  seedData,
  testPage,
}, info) => {
  test.setTimeout(150_000);
  await exerciseZCodeProfile({ api: apiClient, backend, seed: seedData, page: testPage, info });
});
