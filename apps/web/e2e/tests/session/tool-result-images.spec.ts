import { test } from "../../fixtures/test-base";
import { checkToolImageBatch, checkToolImages } from "./tool-result-images.helpers";

test("tool images survive live delivery, replay and reload", async ({
  testPage,
  apiClient,
  seedData,
  prCapture,
}, info) => {
  await checkToolImages(testPage, apiClient, seedData, info, prCapture);
});

test("tool image batch shares strips across live delivery and reload", async ({
  testPage,
  apiClient,
  seedData,
  prCapture,
}, info) => {
  await checkToolImageBatch(testPage, apiClient, seedData, info, prCapture);
});

test("tool images from an ACP v2 agent survive live delivery and reload", async ({
  backend,
  testPage,
  apiClient,
  seedData,
  prCapture,
}, info) => {
  const release = await backend.useEnv({ E2E_MOCK_AGENT_ACP_V2: "true" });
  try {
    await checkToolImages(testPage, apiClient, seedData, info, prCapture);
  } finally {
    await release();
  }
});
