import { test } from "../../fixtures/docker-test-base";
import { verifyDevcontainerJourney } from "../../helpers/devcontainer-scenario";

test("builds the task container from the repository on the local daemon", async ({
  apiClient,
  backend,
  seedData,
}) => {
  test.setTimeout(900_000);
  const { executors } = await apiClient.listExecutors();
  await verifyDevcontainerJourney({
    apiClient,
    backend,
    seedData,
    executorId: executors.find((executor) => executor.type === "local_docker")!.id,
    baseProfileId: seedData.dockerExecutorProfileId,
  });
});
