import type { Page } from "@playwright/test";
import { randomUUID } from "node:crypto";
import fs from "node:fs";
import path from "node:path";
import type { TaskSession } from "@/lib/types/http";
import type { BootPayload } from "@/src/boot-payload";
import { expect, test } from "../../fixtures/test-base";
import type { ApiClient } from "../../helpers/api-client";
import { assertNoDescendantOverflowsRight } from "../../helpers/layout-assertions";
import { DatabaseSync } from "../../helpers/node-sqlite";
import { SessionPage } from "../../pages/session-page";
import { noticeTextContrast } from "./copilot-skill-budget-warning-helpers";

const REPLY = "This is a simple mock response for e2e testing.";
const FALLBACK = "Model fallback";
const ADVISORY = "Provider advisory";
const STARTUP_WARNING = "recorded with model";
const NOTICE_HISTORY_KEY = "kandev-e2e-startup-notice-history";

export function registerStartupModelNoticeScenario() {
  // @covers AC-AGENTS-ACP-SESSION-EVENTS-003.9
  test("hides a restored startup model warning before and after reload", async ({
    testPage,
    apiClient,
    seedData,
    backend,
  }) => {
    test.setTimeout(180_000);
    const traceFile = path.join(
      backend.tmpDir,
      `startup-model-warning-hidden-${randomUUID()}.jsonl`,
    );
    const releaseEnvironment = await backend.useEnv({
      E2E_MOCK_STARTUP_MODEL_WARNING: "hidden",
      E2E_MOCK_AGENT_ACP_TRACE_FILE: traceFile,
      E2E_MOCK_STARTUP_MODEL_WARNING_RELEASE: `${traceFile}.release`,
    });
    let taskId: string | undefined;
    try {
      const created = await createStartupModelTask(testPage, apiClient, seedData, {
        title: "Restored startup model warning",
        profileName: "Startup restored model",
        model: "mock-smart",
      });
      taskId = created.taskId;
      const session = new SessionPage(testPage);
      const chat = session.activeChat();
      const startupNotices = () =>
        chat.getByTestId("session-notice").filter({ hasText: STARTUP_WARNING });
      await expect(chat.getByText(REPLY, { exact: true })).toBeVisible({ timeout: 30_000 });
      await session.waitForChatIdle({ timeout: 20_000 });
      await expect(startupNotices()).toHaveCount(0);

      await backend.restart();
      await testPage.reload();
      await releaseStartupModelResponse(backend.tmpDir, created.sessionId, traceFile);
      await session.waitForLoad();
      await session.waitForChatIdle({ timeout: 90_000 });
      await expect(chat.getByText(/resumed agent mock/i)).toBeVisible({ timeout: 30_000 });
      await expect(startupNotices()).toHaveCount(0);
      await expect
        .poll(() => traceContainsStartupWarning(traceFile), { timeout: 30_000 })
        .toBe(true);
      expect(
        (await readStartupNoticeHistory(testPage)).filter((text) => text.includes(STARTUP_WARNING)),
      ).toEqual([]);

      await testPage.reload();
      await session.waitForLoad();
      await session.waitForChatIdle({ timeout: 60_000 });
      await expect(startupNotices()).toHaveCount(0);
      const notices = await testPage.evaluate((sessionId) => {
        const boot = (window as Window & { __KANDEV_BOOT_PAYLOAD__?: BootPayload })
          .__KANDEV_BOOT_PAYLOAD__;
        return (
          (boot?.entities?.sessions?.[sessionId] as TaskSession | undefined)?.session_notices ?? []
        );
      }, created.sessionId);
      expect(notices.filter((notice) => notice.title?.includes(STARTUP_WARNING))).toEqual([]);
    } finally {
      if (taskId) await apiClient.deleteTask(taskId).catch(() => undefined);
      await releaseEnvironment();
    }
  });

  // @covers AC-AGENTS-ACP-SESSION-EVENTS-003.10 AC-AGENTS-ACP-SESSION-EVENTS-003.11
  test("shows an unresolved startup model warning once across reload", async ({
    testPage,
    apiClient,
    seedData,
    backend,
  }) => {
    test.setTimeout(180_000);
    const traceFile = path.join(
      backend.tmpDir,
      `startup-model-warning-visible-${randomUUID()}.jsonl`,
    );
    const releaseEnvironment = await backend.useEnv({
      E2E_MOCK_STARTUP_MODEL_WARNING: "visible",
      E2E_MOCK_AGENT_ACP_TRACE_FILE: traceFile,
      E2E_MOCK_STARTUP_MODEL_WARNING_RELEASE: `${traceFile}.release`,
    });
    let taskId: string | undefined;
    try {
      const created = await createStartupModelTask(testPage, apiClient, seedData, {
        title: "Unresolved startup model warning",
        profileName: "Startup differing model",
        model: "mock-fast",
      });
      taskId = created.taskId;
      const session = new SessionPage(testPage);
      const chat = session.activeChat();
      await expect(chat.getByText(REPLY, { exact: true })).toBeVisible({ timeout: 30_000 });
      await session.waitForChatIdle({ timeout: 20_000 });

      await backend.restart();
      await testPage.reload();
      await releaseStartupModelResponse(backend.tmpDir, created.sessionId, traceFile);
      await session.waitForLoad();
      await session.waitForChatIdle({ timeout: 90_000 });
      await expect
        .poll(() => traceContainsStartupWarning(traceFile), { timeout: 30_000 })
        .toBe(true);
      const warning = chat.getByTestId("session-notice").filter({ hasText: STARTUP_WARNING });
      await expect(warning).toHaveCount(1, { timeout: 30_000 });
      expect(
        (await readStartupNoticeHistory(testPage)).filter((text) => text.includes(STARTUP_WARNING)),
      ).not.toEqual([]);
      await expect(warning.first()).toHaveAttribute("data-severity", "warning");
      await expect(warning.first()).toContainText("mock-smart");
      await assertNoDescendantOverflowsRight(warning.first(), "startup model warning");

      await testPage.reload();
      await session.waitForLoad();
      await session.waitForChatIdle({ timeout: 60_000 });
      await expect(
        chat.getByTestId("session-notice").filter({ hasText: STARTUP_WARNING }),
      ).toHaveCount(1);
    } finally {
      if (taskId) await apiClient.deleteTask(taskId).catch(() => undefined);
      await releaseEnvironment();
    }
  });
}

async function createStartupModelTask(
  testPage: Page,
  apiClient: ApiClient,
  seedData: { workspaceId: string; workflowId: string; startStepId: string; repositoryId: string },
  input: { title: string; profileName: string; model: string },
): Promise<{ taskId: string; sessionId: string }> {
  const { agents } = await apiClient.listAgents();
  const agent = agents.find((item) => item.id === "mock-agent") ?? agents[0];
  const profile = await apiClient.createAgentProfile(agent.id, input.profileName, {
    model: input.model,
    auto_approve: true,
  });
  const task = await apiClient.createTaskWithAgent(seedData.workspaceId, input.title, profile.id, {
    description: "/e2e:simple-message",
    workflow_id: seedData.workflowId,
    workflow_step_id: seedData.startStepId,
    repository_ids: [seedData.repositoryId],
  });
  if (!task.session_id) throw new Error("startup model task has no session ID");
  await installStartupNoticeHistory(testPage);
  await testPage.goto(`/t/${task.id}`);
  const session = new SessionPage(testPage);
  await session.waitForLoad();
  return { taskId: task.id, sessionId: task.session_id };
}

async function installStartupNoticeHistory(page: Page): Promise<void> {
  await page.addInitScript((key) => {
    const read = (): string[] => {
      try {
        const raw = sessionStorage.getItem(key);
        return raw ? (JSON.parse(raw) as string[]) : [];
      } catch {
        return [];
      }
    };
    const history = read();
    const record = () => {
      let changed = false;
      document
        .querySelectorAll<HTMLElement>('[data-testid="session-notice"]')
        .forEach((element) => {
          const text = element.textContent?.trim() ?? "";
          if (text && !history.includes(text)) {
            history.push(text);
            changed = true;
          }
        });
      if (changed) sessionStorage.setItem(key, JSON.stringify(history));
    };
    const start = () => {
      record();
      new MutationObserver(record).observe(document.documentElement, {
        subtree: true,
        childList: true,
        characterData: true,
      });
    };
    if (document.documentElement) start();
    else document.addEventListener("DOMContentLoaded", start, { once: true });
  }, NOTICE_HISTORY_KEY);
}

async function readStartupNoticeHistory(page: Page): Promise<string[]> {
  return page.evaluate((key) => {
    try {
      return JSON.parse(sessionStorage.getItem(key) ?? "[]") as string[];
    } catch {
      return [];
    }
  }, NOTICE_HISTORY_KEY);
}

async function releaseStartupModelResponse(tmpDir: string, sessionId: string, traceFile: string) {
  // The provider must wait for the warning to enter this session's startup window.
  const db = new DatabaseSync(path.join(tmpDir, "kandev.db"), { readOnly: true });
  try {
    const pending = db.prepare(
      "SELECT visibility FROM task_session_notices WHERE session_id = ? AND pending_recorded_model = ?",
    );
    await expect
      .poll(() => pending.get(sessionId, "mock-smart")?.visibility, {
        intervals: [50, 100, 200],
        timeout: 10_000,
        message: "Waiting for the restored session's model warning before confirming its model",
      })
      .toBe("pending");
  } finally {
    db.close();
    fs.writeFileSync(`${traceFile}.release`, "");
  }
}

function traceContainsStartupWarning(traceFile: string): boolean {
  try {
    return fs.readFileSync(traceFile, "utf8").includes('"event":"startup_model_warning"');
  } catch {
    return false;
  }
}

export function registerSessionNoticeScenario() {
  test("keeps independent session notices ahead of the reply across reload", async ({
    testPage,
    apiClient,
    seedData,
    backend,
  }) => {
    test.setTimeout(120_000);
    const releaseEnvironment = await backend.useEnv({ E2E_MOCK_SESSION_NOTICES: "true" });
    let taskId: string | undefined;
    try {
      const task = await apiClient.createTaskWithAgent(
        seedData.workspaceId,
        "Provider session notices",
        seedData.agentProfileId,
        {
          description: "/e2e:simple-message",
          workflow_id: seedData.workflowId,
          workflow_step_id: seedData.startStepId,
          repository_ids: [seedData.repositoryId],
        },
      );
      taskId = task.id;
      if (!task.session_id) throw new Error("notice fixture has no session ID");
      const sessionId = task.session_id;
      await testPage.goto(`/t/${taskId}`);
      const session = new SessionPage(testPage);
      await session.waitForLoad();
      const chat = session.activeChat();
      const notices = chat.getByTestId("session-notice");
      const reply = chat.getByText(REPLY, { exact: true });

      await expect(notices.or(reply)).toHaveText([
        /Model fallback/,
        /Model fallback/,
        ADVISORY,
        REPLY,
      ]);
      await expect(notices.nth(2)).toHaveAttribute("data-severity", "error");
      await expect(notices.first()).toContainText("<notice>");
      await expect(notices.first().locator("notice")).toHaveCount(0);
      await assertNoDescendantOverflowsRight(notices.first(), "session notice");
      await expect
        .poll(() => noticeTextContrast(notices.first().locator("p").last()))
        .toBeGreaterThanOrEqual(4.5);
      await session.waitForChatIdle();
      expect((await apiClient.listSessionTurns(sessionId)).turns).toHaveLength(1);
      const { messages } = await apiClient.listSessionMessages(sessionId);
      expect(messages.some((message) => [FALLBACK, ADVISORY].includes(message.content))).toBe(
        false,
      );

      await testPage.reload();
      const bootTitles = await testPage.evaluate((id) => {
        const boot = (window as Window & { __KANDEV_BOOT_PAYLOAD__?: BootPayload })
          .__KANDEV_BOOT_PAYLOAD__;
        const session = boot?.entities?.sessions?.[id] as TaskSession | undefined;
        return session?.session_notices?.map((notice) => notice.title);
      }, sessionId);
      expect(bootTitles).toEqual([FALLBACK, FALLBACK, ADVISORY]);
      await session.waitForLoad();
      await expect(notices.or(reply)).toHaveText([
        /Model fallback/,
        /Model fallback/,
        ADVISORY,
        REPLY,
      ]);
      await expect(await session.composerReady()).toBeVisible();
    } finally {
      if (taskId) await apiClient.deleteTask(taskId).catch(() => undefined);
      await releaseEnvironment();
    }
  });
}
