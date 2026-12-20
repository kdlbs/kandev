import { expect, test as dockerTest } from "../../fixtures/docker-test-base";
import { PrAssetCapture } from "../../helpers/pr-asset-capture";
import {
  addQuickChatRepository,
  openQuickChatSetup,
  selectAgentIfNeeded,
  startQuickChatFromSetup,
} from "../chat/quick-chat-helpers";
import { waitForLatestSessionDone } from "../../helpers/session";

const test = dockerTest.extend<{ quickChatGitEnv: void }>({
  quickChatGitEnv: [
    async ({ backend, seedData }, use) => {
      const release = await backend.useEnv(seedData.gitBackendEnv);
      try {
        await use();
      } finally {
        await release();
      }
    },
    { auto: true },
  ],
});

test("inherits the Docker environment on a chat-created task", async ({
  testPage,
  apiClient,
  seedData,
}, testInfo) => {
  test.setTimeout(240_000);
  const capture = new PrAssetCapture(testPage, testInfo.file, { captureKey: "container" });
  const { executors } = await apiClient.listExecutors();
  const dockerProfile = executors
    .flatMap((executor) => executor.profiles ?? [])
    .find((profile) => profile.id === seedData.dockerExecutorProfileId);
  expect(dockerProfile).toBeTruthy();

  const dialog = await openQuickChatSetup(testPage);
  await selectAgentIfNeeded(dialog, testPage, "Mock");
  await addQuickChatRepository(dialog, testPage, seedData.repositoryId, false);
  const environment = dialog.getByTestId("quick-chat-environment");
  await environment.click();
  const option = testPage.locator(
    `[role="option"][data-value="${seedData.dockerExecutorProfileId}"]`,
  );
  await expect(option).toBeVisible({ timeout: 15_000 });
  await expect(option).toBeEnabled();
  await option.click();
  await expect(environment).toBeFocused();
  await expect(dialog.getByTestId("quick-chat-environment-description")).toContainText("Docker");
  await expect(dialog.getByTestId("quick-chat-environment-incompatible")).toHaveCount(0);
  await capture.screenshot("docker-selected-setup", {
    caption: "Quick Chat keeps the selected repository and enables the Docker environment.",
  });
  capture.flush();

  const childTitle = `Quick Chat Docker child ${Date.now()}`;
  const childPrompt = [
    `e2e:mcp:kandev:create_task_kandev(${JSON.stringify({
      title: childTitle,
      description: "Verify the Docker environment inherited from Quick Chat.",
      start_agent: true,
    })})`,
    'e2e:message("Created the Docker child task.")',
  ].join("\n");
  const started = await startQuickChatFromSetup(dialog, testPage, childPrompt);
  await waitForLatestSessionDone(
    apiClient,
    started.task_id,
    1,
    "Waiting for Quick Chat to create a Docker child task",
  );
  const [{ session }, environmentState] = await Promise.all([
    apiClient.getTaskSession(started.session_id),
    apiClient.getTaskEnvironment(started.task_id),
  ]);
  expect(session.executor_profile_id).toBe(seedData.dockerExecutorProfileId);
  expect(environmentState?.executor_type).toBe("local_docker");
  expect(environmentState?.executor_profile_id).toBe(seedData.dockerExecutorProfileId);
  expect(environmentState?.container_id).toBeTruthy();
  await dialog.getByTestId("activity-toggle").click({ timeout: 45_000 });
  await expect(dialog.getByText("Kandev: Create Task", { exact: true })).toBeVisible({
    timeout: 45_000,
  });
  await expect(dialog).toContainText(childTitle, { timeout: 45_000 });
  await expect(
    dialog.getByText(
      new RegExp(
        `Runs on Local Docker · ${dockerProfile?.name} \\(inherited from the creating session\\)`,
      ),
    ),
  ).toBeVisible();
  const inheritedSummary = dialog.getByText(
    new RegExp(
      `Runs on Local Docker · ${dockerProfile?.name} \\(inherited from the creating session\\)`,
    ),
  );
  const summaryLayout = await inheritedSummary.evaluate((element) => {
    let row: HTMLElement | null = element as HTMLElement;
    while (row && !String(row.className).includes("group/expandable")) {
      row = row.parentElement;
    }
    const range = document.createRange();
    range.selectNodeContents(element);
    const fragments = Array.from(range.getClientRects());
    const rowBounds = row?.getBoundingClientRect();
    return {
      fragmentCount: fragments.length,
      contained: Boolean(
        rowBounds &&
        fragments.every(
          (rect) =>
            rect.left >= rowBounds.left - 1 &&
            rect.right <= rowBounds.right + 1 &&
            rect.top >= rowBounds.top - 1 &&
            rect.bottom <= rowBounds.bottom + 1,
        ),
      ),
    };
  });
  expect(summaryLayout.fragmentCount).toBeGreaterThan(0);
  expect(summaryLayout.contained).toBe(true);

  let childTaskId = "";
  await expect
    .poll(
      async () => {
        const { tasks } = await apiClient.listTasks(seedData.workspaceId);
        childTaskId = tasks.find((task) => task.title === childTitle)?.id ?? "";
        return childTaskId;
      },
      { timeout: 30_000, message: "Waiting for the Docker child task" },
    )
    .toBeTruthy();
  await expect
    .poll(
      async () => {
        const { sessions } = await apiClient.listTaskSessionDetails(childTaskId);
        return sessions[0]?.executor_profile_id ?? "";
      },
      { timeout: 60_000, message: "Waiting for the child session's Docker binding" },
    )
    .toBe(seedData.dockerExecutorProfileId);

  await capture.screenshot("docker-inherited-created-task", {
    caption: "A chat-created task shows the Docker profile inherited from its Quick Chat session.",
  });
  capture.flush();
});
