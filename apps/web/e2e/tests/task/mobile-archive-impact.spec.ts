import { execFileSync } from "node:child_process";
import fs from "node:fs";
import path from "node:path";
import { test, expect } from "../../fixtures/test-base";
import { openPhoneTaskSwitcher } from "../../helpers/phone-task-navigation";
import { makeGitEnv } from "../../helpers/git-helper";
import { assertNoDocumentHorizontalOverflow } from "../../helpers/layout-assertions";
import { SessionPage } from "../../pages/session-page";

test("phone archive sheet shows repository impact and blocked subtasks", async ({
  testPage,
  apiClient,
  seedData,
  backend,
  prCapture,
}) => {
  const secondRepositoryPath = path.join(backend.tmpDir, "repos", "mobile-archive-impact-docs");
  fs.mkdirSync(secondRepositoryPath, { recursive: true });
  const gitEnv = makeGitEnv(backend.tmpDir);
  execFileSync("git", ["init", "-b", "main"], { cwd: secondRepositoryPath, env: gitEnv });
  execFileSync("git", ["commit", "--allow-empty", "-m", "init"], {
    cwd: secondRepositoryPath,
    env: gitEnv,
  });
  const secondRepository = await apiClient.createRepository(
    seedData.workspaceId,
    secondRepositoryPath,
    "main",
    { name: "Mobile Archive Impact Docs", pull_before_worktree: false },
  );
  const task = await apiClient.createTask(seedData.workspaceId, "Phone archive impact", {
    workflow_id: seedData.workflowId,
    workflow_step_id: seedData.startStepId,
    repository_ids: [seedData.repositoryId, secondRepository.id],
  });
  await apiClient.createTask(seedData.workspaceId, "Phone archive impact child", {
    workflow_id: seedData.workflowId,
    workflow_step_id: seedData.startStepId,
    parent_id: task.id,
    workspace_mode: "inherit_parent",
  });
  await testPage.route(`**/api/v1/tasks/${task.id}/archive-preflight`, (route) =>
    route.fulfill({
      json: {
        repositories: [
          {
            repository_id: seedData.repositoryId,
            name: "E2E Repo",
            state: "dirty",
            changed_files: 3,
          },
          {
            repository_id: secondRepository.id,
            name: "Mobile Archive Impact Docs",
            state: "unknown",
            changed_files: 0,
          },
        ],
        blocked_subtasks: 1,
      },
    }),
  );

  const navigation = await apiClient.seedTask(
    seedData.workspaceId,
    "Phone archive impact navigation",
    {
      workflow_id: seedData.workflowId,
      workflow_step_id: seedData.startStepId,
    },
  );
  await testPage.goto(`/t/${navigation.task_id}`);
  const session = new SessionPage(testPage);
  await session.waitForLoad();
  await openPhoneTaskSwitcher(testPage, "click");
  const taskSwitcher = testPage.getByRole("dialog", { name: "Tasks", exact: true });
  const row = taskSwitcher
    .getByTestId("sidebar-task-item")
    .filter({ has: testPage.getByText("Phone archive impact", { exact: true }) });
  await expect(row).toBeVisible();
  await row.getByRole("button", { name: "Task actions" }).tap();
  await testPage
    .getByTestId("sidebar-task-action-sheet")
    .getByRole("button", { name: "Archive", exact: true })
    .tap();

  const dialog = testPage.getByRole("dialog", { name: /^Archive “/ });
  await expect(dialog).toBeVisible();
  await expect(dialog.getByTestId("task-archive-impact")).toContainText("E2E Repo: 3 files");
  await expect(dialog.getByTestId("task-archive-impact")).toContainText(
    "Mobile Archive Impact Docs: could not be checked",
  );
  await expect(dialog.getByTestId("task-archive-impact")).toContainText(
    "1 subtask uses this workspace and has not started.",
  );
  await assertNoDocumentHorizontalOverflow(testPage, "phone archive impact sheet");
  await prCapture.screenshot("phone-archive-impact", {
    locator: dialog,
    caption: "Phone archive sheet lists affected repositories and a blocked subtask.",
  });

  const portrait = testPage.viewportSize();
  if (!portrait) throw new Error("phone viewport is unavailable");
  await testPage.setViewportSize({ width: 568, height: 320 });
  const body = dialog.getByTestId("mobile-confirmation-body");
  await expect.poll(async () => (await body.boundingBox())?.height ?? 0).toBeGreaterThan(70);
  await expect(dialog.getByRole("button", { name: "Archive task", exact: true })).toBeInViewport({
    ratio: 1,
  });
  await expect(dialog.getByRole("button", { name: "Cancel", exact: true })).toBeInViewport({
    ratio: 1,
  });
  await dialog.getByText("could not be checked").scrollIntoViewIfNeeded();
  await expect(dialog.getByText("could not be checked")).toBeInViewport({ ratio: 1 });
  await prCapture.screenshot("phone-archive-impact-landscape", {
    caption: "Short landscape keeps the archive details readable above side-by-side actions.",
  });
  await testPage.setViewportSize(portrait);

  await dialog.getByTestId("archive-cascade-checkbox").tap();
  await expect(dialog.getByTestId("task-archive-impact")).not.toContainText(
    "1 subtask uses this workspace and has not started.",
  );
  await expect(dialog.getByTestId("task-archive-impact")).toContainText("E2E Repo: 3 files");
  await dialog.getByTestId("archive-cascade-checkbox").tap();
  await expect(dialog.getByTestId("task-archive-impact")).toContainText(
    "1 subtask uses this workspace and has not started.",
  );
  await dialog.getByRole("button", { name: "Cancel", exact: true }).tap();
  await expect(dialog).toBeHidden();
});
