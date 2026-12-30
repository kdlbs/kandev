import { test, expect } from "../../fixtures/remote-docker-test-base";
import type { ApiClient } from "../../helpers/api-client";
import { dockerExec, dockerFileContent } from "../../helpers/docker";
import { startHTTPGitFixture } from "../../helpers/http-git-server";
import { waitForLatestSessionDone, waitForSessionDone } from "../../helpers/session";
import { KanbanPage } from "../../pages/kanban-page";
import { useRegularMode } from "../../helpers/regular-mode";

useRegularMode();

const CREATED = "rdocker-created";
const ADDED = "rdocker-added";
const PROMPT = "/e2e:simple-message";

const siblingPath = (name: string) => `/workspace/fixture-${name}-main`;

function expectBothRepositories(containerId: string, name: string): void {
  expect(dockerFileContent(containerId, "/workspace/remote-source.txt")).toBe(
    "e2e-rdocker fixture\n",
  );
  expect(dockerFileContent(containerId, `${siblingPath(name)}/remote-source.txt`)).toBe(
    `${name} fixture\n`,
  );
  const origin = dockerExec(
    containerId,
    "git",
    "-C",
    siblingPath(name),
    "config",
    "remote.origin.url",
  );
  expect(origin.stdout.trim()).toBe(`https://gitlab.com/fixture/${name}.git`);
}

async function containerOf(apiClient: ApiClient, taskId: string): Promise<string> {
  const environment = await apiClient.getTaskEnvironment(taskId);
  expect(environment?.executor_type).toBe("remote_docker");
  expect(environment?.container_id, "no container recorded for the task").toBeTruthy();
  return environment!.container_id!;
}

async function createSiblingRepository(
  apiClient: ApiClient,
  workspaceId: string,
  sibling: { checkoutPath: string },
  name: string,
): Promise<{ id: string }> {
  return apiClient.createRepository(workspaceId, sibling.checkoutPath, "main", {
    name: `fixture/${name}`,
    provider: "gitlab",
    provider_host: "https://gitlab.com",
    provider_owner: "fixture",
    provider_name: name,
  });
}

/**
 * A task with two repositories on a daemon reached over SSH. The first one is
 * the workspace root, the second one a directory in it.
 */
test("a task created in the dialog keeps two repositories across restart and reset", async ({
  apiClient,
  backend,
  seedData,
  testPage,
}) => {
  test.setTimeout(420_000);
  const sibling = await startHTTPGitFixture(backend.tmpDir, CREATED);
  try {
    const repository = await createSiblingRepository(
      apiClient,
      seedData.workspaceId,
      sibling,
      CREATED,
    );
    await apiClient.createRepositorySet(seedData.workspaceId, "Two repositories", [
      seedData.repositoryId,
      repository.id,
    ]);

    const kanban = new KanbanPage(testPage);
    await kanban.goto();
    await kanban.createTaskButton.first().click();
    const dialog = testPage.getByTestId("create-task-dialog");
    await dialog.getByTestId("task-title-input").fill("Remote Docker with two repositories");
    await dialog.getByTestId("task-description-input").fill(PROMPT);
    await dialog.getByTestId("add-repository").click();
    await testPage.getByTestId("workspace-source-menu-set").click();
    await testPage.getByTestId("repository-set-option").click();
    await expect(dialog.getByTestId("repo-chip")).toHaveCount(2);
    await dialog.getByTestId("executor-profile-selector").click();
    await testPage.getByRole("option", { name: /E2E Remote Docker/ }).click();
    await dialog.getByTestId("submit-start-agent").click();
    await expect(dialog).toBeHidden({ timeout: 30_000 });

    const { tasks } = await apiClient.listTasks(seedData.workspaceId);
    const task = tasks.find((item) => item.title === "Remote Docker with two repositories")!;
    await waitForLatestSessionDone(apiClient, task.id, 1, "Wait for the first session");
    const first = await containerOf(apiClient, task.id);
    expectBothRepositories(first, CREATED);

    // After a restart of Kandev, a second session uses the same container and
    // must not clone again.
    dockerExec(first, "sh", "-c", `echo kept > ${siblingPath(CREATED)}/uncommitted.txt`);
    await backend.restart();
    const launch = () =>
      apiClient.launchSession({
        task_id: task.id,
        agent_profile_id: seedData.agentProfileId,
        executor_profile_id: seedData.remoteDockerExecutorProfileId,
        workflow_step_id: seedData.startStepId,
        prompt: PROMPT,
      });
    const resumed = await launch();
    await waitForSessionDone(apiClient, task.id, resumed.session_id, "Wait for the resume");
    expect(await containerOf(apiClient, task.id)).toBe(first);
    expectBothRepositories(first, CREATED);
    expect(dockerFileContent(first, `${siblingPath(CREATED)}/uncommitted.txt`)).toBe("kept\n");

    // A reset replaces the container and clones both again.
    const reset = await apiClient.rawRequest(
      "POST",
      `/api/v1/tasks/${task.id}/environment/reset`,
      {},
    );
    expect(reset.status).toBe(200);
    const relaunched = await launch();
    await waitForSessionDone(apiClient, task.id, relaunched.session_id, "Wait for the relaunch");
    const second = await containerOf(apiClient, task.id);
    expect(second).not.toBe(first);
    expectBothRepositories(second, CREATED);
  } finally {
    await sibling.close();
  }
});

test("a repository added to an existing task is cloned into its container", async ({
  apiClient,
  backend,
  seedData,
}) => {
  test.setTimeout(300_000);
  const sibling = await startHTTPGitFixture(backend.tmpDir, ADDED);
  try {
    const repository = await createSiblingRepository(
      apiClient,
      seedData.workspaceId,
      sibling,
      ADDED,
    );
    const task = await apiClient.createTaskWithAgent(
      seedData.workspaceId,
      "Remote Docker with an added repository",
      seedData.agentProfileId,
      {
        description: PROMPT,
        workflow_id: seedData.workflowId,
        workflow_step_id: seedData.startStepId,
        repository_ids: [seedData.repositoryId],
        executor_profile_id: seedData.remoteDockerExecutorProfileId,
      },
    );
    await waitForLatestSessionDone(apiClient, task.id, 1, "Wait for the first session");
    const container = await containerOf(apiClient, task.id);

    const attached = await apiClient.rawRequest(
      "POST",
      `/api/v1/tasks/${task.id}/workspace-sources`,
      { sources: [{ kind: "repository", repository_id: repository.id, base_branch: "main" }] },
    );
    expect(attached.status).toBe(200);
    expect(await containerOf(apiClient, task.id)).toBe(container);
    expectBothRepositories(container, ADDED);
  } finally {
    await sibling.close();
  }
});
