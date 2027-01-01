import { test, expect } from "../../fixtures/test-base";
import type { Page } from "@playwright/test";
import { assertNoDocumentHorizontalOverflow } from "../../helpers/layout-assertions";
import { seedTaskWithLinkedGitLabMRs } from "../../helpers/gitlab";
import { SessionPage } from "../../pages/session-page";

const repositoryOwner = "e2e-phone-owner";
const repositoryName =
  "agent-orchestrator-with-a-deliberately-long-name-for-phone-truncation-check";
const repositoryBrowserUrl = `https://github.com/${repositoryOwner}/${repositoryName}`;
const taskTitle = "Explain agent connections on a phone";

type WebSocketFrame = {
  action?: unknown;
  id?: unknown;
  payload?: unknown;
  type?: unknown;
};

async function addRemoteExecutorStatus(page: Page) {
  const statusRequests = new Set<string>();
  await page.routeWebSocket(/\/ws$/, (socket) => {
    const server = socket.connectToServer();
    socket.onMessage((message) => {
      if (typeof message === "string") {
        for (const part of message.split("\n")) {
          try {
            const frame = JSON.parse(part) as WebSocketFrame;
            if (
              frame.type === "request" &&
              frame.action === "task.session.status" &&
              typeof frame.id === "string"
            ) {
              statusRequests.add(frame.id);
            }
          } catch {
            // Ignore non-JSON WebSocket frames.
          }
        }
      }
      server.send(message);
    });
    server.onMessage((message) => {
      if (typeof message !== "string") {
        socket.send(message);
        return;
      }
      const rewritten = message
        .split("\n")
        .map((part) => {
          try {
            const frame = JSON.parse(part) as WebSocketFrame;
            if (
              frame.type !== "response" ||
              typeof frame.id !== "string" ||
              !statusRequests.delete(frame.id) ||
              typeof frame.payload !== "object" ||
              frame.payload === null
            ) {
              return part;
            }
            return JSON.stringify({
              ...frame,
              payload: {
                ...frame.payload,
                is_remote_executor: true,
                executor_type: "sprites",
                executor_name: "Remote test runner",
                remote_name: "Remote test runner",
                remote_state: "running",
                remote_checked_at: new Date().toISOString(),
              },
            });
          } catch {
            return part;
          }
        })
        .join("\n");
      socket.send(rewritten);
    });
  });
}

async function expectCenterIsReachable(locator: ReturnType<Page["locator"]>, label: string) {
  const result = await locator.evaluate((element) => {
    const bounds = element.getBoundingClientRect();
    const hit = document.elementFromPoint(
      bounds.left + bounds.width / 2,
      bounds.top + bounds.height / 2,
    );
    return {
      receivesPointer: hit === element || (hit !== null && element.contains(hit)),
      bounds: { left: bounds.left, right: bounds.right, width: bounds.width },
      viewportWidth: document.documentElement.clientWidth,
      hit: hit
        ? {
            tagName: hit.tagName,
            testId: hit.getAttribute("data-testid"),
            className: typeof hit.className === "string" ? hit.className : "svg",
          }
        : null,
    };
  });
  expect(result.receivesPointer, `${label} center is covered: ${JSON.stringify(result)}`).toBe(
    true,
  );
}

test.describe("Mobile task topbar remote repository", () => {
  // @covers AC-UI-MOBILE-TASK-CHROME-002.9, AC-UI-REMOTE-REPO-TOPBAR-001.5
  test("keeps the task context usable for a remote repository task", async ({
    testPage,
    apiClient,
    seedData,
    prCapture,
  }) => {
    const task = await apiClient.createTask(seedData.workspaceId, taskTitle, {
      workflow_id: seedData.workflowId,
      workflow_step_id: seedData.startStepId,
      repositories: [
        {
          remote_url: `${repositoryBrowserUrl}.git`,
          provider: "github",
          provider_owner: repositoryOwner,
          provider_name: repositoryName,
        },
      ],
    });

    await testPage.goto(`/t/${task.id}`);

    const taskPicker = testPage.getByTestId("mobile-task-picker-trigger");
    const identity = testPage.getByTestId("mobile-task-identity");
    await expect(taskPicker).toContainText(taskTitle);
    await expect(identity).not.toContainText(repositoryName);
    await expect(identity.getByRole("link", { name: /GitHub repository/ })).toHaveCount(0);
    await expectCenterIsReachable(taskPicker, "Task context");
    await assertNoDocumentHorizontalOverflow(testPage, "remote repository task topbar");

    await prCapture.screenshot("task-topbar-remote-repository-mobile", {
      caption: "The task title stays visible when the task has a long remote repository name.",
    });
    await taskPicker.tap();
    const context = testPage.getByTestId("mobile-task-context-drawer");
    await expect(context).toBeVisible();
    await expect(context).toContainText(taskTitle);
    await context.getByTestId("mobile-context-switch-task").tap();
    await expect(testPage.getByRole("dialog", { name: "Tasks" })).toBeVisible();
  });

  test("keeps topbar actions reachable at 320px with a linked MR, forwarding, and remote executor", async ({
    testPage,
    apiClient,
    seedData,
  }) => {
    test.setTimeout(180_000);
    await testPage.setViewportSize({ width: 320, height: 800 });
    await addRemoteExecutorStatus(testPage);
    const taskId = await seedTaskWithLinkedGitLabMRs(
      apiClient,
      {
        workspaceId: seedData.workspaceId,
        repositoryId: seedData.repositoryId,
        agentProfileId: seedData.agentProfileId,
        workflowId: seedData.workflowId,
        startStepId: seedData.startStepId,
      },
      "Narrow action-rich phone header",
      [191],
      "Narrow header MR",
    );

    await testPage.goto(`/t/${taskId}`);
    const session = new SessionPage(testPage);
    await session.waitForLoad();
    const taskPicker = testPage.getByTestId("mobile-task-picker-trigger");
    const taskCloud = testPage.getByTestId("executor-settings-button");
    await expect(taskCloud).toBeVisible();
    await expectCenterIsReachable(taskCloud, "Remote executor");

    const navigation = testPage.getByTestId("app-nav-sheet");
    const mergeRequestButton = testPage.getByTestId("mr-topbar-button");
    const header = testPage.getByTestId("mobile-task-identity").locator("xpath=ancestor::header");
    const isCompact = async () => (await header.getAttribute("data-compact")) === "true";
    await expect
      .poll(async () => (await isCompact()) || (await mergeRequestButton.isVisible()))
      .toBe(true);
    if (await isCompact()) await testPage.getByTestId("app-nav-trigger").tap();
    await expect(mergeRequestButton).toBeVisible();
    await mergeRequestButton.tap({ trial: true });
    await expectCenterIsReachable(mergeRequestButton, "Merge request");
    await mergeRequestButton.tap();
    const review = testPage.getByRole("menuitem", { name: /Review .*!191$/ });
    await expect(review).toBeVisible();
    await review.tap();
    await expect(testPage.getByTestId("mr-detail-panel").last()).toBeVisible();
    await expect(navigation).toBeHidden();

    await session.mobilePanels.tap();
    await expect(session.mobilePortForwardingOpen).toBeEnabled();
    await session.mobilePortForwardingOpen.tap();
    await expect(session.portForwardButton).toBeHidden();
    await expect(session.portForwardDialog).toBeVisible();
    await session.portForwardDialog.getByRole("button", { name: "Close" }).tap();
    await expect(session.portForwardDialog).toBeHidden();
    await expect(session.mobilePortForwardingOpen).toBeHidden();

    await expect(taskPicker).toContainText("Narrow action-rich phone header");
    const taskPickerBox = await taskPicker.boundingBox();
    expect(taskPickerBox).not.toBeNull();
    expect(taskPickerBox!.width).toBeGreaterThanOrEqual(44);
    await expectCenterIsReachable(taskPicker, "Task context");
    await assertNoDocumentHorizontalOverflow(testPage, "action-rich 320px task topbar");

    await taskPicker.tap();
    await expect(testPage.getByTestId("mobile-task-context-drawer")).toBeVisible();
  });
});
