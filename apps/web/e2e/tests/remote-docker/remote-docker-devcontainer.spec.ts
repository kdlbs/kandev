import fs from "node:fs";
import path from "node:path";
import { expect, test } from "../../fixtures/remote-docker-test-base";
import { verifyDevcontainerJourney } from "../../helpers/devcontainer-scenario";

test("builds the task container from the repository on a remote daemon", async ({
  apiClient,
  backend,
  seedData,
}) => {
  test.setTimeout(900_000);
  await verifyDevcontainerJourney({
    apiClient,
    backend,
    seedData,
    executorId: seedData.remoteDockerExecutorId,
    baseProfileId: seedData.remoteDockerExecutorProfileId,
  });

  const remoteHome = path.join(seedData.remoteHost.workDir, "remote-home");
  expect(fs.existsSync(remoteHome)).toBe(true);
  expect(fs.existsSync(path.join(remoteHome, ".kandev")), "wrote to the remote host").toBe(false);
});
