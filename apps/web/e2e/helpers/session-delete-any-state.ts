import { expect } from "@playwright/test";
import type { SessionPage } from "../pages/session-page";
import type { ApiClient } from "./api-client";
import type { SessionShutdownScenario } from "./session-removal";

async function readExecution(api: ApiClient, sessionId: string) {
  const { session } = await api.getTaskSession(sessionId);
  const row = session as typeof session & { agent_execution_id?: string };
  return { state: row.state, executionId: row.agent_execution_id ?? "" };
}

/**
 * Restart the backend so the live session needs a resume, then focus it and
 * wait until a new execution owns the session.
 */
export async function resumeByFocusing(
  backend: { restart: () => Promise<void> },
  api: ApiClient,
  sessionId: string,
  focus: () => Promise<void>,
): Promise<void> {
  const before = await readExecution(api, sessionId);
  expect(before.executionId).not.toBe("");
  await backend.restart();
  await focus();
  await expect
    .poll(
      async () => {
        const now = await readExecution(api, sessionId);
        return (
          now.state === "WAITING_FOR_INPUT" &&
          now.executionId !== "" &&
          now.executionId !== before.executionId
        );
      },
      { timeout: 60_000, message: "Focusing the session starts a new execution" },
    )
    .toBe(true);
}

/** Start a turn that outlasts the test, so deletion meets a working agent. */
export async function startLongTurn(
  session: SessionPage,
  api: ApiClient,
  sessionId: string,
): Promise<void> {
  await session.sendMessage("/slow 120s");
  await expect
    .poll(async () => (await readExecution(api, sessionId)).state, { timeout: 30_000 })
    .toBe("RUNNING");
}

/** Only the live session is removed from the task. */
export async function expectSessionDeleted(
  api: ApiClient,
  fixture: SessionShutdownScenario,
): Promise<void> {
  await expect
    .poll(
      async () =>
        (await api.listTaskSessions(fixture.task.id)).sessions.map((row) => row.id).sort(),
      { timeout: 30_000 },
    )
    .toEqual([fixture.deletableId, fixture.survivorId].sort());
}
