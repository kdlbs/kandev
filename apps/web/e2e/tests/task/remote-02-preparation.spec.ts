import { test } from "../../fixtures/test-base";
import { useRegularMode } from "../../helpers/regular-mode";
import { remoteContinuityStartupScenario } from "../../helpers/remote-continuity";
import { remoteContinuityInitialPreparationScenario } from "./remote-02-preparation-active-scenario";
import {
  firstStartContinuityScenario,
  workflowAgentStartContinuityScenario,
} from "../workflow/workflow-agent-start-continuity";
import { remoteContinuityInterruptionScenario } from "../../helpers/remote-continuity-interruption";

useRegularMode();
test.use({ viewport: { width: 1440, height: 900 } });

test("an initial remote upload stays in preparation across a reload", async ({
  testPage,
  apiClient,
  backend,
  seedData,
  prCapture,
}, testInfo) => {
  test.setTimeout(180_000);
  await remoteContinuityInitialPreparationScenario({
    page: testPage,
    apiClient,
    backend,
    seedData,
    testInfo,
    prCapture,
  });
});

test("a new remote agent launch ignores stale recovery until attachment", async ({
  testPage,
  apiClient,
  backend,
  seedData,
  prCapture,
}, testInfo) => {
  await remoteContinuityStartupScenario({
    page: testPage,
    apiClient,
    backend,
    seedData,
    testInfo,
    prCapture,
  });
});

test("a real first launch stays in preparation through its first response", async ({
  testPage,
  apiClient,
  backend,
  seedData,
  prCapture,
}, testInfo) => {
  test.setTimeout(180_000);
  await firstStartContinuityScenario({
    page: testPage,
    apiClient,
    backend,
    seedData,
    testInfo,
    prCapture,
    expectFailure: false,
  });
});

test("a real first launch surfaces its agent initialization failure", async ({
  testPage,
  apiClient,
  backend,
  seedData,
  prCapture,
}, testInfo) => {
  test.setTimeout(180_000);
  await firstStartContinuityScenario({
    page: testPage,
    apiClient,
    backend,
    seedData,
    testInfo,
    prCapture,
    expectFailure: true,
  });
});

test.describe("controlled Sprite transport", () => {
  test.skip(
    !process.env.KANDEV_E2E_SPRITES_UPLOAD_GATE_DIR,
    "Requires the controlled upload backend overlay",
  );

  test("a first launch stays in preparation through an actual Sprite controller upload", async ({
    testPage,
    apiClient,
    backend,
    seedData,
    prCapture,
  }, testInfo) => {
    test.setTimeout(180_000);
    await firstStartContinuityScenario({
      page: testPage,
      apiClient,
      backend,
      seedData,
      testInfo,
      prCapture,
      expectFailure: false,
      controlledUploadOutcome: "success",
    });
  });

  test("a first launch surfaces its actual Sprite controller upload failure", async ({
    testPage,
    apiClient,
    backend,
    seedData,
    prCapture,
  }, testInfo) => {
    test.setTimeout(180_000);
    await firstStartContinuityScenario({
      page: testPage,
      apiClient,
      backend,
      seedData,
      testInfo,
      prCapture,
      expectFailure: false,
      controlledUploadOutcome: "failure",
    });
  });
});

test("manual workflow promotion suppresses stale recovery throughout delayed startup", async ({
  testPage,
  apiClient,
  seedData,
  prCapture,
}, testInfo) => {
  test.setTimeout(180_000);
  await workflowAgentStartContinuityScenario({
    page: testPage,
    apiClient,
    seedData,
    testInfo,
    prCapture,
    expectFailure: false,
  });
});

test("manual workflow promotion shows the real agent startup failure", async ({
  testPage,
  apiClient,
  seedData,
  prCapture,
}, testInfo) => {
  test.setTimeout(180_000);
  await workflowAgentStartContinuityScenario({
    page: testPage,
    apiClient,
    seedData,
    testInfo,
    prCapture,
    expectFailure: true,
  });
});

test("real transport loss stays visible through delayed native resume and reload", async ({
  testPage,
  apiClient,
  backend,
  seedData,
  prCapture,
}, testInfo) => {
  test.setTimeout(180_000);
  await remoteContinuityInterruptionScenario({
    page: testPage,
    apiClient,
    backend,
    seedData,
    testInfo,
    prCapture,
  });
});
