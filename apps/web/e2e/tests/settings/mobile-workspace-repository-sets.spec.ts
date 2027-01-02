import { execFileSync, execSync } from "node:child_process";
import fs from "node:fs";
import path from "node:path";
import { test, expect } from "../../fixtures/test-base";
import { waitForFiniteAnimations } from "../../helpers/animations";
import { assertNoDocumentHorizontalOverflow } from "../../helpers/layout-assertions";
import { makeGitEnv } from "../../helpers/git-helper";
import { waitForHttp } from "../../helpers/causal-waits";

test.describe("Mobile workspace repository sets", () => {
  const createdRepositorySetIds = new Set<string>();
  const createdRepositoryIds = new Set<string>();

  test.afterEach(async ({ apiClient }) => {
    const setIds = [...createdRepositorySetIds];
    await Promise.all(setIds.map((setId) => apiClient.deleteRepositorySet(setId)));
    for (const setId of setIds) createdRepositorySetIds.delete(setId);
    for (const repositoryId of createdRepositoryIds) {
      await apiClient.rawRequest("DELETE", `/api/v1/repositories/${repositoryId}`);
      createdRepositoryIds.delete(repositoryId);
    }
  });

  test("scrolls a long branch list by touch without dismissing the editor", async ({
    testPage,
    apiClient,
    seedData,
    backend,
    prCapture,
  }) => {
    test.setTimeout(120_000);
    const dir = path.join(backend.tmpDir, "repos", "mobile-set-scroll");
    fs.mkdirSync(dir, { recursive: true });
    const gitEnv = makeGitEnv(backend.tmpDir);
    execSync('git init -b main && git commit --allow-empty -m "init"', { cwd: dir, env: gitEnv });
    const branches = Array.from(
      { length: 40 },
      (_, index) => `create refs/heads/scroll-test-${index} HEAD`,
    ).join("\n");
    execFileSync("git", ["update-ref", "--stdin"], {
      cwd: dir,
      env: gitEnv,
      input: `${branches}\n`,
    });
    const repository = await apiClient.createRepository(seedData.workspaceId, dir, "main", {
      name: "Mobile branch scrolling",
    });
    const set = await apiClient.createRepositorySet(seedData.workspaceId, "Touch scroll", [
      repository.id,
    ]);
    try {
      await testPage.goto(`/settings/workspaces/${seedData.workspaceId}/repositories`);
      await testPage.getByTestId(`repository-set-edit-${set.id}`).tap();
      const editorSurface = testPage.getByTestId("repository-set-editor-surface");
      await expect(editorSurface).toBeVisible();
      await waitForFiniteAnimations(editorSurface);
      await testPage.getByTestId(`repository-set-base-${repository.id}`).tap();
      const dropdown = testPage.getByTestId(`repository-set-base-dropdown-${repository.id}`);
      await expect(dropdown).toBeVisible();
      await waitForFiniteAnimations(
        testPage.locator('[data-slot="drawer-content"]:visible').last(),
      );
      const list = dropdown.getByRole("listbox");
      await expect(list.getByRole("option", { name: /scroll-test-39/ })).toBeAttached();
      await expect
        .poll(async () => {
          const box = await list.boundingBox();
          const viewport = testPage.viewportSize();
          return Boolean(box && viewport && box.y >= 0 && box.y + box.height <= viewport.height);
        })
        .toBe(true);
      const box = await list.boundingBox();
      expect(box).not.toBeNull();
      const cdp = await testPage.context().newCDPSession(testPage);
      try {
        const x = box!.x + box!.width / 2;
        const y = box!.y + box!.height - 20;
        await cdp.send("Input.dispatchTouchEvent", { type: "touchStart", touchPoints: [{ x, y }] });
        for (let step = 1; step <= 6; step++) {
          await cdp.send("Input.dispatchTouchEvent", {
            type: "touchMove",
            touchPoints: [{ x, y: y - step * 30 }],
          });
        }
        await cdp.send("Input.dispatchTouchEvent", { type: "touchEnd", touchPoints: [] });
        await expect.poll(() => list.evaluate((element) => element.scrollTop)).toBeGreaterThan(0);
      } finally {
        await cdp.detach();
      }
      await expect(testPage.getByTestId("repository-set-editor-surface")).toBeVisible();
      await expect(dropdown).toBeVisible();
      await assertNoDocumentHorizontalOverflow(testPage, "mobile branch scroll");
      await prCapture.screenshot("mobile-repository-set-branch-scroll", {
        caption:
          "Touch scrolling moves the branch list without dismissing the repository set editor.",
      });
      await dropdown.getByPlaceholder("Search branches...").fill("scroll-test-39");
      await dropdown.getByRole("option", { name: /scroll-test-39/ }).tap();
      await expect(testPage.getByTestId(`repository-set-base-${repository.id}`)).toContainText(
        "scroll-test-39",
      );
    } finally {
      await apiClient.deleteRepositorySet(set.id);
      await apiClient.rawRequest("DELETE", `/api/v1/repositories/${repository.id}`);
    }
  });

  test("opens the inline editor as a contained mobile drawer", async ({
    testPage,
    apiClient,
    seedData,
    backend,
    prCapture,
  }) => {
    test.setTimeout(120_000);
    await testPage.setViewportSize({ width: 390, height: 844 });
    const extraPath = path.join(backend.tmpDir, "repos", `mobile-editor-extra-${Date.now()}`);
    fs.mkdirSync(extraPath, { recursive: true });
    execFileSync("git", ["init", "--initial-branch=main", extraPath]);
    const unusedRepository = await apiClient.createRepository(
      seedData.workspaceId,
      extraPath,
      "main",
      {
        name: "Unused editor repository",
      },
    );
    createdRepositoryIds.add(unusedRepository.id);
    const setName = `Mobile editor set ${Date.now()}`;
    const created = await apiClient.createRepositorySet(seedData.workspaceId, setName, [
      seedData.repositoryId,
    ]);
    createdRepositorySetIds.add(created.id);

    await testPage.goto(`/settings/workspaces/${seedData.workspaceId}/repositories`);
    await testPage.getByTestId(`repository-set-edit-${created.id}`).tap();

    const surface = testPage.getByTestId("repository-set-editor-surface");
    await expect(surface).toBeVisible();
    await waitForFiniteAnimations(surface);
    await expect(surface).toHaveClass(/max-h-\[100dvh\]/);
    await expect
      .poll(async () => {
        const box = await surface.boundingBox();
        return box !== null && box.height > 0 && box.height <= 844;
      })
      .toBe(true);
    await expect(testPage.getByTestId("repository-set-editor-form")).toHaveClass(
      /min-h-0.*overflow-y-auto/,
    );
    const membersHint = testPage.getByText(
      "Add repositories in task order. Base branches are optional.",
    );
    const addRepository = testPage.getByTestId("repository-set-add-repository");
    await waitForFiniteAnimations(surface);
    await expect
      .poll(
        async () => {
          const [hintBox, addBox] = await Promise.all([
            membersHint.boundingBox(),
            addRepository.boundingBox(),
          ]);
          return Boolean(hintBox && addBox && addBox.y > hintBox.y + hintBox.height);
        },
        { timeout: 10_000, message: "repository selector should follow its task-order hint" },
      )
      .toBe(true);
    const [membersHintBox, addRepositoryBox] = await Promise.all([
      membersHint.boundingBox(),
      addRepository.boundingBox(),
    ]);
    expect(membersHintBox).not.toBeNull();
    expect(addRepositoryBox).not.toBeNull();
    expect(addRepositoryBox!.width).toBeCloseTo(membersHintBox!.width, 0);
    await testPage.getByTestId(`repository-set-remove-${seedData.repositoryId}`).tap();
    await addRepository.tap();
    await testPage.getByRole("option", { name: /E2E Repo/ }).tap();
    await expect(testPage.getByRole("option", { name: /E2E Repo/ })).toHaveCount(0);
    // Finish closing the add picker before opening the branch picker; its
    // deferred focus restoration must not dismiss the next popover.
    await expect(testPage.getByTestId("repository-set-add-repository-dropdown")).toHaveCount(0);
    await expect(addRepository).toBeFocused();
    await expect(
      testPage.getByTestId(`repository-set-base-${seedData.repositoryId}`),
    ).toBeVisible();
    await prCapture.screenshot("mobile-repository-set-editor", {
      caption: "The mobile repository set editor uses a contained drawer with a fixed action bar.",
    });

    for (const control of [
      testPage.getByTestId("repository-set-editor-save"),
      testPage.getByTestId("repository-set-editor-cancel"),
      testPage.getByTestId(`repository-set-base-${seedData.repositoryId}`),
      addRepository,
      testPage.getByTestId("repository-set-reset-bases"),
    ]) {
      const box = await control.boundingBox();
      expect(box).not.toBeNull();
      expect(box!.height).toBeGreaterThanOrEqual(44);
    }

    execSync("git update-ref refs/remotes/origin/main HEAD", {
      cwd: seedData.repositoryPath,
      env: makeGitEnv(backend.tmpDir),
    });
    await expect(addRepository).toBeEnabled();
    const basePicker = testPage.getByTestId(`repository-set-base-${seedData.repositoryId}`);
    await basePicker.tap();
    const dropdown = testPage.getByTestId(`repository-set-base-dropdown-${seedData.repositoryId}`);
    await waitForFiniteAnimations(testPage.locator('[data-slot="drawer-content"]:visible').last());
    await expect(dropdown).toBeVisible();
    await waitForFiniteAnimations(dropdown);
    await expect(dropdown.getByPlaceholder("Search branches...")).toBeVisible();
    await expect(dropdown.getByText("origin/main")).toBeVisible();
    const remoteMainOption = dropdown.getByRole("option", { name: /^origin\/main origin/ });
    await expect(remoteMainOption).toBeVisible();
    await expect(remoteMainOption.getByText("origin", { exact: true })).toBeVisible();

    const refreshButton = dropdown.getByTestId("branch-refresh-button");
    await waitForFiniteAnimations(dropdown);
    await expect(refreshButton).toBeVisible();
    await expect(refreshButton).toBeEnabled();
    await expect(refreshButton).toBeInViewport();
    const refreshButtonBox = await refreshButton.boundingBox();
    expect(refreshButtonBox).not.toBeNull();
    expect(refreshButtonBox!.height).toBeGreaterThanOrEqual(44);
    expect(refreshButtonBox!.width).toBeGreaterThanOrEqual(44);
    await waitForFiniteAnimations(dropdown);
    const refreshReceivesCenterTap = await refreshButton.evaluate((element) => {
      const rect = element.getBoundingClientRect();
      const target = document.elementFromPoint(
        rect.left + rect.width / 2,
        rect.top + rect.height / 2,
      );
      return target === element || (target instanceof Node && element.contains(target));
    });
    expect(refreshReceivesCenterTap).toBe(true);
    const refreshResponse = waitForHttp(
      testPage,
      "GET",
      new RegExp(`/api/v1/repositories/${seedData.repositoryId}/branches$`),
      { predicate: (response) => new URL(response.url()).searchParams.get("refresh") === "true" },
    );
    await refreshButton.tap({ timeout: 5_000 });
    expect((await refreshResponse).ok()).toBe(true);
    await expect(dropdown).toBeVisible();
    await expect(dropdown.getByRole("option", { name: /^origin\/main origin/ })).toBeVisible();

    const search = dropdown.getByPlaceholder("Search branches...");
    await search.fill("origin");
    await expect(dropdown.getByRole("option", { name: /^origin\/main origin/ })).toBeVisible();
    await expect(dropdown.getByRole("option", { name: /^main local/ })).toHaveCount(0);

    const dropdownBox = await dropdown.boundingBox();
    const viewport = testPage.viewportSize();
    expect(dropdownBox).not.toBeNull();
    expect(viewport).not.toBeNull();
    expect(dropdownBox!.x).toBeGreaterThanOrEqual(0);
    expect(dropdownBox!.y).toBeGreaterThanOrEqual(0);
    expect(dropdownBox!.x + dropdownBox!.width).toBeLessThanOrEqual(viewport!.width);
    expect(dropdownBox!.y + dropdownBox!.height).toBeLessThanOrEqual(viewport!.height);
    await assertNoDocumentHorizontalOverflow(testPage, "mobile repository-set editor");
  });

  test("confirms deletion inline without a second overlay", async ({
    testPage,
    apiClient,
    seedData,
  }) => {
    await testPage.setViewportSize({ width: 390, height: 844 });
    const setName = `Mobile settings set ${Date.now()}`;
    const created = await apiClient.createRepositorySet(seedData.workspaceId, setName, [
      seedData.repositoryId,
    ]);
    createdRepositorySetIds.add(created.id);

    await testPage.goto(`/settings/workspaces/${seedData.workspaceId}/repositories`);
    const row = testPage.getByTestId("repository-set-row");
    await expect(row).toContainText(setName);

    await row.getByTestId(`repository-set-delete-${created.id}`).tap();
    const inline = row.getByTestId("repository-set-delete-inline-confirmation");
    await expect(inline).toBeVisible();
    await expect(inline).toContainText(
      "The set is removed. Its repositories, and any task already using them, are not affected.",
    );
    await expect(testPage.getByTestId("repository-set-delete-confirm-popover")).toHaveCount(0);

    for (const control of [
      inline.getByTestId("repository-set-delete-confirm"),
      inline.getByRole("button", { name: "Cancel" }),
    ]) {
      const box = await control.boundingBox();
      expect(box).not.toBeNull();
      expect(box!.height).toBeGreaterThanOrEqual(44);
    }
    await assertNoDocumentHorizontalOverflow(testPage, "mobile repository-set confirmation");

    await inline.getByTestId("repository-set-delete-confirm").tap();
    await expect(testPage.getByTestId("repository-sets-empty")).toBeVisible();
    await expect
      .poll(async () => {
        const listed = await apiClient.listRepositorySets(seedData.workspaceId);
        return listed.repository_sets.some((entry) => entry.id === created.id);
      })
      .toBe(false);
  });
});
