import { test } from "../../fixtures/test-base";
import { useRegularMode } from "../../helpers/regular-mode";
import {
  COMPOSITION_CASES,
  verifyResponsiveTaskCreateLayout,
  verifyTaskCreateComposition,
} from "./task-create-composition-helpers";

useRegularMode();

// @covers AC-UI-KEYBOARD-SHORTCUT-COMPOSITION-001.2, .4
for (const signal of COMPOSITION_CASES) {
  test(`Create Task ignores synthetic ${signal.name} and accepts an ordinary chord`, async ({
    testPage,
    apiClient,
    seedData,
    prCapture,
  }) => {
    await verifyTaskCreateComposition({
      page: testPage,
      api: apiClient,
      workspaceId: seedData.workspaceId,
      capture: prCapture,
      signal,
    });
  });
}

// @covers AC-UI-MOBILE-TASK-LAYOUT-001.4
test("Create Task retains its draft and responsive actions across phone and desktop widths", async ({
  testPage,
  apiClient,
  seedData,
  prCapture,
}) => {
  test.setTimeout(120_000);
  await verifyResponsiveTaskCreateLayout({
    page: testPage,
    api: apiClient,
    workspaceId: seedData.workspaceId,
    capture: prCapture,
    testInfo: test.info(),
  });
});
