import fs from "node:fs";
import path from "node:path";
import { test, expect } from "../../fixtures/test-base";
import { createStandardProfile } from "../../helpers/git-helper";
import { SessionPage } from "../../pages/session-page";

const FILE_COUNT = 40;

function writeFiles(repositoryPath: string, round: number) {
  for (let index = 0; index < FILE_COUNT; index++) {
    const file = path.join(repositoryPath, "src", `module-${String(index).padStart(2, "0")}.ts`);
    fs.mkdirSync(path.dirname(file), { recursive: true });
    fs.writeFileSync(file, `export const value = ${index};\n`.repeat(round));
  }
}

test.describe("Changes panel git refresh", () => {
  test.describe.configure({ retries: 0, timeout: 120_000 });

  test.afterEach(({ seedData }) => {
    fs.rmSync(path.join(seedData.repositoryPath, "src"), { recursive: true, force: true });
  });

  // A git status update gives the timeline new rows and re-reads membership. Neither may read
  // layout from the scroll owner while the listed rows keep their place.
  test("updates listed files without reading layout from the scroll owner", async ({
    testPage,
    apiClient,
    seedData,
  }) => {
    writeFiles(seedData.repositoryPath, 1);
    const profile = await createStandardProfile(apiClient, "Git Refresh Layout");
    const task = await apiClient.createTaskWithAgent(
      seedData.workspaceId,
      "Git Refresh Layout",
      profile.id,
      {
        description: 'e2e:message("working")\ne2e:delay(90000)',
        workflow_id: seedData.workflowId,
        workflow_step_id: seedData.startStepId,
        repository_ids: [seedData.repositoryId],
      },
    );
    await testPage.goto(`/t/${task.id}`);
    const session = new SessionPage(testPage);
    await session.waitForLoad();
    await session.clickTab("Changes");
    const firstRow = testPage.getByTestId("file-row-src-module-00.ts");
    await expect(firstRow.getByText("+1", { exact: true })).toBeVisible({ timeout: 30_000 });

    await testPage.getByTestId("changes-panel-scroll-owner").evaluate((owner) => {
      const reads = { count: 0 };
      const state = window as unknown as {
        __scrollOwnerReads: typeof reads;
        __instrumentedScrollOwner: Element;
      };
      state.__scrollOwnerReads = reads;
      state.__instrumentedScrollOwner = owner;
      const height = Object.getOwnPropertyDescriptor(Element.prototype, "scrollHeight")!;
      Object.defineProperty(owner, "scrollHeight", {
        configurable: true,
        get() {
          reads.count++;
          return height.get!.call(this);
        },
      });
      const rect = owner.getBoundingClientRect.bind(owner);
      owner.getBoundingClientRect = () => {
        reads.count++;
        return rect();
      };
    });

    writeFiles(seedData.repositoryPath, 2);
    await expect(firstRow.getByText("+2", { exact: true })).toBeVisible({ timeout: 30_000 });

    const result = await testPage.evaluate(() => {
      const state = window as unknown as {
        __scrollOwnerReads: { count: number };
        __instrumentedScrollOwner: Element;
      };
      return {
        reads: state.__scrollOwnerReads.count,
        ownerIsLive:
          document.querySelector('[data-testid="changes-panel-scroll-owner"]') ===
          state.__instrumentedScrollOwner,
      };
    });
    expect(result.ownerIsLive).toBe(true);
    expect(result.reads).toBe(0);
  });
});
