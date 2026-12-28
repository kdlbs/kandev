import { test } from "../../fixtures/test-base";
import { exerciseSSHWorkspaces } from "../../helpers/ssh-workspaces";

// @covers AC-EXECUTORS-SSH-WORKSPACES-001.1 through 001.8
test("phone SSH workspace scans preserve rows and fit long names", async ({ testPage }) => {
  await exerciseSSHWorkspaces(testPage, true);
});
