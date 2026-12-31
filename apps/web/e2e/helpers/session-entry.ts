import type { Page } from "@playwright/test";

/** Record a device's initial task-session choice before entry routing runs. */
export async function rememberSessionForEntry(
  page: Page,
  taskId: string,
  sessionId: string,
): Promise<void> {
  await page.addInitScript(
    ({ taskId, sessionId }) => {
      const key = `kandev.task.last-session-v1.${taskId}`;
      if (!localStorage.getItem(key)) localStorage.setItem(key, JSON.stringify(sessionId));
    },
    { taskId, sessionId },
  );
}
