import { test } from "../../fixtures/test-base";
import { exerciseSSHWorkspaces } from "../../helpers/ssh-workspaces";

// @covers AC-EXECUTORS-SSH-WORKSPACES-001.1 through 001.8
test("SSH workspace scans distinguish initial, partial, failed and empty results", async ({
  testPage,
}) => {
  await testPage.setViewportSize({ width: 1440, height: 900 });
  await exerciseSSHWorkspaces(testPage, false);
});
