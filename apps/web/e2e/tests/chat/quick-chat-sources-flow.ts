import { execFileSync } from "node:child_process";
import fs from "node:fs";
import path from "node:path";
import type { Locator, Page } from "@playwright/test";
import { expect, test } from "../../fixtures/test-base";
import { makeGitEnv } from "../../helpers/git-helper";
import { assertNoDocumentHorizontalOverflow } from "../../helpers/layout-assertions";
import { waitForAgentMessage, waitForLatestSessionDone } from "../../helpers/session";
import {
  addQuickChatRepository,
  addQuickChatFolder,
  addQuickChatRemoteRepository,
  openQuickChatSetup,
  selectAgentIfNeeded,
  startQuickChatFromSetup,
} from "./quick-chat-helpers";

type SourceKind = "repository" | "folder" | "set";

async function openSourceMenu(dialog: Locator, page: Page, mobile: boolean): Promise<Locator> {
  if (mobile) {
    await dialog.getByTestId("mobile-repository-manager").tap();
  } else {
    await dialog.getByTestId("add-repository").click();
  }
  const surface = page.getByTestId(
    mobile ? "mobile-repository-sheet-content" : "workspace-source-menu",
  );
  await expect(surface).toBeVisible();
  if (
    mobile &&
    (await surface
      .getByTestId("mobile-repository-management")
      .isVisible()
      .catch(() => false))
  ) {
    await surface.getByTestId("mobile-repository-add").tap();
  }
  return surface;
}

async function selectSourceTab(surface: Locator, kind: SourceKind, mobile: boolean) {
  const tab = surface.getByTestId(`workspace-source-menu-${kind}`);
  if (mobile) await tab.tap();
  else await tab.click();
}

async function addFolderOnlyLocalSource(
  dialog: Locator,
  page: Page,
  repositoryId: string,
  folderPath: string,
  mobile: boolean,
) {
  await addQuickChatRepository(dialog, page, repositoryId, mobile);
  await expect(dialog.getByTestId("quick-chat-environment")).toHaveCount(0);
  await expect(dialog.getByTestId("quick-chat-environment-notice")).toContainText(
    "A repository was added, so this chat will use an isolated Worktree.",
  );
  await addQuickChatFolder(dialog, page, folderPath, mobile);
  await expect(dialog.getByTestId("workspace-folder-selection")).toContainText(
    path.basename(folderPath),
  );
  await expect(dialog.getByTestId("repo-chip")).toHaveCount(1);

  const removeRepository = dialog.getByTestId("remove-repo-chip");
  if (mobile) await removeRepository.tap();
  else await removeRepository.click();
  await expect(dialog.getByTestId("repo-chip")).toHaveCount(0);
  await expect(dialog.getByTestId("quick-chat-environment")).toHaveCount(0);
  await expect(dialog.getByTestId("quick-chat-environment-notice")).toContainText(
    "Switched to Local for folder-only work.",
  );
}

async function addPastedRemoteRepository(
  dialog: Locator,
  page: Page,
  url: string,
  mobile: boolean,
) {
  await addQuickChatRemoteRepository(dialog, page, url, mobile);
}

async function rejectCreationAndReadPayload(
  page: Page,
  dialog: Locator,
  mobile: boolean,
  prompt: string,
) {
  await page.route("**/api/v1/workspaces/*/quick-chat", (route) =>
    route.fulfill({
      status: 422,
      contentType: "application/json",
      body: JSON.stringify({
        error: "The E2E creation is intentionally rejected.",
        error_code: "quick_chat_creation_rejected",
      }),
    }),
  );
  await dialog.getByTestId("task-description-input").fill(prompt);
  const request = page.waitForRequest(
    (candidate) =>
      candidate.method() === "POST" && new URL(candidate.url()).pathname.endsWith("/quick-chat"),
  );
  const send = dialog.getByTestId("quick-chat-send");
  await expect(send).toBeEnabled({ timeout: 15_000 });
  if (mobile) await send.tap();
  else await send.click();
  await expect(dialog.getByTestId("quick-chat-setup-error")).toBeVisible();
  await expect(dialog.getByTestId("task-description-input")).toHaveValue(prompt);
  return (await request).postDataJSON() as {
    executor_id?: string;
    executor_profile_id?: string;
    workspace_sources?: Array<Record<string, unknown>>;
  };
}

async function createSecondRepository(
  apiClient: {
    createRepository(
      workspaceId: string,
      localPath: string,
      defaultBranch?: string,
      options?: { name?: string },
    ): Promise<{ id: string }>;
  },
  workspaceId: string,
  root: string,
) {
  const localPath = path.join(root, "quick-chat-source-set-second-repo");
  fs.mkdirSync(localPath, { recursive: true });
  const env = makeGitEnv(root);
  execFileSync("git", ["init", "-b", "main"], { cwd: localPath, env, stdio: "pipe" });
  execFileSync("git", ["commit", "--allow-empty", "-m", "initial"], {
    cwd: localPath,
    env,
    stdio: "pipe",
  });
  return apiClient.createRepository(workspaceId, localPath, "main", {
    name: "Quick Chat Set Second Repo",
  });
}

async function createDirtyRepository(
  apiClient: {
    createRepository(
      workspaceId: string,
      localPath: string,
      defaultBranch?: string,
      options?: { name?: string },
    ): Promise<{ id: string }>;
  },
  workspaceId: string,
  root: string,
  name: string,
  markerName: string,
) {
  const localPath = path.join(root, name);
  fs.mkdirSync(localPath, { recursive: true });
  const env = makeGitEnv(root);
  execFileSync("git", ["init", "-b", "feat"], { cwd: localPath, env, stdio: "pipe" });
  fs.writeFileSync(path.join(localPath, markerName), `${name} marker\n`);
  execFileSync("git", ["add", markerName], { cwd: localPath, env, stdio: "pipe" });
  execFileSync("git", ["commit", "-m", "initial"], { cwd: localPath, env, stdio: "pipe" });
  const originPath = path.join(root, `${name}-origin.git`);
  execFileSync("git", ["init", "--bare", originPath], { cwd: root, env, stdio: "pipe" });
  execFileSync("git", ["remote", "add", "origin", originPath], {
    cwd: localPath,
    env,
    stdio: "pipe",
  });
  execFileSync("git", ["push", "origin", "feat"], { cwd: localPath, env, stdio: "pipe" });
  fs.writeFileSync(path.join(localPath, "dirty.txt"), "preserve this uncommitted file\n");
  const repository = await apiClient.createRepository(workspaceId, localPath, "feat", { name });
  return { ...repository, name, localPath, markerName, env };
}

function readSourceCheckoutState(localPath: string, env: NodeJS.ProcessEnv) {
  return {
    branch: execFileSync("git", ["branch", "--show-current"], {
      cwd: localPath,
      env,
      encoding: "utf8",
    }).trim(),
    status: execFileSync("git", ["status", "--porcelain"], {
      cwd: localPath,
      env,
      encoding: "utf8",
    }).trim(),
  };
}

export function sourceScenarios(mobile: boolean) {
  test(`adds a folder source and switches to Local${mobile ? " on phone" : ""}`, async ({
    testPage,
    apiClient,
    seedData,
    prCapture,
    backend,
  }) => {
    await testPage.setViewportSize(
      mobile ? { width: 390, height: 844 } : { width: 1440, height: 900 },
    );
    const folderPath = path.join(backend.tmpDir, `quick-chat-folder-source-${Date.now()}`);
    fs.mkdirSync(folderPath, { recursive: true });
    fs.writeFileSync(path.join(folderPath, "folder-source.txt"), "quick-chat-folder-marker\n");
    const dialog = await openQuickChatSetup(testPage);
    await selectAgentIfNeeded(dialog, testPage, "Mock");
    await addFolderOnlyLocalSource(dialog, testPage, seedData.repositoryId, folderPath, mobile);

    const { executors } = await apiClient.listExecutors();
    const localProfileId = executors.find((executor) => executor.type === "local")?.profiles?.[0]
      ?.id;
    expect(localProfileId).toBeTruthy();
    const payload = await rejectCreationAndReadPayload(
      testPage,
      dialog,
      mobile,
      "List the files in the selected folder.",
    );
    expect(payload.workspace_sources).toEqual([
      expect.objectContaining({ kind: "folder", local_path: folderPath }),
    ]);
    expect(payload.executor_profile_id).toBe(localProfileId);
    await assertNoDocumentHorizontalOverflow(testPage);
    await prCapture.screenshot(mobile ? "folder-source-phone" : "folder-source-desktop", {
      caption: mobile
        ? "Quick Chat shows a folder source and its Local environment notice on phone"
        : "Quick Chat shows a folder source and its Local environment notice on desktop",
    });
  });

  if (!mobile) {
    test("adds a folder source and reports missing host Worktree recovery", async ({
      testPage,
      seedData,
      prCapture,
    }) => {
      await testPage.setViewportSize({ width: 1440, height: 900 });
      await testPage.route("**/api/v1/executors**", async (route) => {
        if (
          route.request().method() !== "GET" ||
          new URL(route.request().url()).pathname !== "/api/v1/executors"
        ) {
          return route.continue();
        }
        const response = await route.fetch();
        const body = (await response.json()) as {
          executors: Array<{ type: string; profiles?: unknown[] }>;
        };
        body.executors = body.executors.map((executor) =>
          executor.type === "worktree" ? { ...executor, profiles: [] } : executor,
        );
        return route.fulfill({
          status: response.status(),
          contentType: "application/json",
          body: JSON.stringify(body),
        });
      });
      const dialog = await openQuickChatSetup(testPage);
      await selectAgentIfNeeded(dialog, testPage, "Mock");
      await addQuickChatRepository(dialog, testPage, seedData.repositoryId, false);
      await expect(dialog.getByTestId("quick-chat-environment")).toHaveCount(0);
      const draft = "Keep this draft while Worktree needs recovery.";
      await dialog.getByTestId("task-description-input").fill(draft);
      await expect(dialog.getByTestId("quick-chat-send")).toBeDisabled();
      await expect(dialog.getByTestId("quick-chat-environment-profile-required")).toContainText(
        "Add a profile for this executor in Settings > Executors.",
      );
      await expect(dialog.getByTestId("task-description-input")).toHaveValue(draft);
      await assertNoDocumentHorizontalOverflow(testPage);
      await prCapture.screenshot("host-unavailable-desktop", {
        caption:
          "Quick Chat keeps the draft editable and explains missing Worktree recovery without the hidden chooser",
      });
    });
  }

  test(`reads a folder source from a Local Quick Chat${mobile ? " on phone" : ""}`, async ({
    testPage,
    apiClient,
    seedData,
    prCapture,
    backend,
  }) => {
    test.setTimeout(150_000);
    await testPage.setViewportSize(
      mobile ? { width: 390, height: 844 } : { width: 1440, height: 900 },
    );
    const folderPath = path.join(backend.tmpDir, `quick-chat-folder-chat-${Date.now()}`);
    fs.mkdirSync(folderPath, { recursive: true });
    fs.writeFileSync(path.join(folderPath, "folder-source.txt"), "quick-chat-folder-marker\n");

    const dialog = await openQuickChatSetup(testPage);
    await selectAgentIfNeeded(dialog, testPage, "Mock");
    await addFolderOnlyLocalSource(dialog, testPage, seedData.repositoryId, folderPath, mobile);

    const { executors } = await apiClient.listExecutors();
    const localProfileIds =
      executors
        .find((executor) => executor.type === "local")
        ?.profiles?.map((profile) => profile.id) ?? [];
    expect(localProfileIds.length).toBeGreaterThan(0);

    // A folder-only Local session runs with the selected folder as its working directory.
    const relativeFilePath = "folder-source.txt";
    expect(path.posix.isAbsolute(relativeFilePath)).toBe(false);
    const prompt = [
      `e2e:await_file(${JSON.stringify(relativeFilePath)})`,
      'e2e:message("folder file visible")',
    ].join("\n");
    const started = await startQuickChatFromSetup(dialog, testPage, prompt);
    await waitForAgentMessage(apiClient, started.session_id, "folder file visible");
    await waitForLatestSessionDone(
      apiClient,
      started.task_id,
      1,
      "Waiting for folder-only Quick Chat to read its source",
    );

    const [task, { session }] = await Promise.all([
      apiClient.getTask(started.task_id),
      apiClient.getTaskSession(started.session_id),
    ]);
    expect(task.workspace_folders).toEqual(
      expect.arrayContaining([
        expect.objectContaining({
          local_path: folderPath,
          display_name: path.basename(folderPath),
        }),
      ]),
    );
    expect(localProfileIds).toContain(session.executor_profile_id);
    await expect(dialog).toContainText("folder file visible");
    await assertNoDocumentHorizontalOverflow(testPage);
    await prCapture.screenshot(
      mobile ? "folder-chat-launched-phone" : "folder-chat-launched-desktop",
      {
        caption: mobile
          ? "A Local Quick Chat reads a file from its folder source on phone"
          : "A Local Quick Chat reads a file from its folder source on desktop",
      },
    );
  });

  test(`applies a repository set${mobile ? " on phone" : ""}`, async ({
    testPage,
    apiClient,
    seedData,
    backend,
    prCapture,
  }) => {
    await testPage.setViewportSize(
      mobile ? { width: 390, height: 844 } : { width: 1440, height: 900 },
    );
    const secondRepository = await createSecondRepository(
      apiClient,
      seedData.workspaceId,
      backend.tmpDir,
    );
    const set = await apiClient.createRepositorySet(seedData.workspaceId, "Quick Chat Fullstack", [
      { repositoryId: seedData.repositoryId, baseBranch: "main" },
      { repositoryId: secondRepository.id, baseBranch: "main" },
    ]);
    const dialog = await openQuickChatSetup(testPage);
    await selectAgentIfNeeded(dialog, testPage, "Mock");
    const surface = await openSourceMenu(dialog, testPage, mobile);
    await selectSourceTab(surface, "set", mobile);
    const option = surface.locator(
      `[data-testid="repository-set-option"][data-repository-set-id="${set.id}"]`,
    );
    await expect(option).toBeVisible();
    if (mobile) await option.tap();
    else await option.click();
    await expect(surface).toBeHidden();
    await expect(dialog.getByTestId("repo-chip")).toHaveCount(2);
    await expect(dialog.getByTestId("quick-chat-environment")).toHaveCount(0);
    await expect(dialog.getByTestId("quick-chat-environment-notice")).toContainText(
      "A repository was added, so this chat will use an isolated Worktree.",
    );
    const payload = await rejectCreationAndReadPayload(
      testPage,
      dialog,
      mobile,
      "Inspect both repositories in this set.",
    );
    expect(payload.workspace_sources?.map((source) => source.repository_id)).toEqual([
      seedData.repositoryId,
      secondRepository.id,
    ]);
    expect(payload.executor_profile_id).toBe(seedData.worktreeExecutorProfileId);
    await assertNoDocumentHorizontalOverflow(testPage);
    await prCapture.screenshot(mobile ? "repository-set-phone" : "repository-set-desktop", {
      caption: mobile
        ? "Quick Chat applies a two-repository set on phone"
        : "Quick Chat applies a two-repository set on desktop",
    });
  });

  if (!mobile) {
    test("launches a repository set in isolated worktrees without changing source checkouts", async ({
      testPage,
      apiClient,
      seedData,
      backend,
      prCapture,
    }) => {
      test.setTimeout(180_000);
      await testPage.setViewportSize({ width: 1440, height: 900 });
      const sourceRepositories = await Promise.all([
        createDirtyRepository(
          apiClient,
          seedData.workspaceId,
          backend.tmpDir,
          "quick-chat-set-first",
          "first-source.txt",
        ),
        createDirtyRepository(
          apiClient,
          seedData.workspaceId,
          backend.tmpDir,
          "quick-chat-set-second",
          "second-source.txt",
        ),
      ]);
      const originalSourceStates = sourceRepositories.map(({ localPath, env }) =>
        readSourceCheckoutState(localPath, env),
      );
      const set = await apiClient.createRepositorySet(
        seedData.workspaceId,
        "Quick Chat Isolated Sources",
        sourceRepositories.map(({ id }) => ({ repositoryId: id, baseBranch: "feat" })),
      );

      const dialog = await openQuickChatSetup(testPage);
      await selectAgentIfNeeded(dialog, testPage, "Mock");
      const surface = await openSourceMenu(dialog, testPage, false);
      await selectSourceTab(surface, "set", false);
      await surface
        .locator(`[data-testid="repository-set-option"][data-repository-set-id="${set.id}"]`)
        .click();
      await expect(surface).toBeHidden();
      await expect(dialog.getByTestId("repo-chip")).toHaveCount(2);
      await expect(dialog.getByTestId("quick-chat-environment")).toHaveCount(0);
      await expect(dialog.getByTestId("quick-chat-environment-notice")).toContainText(
        "A repository was added, so this chat will use an isolated Worktree.",
      );

      const prompt = [
        ...sourceRepositories.map(
          ({ name, markerName }) =>
            `e2e:await_file(${JSON.stringify(path.posix.join(name, markerName))})`,
        ),
        'e2e:message("both repositories visible")',
      ].join("\n");
      const started = await startQuickChatFromSetup(dialog, testPage, prompt);
      await waitForAgentMessage(apiClient, started.session_id, "both repositories visible");
      await waitForLatestSessionDone(
        apiClient,
        started.task_id,
        1,
        "Waiting for the repository-set Quick Chat to read both sources",
      );

      const [task, { sessions }] = await Promise.all([
        apiClient.getTask(started.task_id),
        apiClient.listTaskSessionDetails(started.task_id),
      ]);
      const { session: launchedSession } = await apiClient.getTaskSession(started.session_id);
      expect(launchedSession.executor_profile_id).toBe(seedData.worktreeExecutorProfileId);
      expect(task.repositories?.map(({ repository_id }) => repository_id)).toEqual(
        sourceRepositories.map(({ id }) => id),
      );
      const session = sessions.find(({ id }) => id === started.session_id);
      const worktrees = session?.worktrees ?? [];
      expect(worktrees.map(({ repository_id }) => repository_id)).toEqual(
        sourceRepositories.map(({ id }) => id),
      );
      expect(session?.workspace_path).toBeTruthy();
      for (const repository of sourceRepositories) {
        const worktree = worktrees.find(({ repository_id }) => repository_id === repository.id);
        expect(worktree?.worktree_path).toBeTruthy();
        expect(path.relative(session!.workspace_path!, worktree!.worktree_path!)).toBe(
          repository.name,
        );
        expect(
          fs.readFileSync(path.join(worktree!.worktree_path!, repository.markerName), "utf8"),
        ).toBe(`${repository.name} marker\n`);
      }
      expect(
        sourceRepositories.map(({ localPath, env }) => readSourceCheckoutState(localPath, env)),
      ).toEqual(originalSourceStates);
      await expect(dialog).toContainText("both repositories visible");
      await assertNoDocumentHorizontalOverflow(testPage);
      await prCapture.screenshot("repository-set-isolation-desktop", {
        caption:
          "Quick Chat reads both repository-set worktrees while preserving each source checkout's branch and uncommitted files.",
      });
    });
  }

  test(`adds a remote repository${mobile ? " on phone" : ""}`, async ({
    testPage,
    apiClient,
    seedData,
    prCapture,
  }) => {
    await testPage.setViewportSize(
      mobile ? { width: 390, height: 844 } : { width: 1440, height: 900 },
    );
    const dialog = await openQuickChatSetup(testPage);
    await selectAgentIfNeeded(dialog, testPage, "Mock");
    const remoteUrl = "https://github.com/kandev-fixture/quick-chat-remote";
    await apiClient.mockGitHubAddBranches("kandev-fixture", "quick-chat-remote", [
      { name: "main" },
    ]);
    await addQuickChatRepository(dialog, testPage, seedData.repositoryId, mobile);
    await addPastedRemoteRepository(dialog, testPage, remoteUrl, mobile);
    await expect(dialog.getByTestId("remote-repo-chip")).toHaveAttribute(
      "data-remote-url",
      remoteUrl,
    );
    const payload = await rejectCreationAndReadPayload(
      testPage,
      dialog,
      mobile,
      "Inspect the remote repository.",
    );
    expect(payload.workspace_sources).toEqual([
      { kind: "repository", repository_id: seedData.repositoryId, base_branch: "main" },
      expect.objectContaining({ kind: "repository", github_url: remoteUrl }),
    ]);
    await assertNoDocumentHorizontalOverflow(testPage);
    await prCapture.screenshot(mobile ? "remote-source-phone" : "remote-source-desktop", {
      caption: mobile
        ? "Quick Chat shows a pasted remote repository on phone"
        : "Quick Chat shows a pasted remote repository on desktop",
    });
  });
}
