import { expect, type Browser, type Page } from "@playwright/test";
import type { BackendContext } from "../../fixtures/backend";
import { openTaskSession } from "../../helpers/session";
import { setupSharedSecretUsers, type SharedSetup } from "../auth/shared-secrets-helpers";
import {
  captureEnvironmentSurface,
  expectNoHorizontalOverflow,
  openDesktopEnvironmentPanel,
  openPhoneEnvironmentPanel,
} from "./task-environment-panel-helpers";

const SLOT_KEY = "E2E_FRESH_SLOT_TOKEN";
const SECRET_A_VALUE = "E2E_SLOT_A_VALUE_SENTINEL";
const SECRET_B_VALUE = "E2E_SLOT_B_VALUE_SENTINEL";
const SECRET_B_ROTATED = "E2E_SLOT_B_ROTATED_VALUE_SENTINEL";

type SlotView = {
  slot_id: string;
  profile_kind: string;
  profile_id: string;
  key: string;
  revision: number;
  secret_id?: string;
  state: string;
};

type SlotFixture = {
  setup: SharedSetup;
  taskId: string;
  sessionId: string;
  environmentId: string;
  workspaceId: string;
  repositoryId: string;
  executorProfileId: string;
  agentProfileId: string;
  workflowId: string;
  workflowStepId: string;
  slotId: string;
  secretA: { id: string; value: string };
  secretB: { id: string; value: string };
  revision: number;
  profileId: string;
};

type ObservedSecretEvent = { payload: Record<string, unknown> };

function observeSecretWire(page: Page, events: ObservedSecretEvent[], rawFrames: string[]) {
  page.on("websocket", (socket) => {
    const inspect = (payload: string | Buffer) => {
      if (typeof payload !== "string") return;
      for (const part of payload.split("\n")) {
        if (!part) continue;
        rawFrames.push(part);
        try {
          const frame = JSON.parse(part) as {
            action?: unknown;
            type?: unknown;
            payload?: unknown;
          };
          if (frame.action !== "secret.changed") continue;
          events.push({
            payload:
              frame.payload && typeof frame.payload === "object"
                ? (frame.payload as Record<string, unknown>)
                : {},
          });
        } catch {
          // Non-JSON frames are outside the notification contract.
        }
      }
    };
    socket.on("framereceived", (frame) => inspect(frame.payload));
    socket.on("framesent", (frame) => inspect(frame.payload));
  });
}

async function requestJson<T>(
  response: { ok(): boolean; text(): Promise<string>; json(): Promise<unknown> },
  label: string,
): Promise<T> {
  expect(response.ok(), `${label}: ${await response.text()}`).toBe(true);
  return (await response.json()) as T;
}

async function listSlots(setup: SharedSetup, workspaceId: string): Promise<SlotView[]> {
  const response = await setup.owner.request.get(
    `${setup.baseUrl}/api/v1/workspaces/${workspaceId}/profile-secret-bindings`,
  );
  const body = await requestJson<{ slots: SlotView[] }>(response, "list profile secret slots");
  return body.slots;
}

async function patchSlot(fixture: SlotFixture, secretId: string): Promise<number> {
  const response = await fixture.setup.owner.request.patch(
    `${fixture.setup.baseUrl}/api/v1/workspaces/${fixture.workspaceId}/profile-secret-bindings`,
    {
      data: {
        bindings: [
          {
            slot_id: fixture.slotId,
            profile_kind: "executor",
            profile_id: fixture.executorProfileId,
            secret_id: secretId,
            expected_revision: fixture.revision,
          },
        ],
      },
    },
  );
  const body = await requestJson<{ slots: SlotView[] }>(response, "patch profile secret slot");
  const updated = body.slots.find((slot) => slot.slot_id === fixture.slotId);
  expect(updated).toBeDefined();
  fixture.revision = updated!.revision;
  return fixture.revision;
}

async function createSlotFixture(setup: SharedSetup, title: string): Promise<SlotFixture> {
  const headers = { "X-Kandev-Interim-Settings-Interlock": setup.interlock };
  const base = setup.baseUrl;
  const workspaceId = setup.workspaceId;

  const repoResponse = await setup.owner.request.post(
    `${base}/api/v1/workspaces/${workspaceId}/repositories`,
    {
      headers,
      data: {
        name: `${title} repository`,
        source_type: "local",
        local_path: setup.repositoryPath,
        default_branch: "main",
        secret_bindings: [],
      },
    },
  );
  const repository = await requestJson<{ id: string }>(repoResponse, "create repository");

  const createSecret = async (name: string, value: string) => {
    const response = await setup.owner.request.post(`${base}/api/v1/secrets`, {
      headers,
      data: {
        name,
        value,
        scope: "workspace",
        workspace_id: workspaceId,
        owner_kind: "workspace",
        use_policy: "collaborators",
      },
    });
    return requestJson<{ id: string }>(response, `create secret ${name}`);
  };
  const secretA = { ...(await createSecret(`${title} A`, SECRET_A_VALUE)), value: SECRET_A_VALUE };
  const secretB = { ...(await createSecret(`${title} B`, SECRET_B_VALUE)), value: SECRET_B_VALUE };

  const executorsResponse = await setup.owner.request.get(`${base}/api/v1/executors`);
  const { executors } = await requestJson<{
    executors: { id: string; type: string }[];
  }>(executorsResponse, "list executors");
  const targetExecutor =
    executors.find((executor) => executor.type === "worktree") ??
    executors.find((executor) => executor.type === "local") ??
    executors[0];
  expect(targetExecutor).toBeDefined();
  const profileResponse = await setup.owner.request.post(
    `${base}/api/v1/executors/${targetExecutor!.id}/profiles`,
    {
      headers,
      data: {
        name: `${title} profile`,
        env_vars: [{ key: SLOT_KEY, workspace_provided: true }],
      },
    },
  );
  const profile = await requestJson<{ id: string }>(profileResponse, "create executor profile");

  await expect
    .poll(async () =>
      (await listSlots(setup, workspaceId)).some((slot) => slot.profile_id === profile.id),
    )
    .toBe(true);
  const slot = (await listSlots(setup, workspaceId)).find(
    (candidate) => candidate.profile_id === profile.id && candidate.key === SLOT_KEY,
  );
  expect(slot).toBeDefined();

  const templatesResponse = await setup.owner.request.get(`${base}/api/v1/workflow/templates`);
  const { templates } = await requestJson<{ templates: { id: string }[] }>(
    templatesResponse,
    "workflow templates",
  );
  const template = templates[0];
  expect(template).toBeDefined();
  const workflowResponse = await setup.owner.request.post(`${base}/api/v1/workflows`, {
    headers,
    data: {
      workspace_id: workspaceId,
      name: `${title} workflow`,
      workflow_template_id: template!.id,
    },
  });
  const workflow = await requestJson<{ id: string }>(workflowResponse, "create workflow");
  const stepsResponse = await setup.owner.request.get(
    `${base}/api/v1/workflows/${workflow.id}/workflow/steps`,
  );
  const { steps } = await requestJson<{
    steps: { id: string; is_start_step?: boolean; position: number }[];
  }>(stepsResponse, "workflow steps");
  const startStep =
    steps.find((step) => step.is_start_step) ??
    [...steps].sort((left, right) => left.position - right.position)[0];
  expect(startStep).toBeDefined();

  const agentsResponse = await setup.owner.request.get(`${base}/api/v1/agents`);
  const { agents } = await requestJson<{
    agents: { id: string; name: string }[];
  }>(agentsResponse, "list agents");
  const mockAgent = agents.find((agent) => agent.name === "mock-agent") ?? agents[0];
  expect(mockAgent).toBeDefined();
  const agentProfileResponse = await setup.owner.request.post(
    `${base}/api/v1/agents/${mockAgent!.id}/profiles`,
    {
      headers,
      data: { name: `${title} agent profile`, model: "mock-fast", auto_approve: true },
    },
  );
  const agentProfile = await requestJson<{ id: string }>(
    agentProfileResponse,
    "create agent profile",
  );

  const fixture: SlotFixture = {
    setup,
    taskId: "",
    sessionId: "",
    environmentId: "",
    workspaceId,
    repositoryId: repository.id,
    executorProfileId: profile.id,
    agentProfileId: agentProfile.id,
    workflowId: workflow.id,
    workflowStepId: startStep!.id,
    slotId: slot!.slot_id,
    secretA,
    secretB,
    revision: slot!.revision,
    profileId: profile.id,
  };
  fixture.revision = await patchSlot(fixture, secretA.id);

  const taskResponse = await setup.owner.request.post(`${base}/api/v1/tasks`, {
    data: {
      workspace_id: workspaceId,
      workflow_id: workflow.id,
      workflow_step_id: startStep!.id,
      title,
      description: "/e2e:simple-message",
      agent_profile_id: agentProfile!.id,
      executor_profile_id: profile.id,
      repositories: [{ repository_id: repository.id }],
      start_agent: true,
    },
  });
  const task = await requestJson<{ id: string; session_id?: string }>(
    taskResponse,
    "create slot freshness task",
  );
  fixture.taskId = task.id;
  let sessionId = task.session_id ?? "";
  if (!sessionId) {
    await expect
      .poll(async () => {
        const sessionsResponse = await setup.owner.request.get(
          `${base}/api/v1/tasks/${task.id}/sessions`,
        );
        if (!sessionsResponse.ok()) return "";
        const { sessions } = (await sessionsResponse.json()) as {
          sessions: { id: string }[];
        };
        return sessions[0]?.id ?? "";
      })
      .not.toBe("");
    const sessionsResponse = await setup.owner.request.get(
      `${base}/api/v1/tasks/${task.id}/sessions`,
    );
    const { sessions } = (await sessionsResponse.json()) as { sessions: { id: string }[] };
    sessionId = sessions[0]!.id;
  }
  fixture.sessionId = sessionId;
  await expect
    .poll(
      async () => {
        const response = await setup.owner.request.get(`${base}/api/v1/task-sessions/${sessionId}`);
        if (!response.ok()) return "missing";
        const { session } = (await response.json()) as { session: { state: string } };
        return session.state;
      },
      { timeout: 90_000 },
    )
    .toMatch(/WAITING_FOR_INPUT|COMPLETED|FAILED|CANCELLED/);
  await expect
    .poll(async () => {
      const response = await setup.owner.request.get(`${base}/api/v1/tasks/${task.id}/environment`);
      if (!response.ok()) return "";
      const environment = (await response.json()) as { id?: string; status?: string };
      return environment.id && environment.status === "ready" ? environment.id : "";
    })
    .not.toBe("");
  const environmentResponse = await setup.owner.request.get(
    `${base}/api/v1/tasks/${task.id}/environment`,
  );
  const environment = await requestJson<{ id: string }>(environmentResponse, "task environment");
  fixture.environmentId = environment.id;
  return fixture;
}

async function wsRequestInPage<T>(
  page: Page,
  action: string,
  payload: Record<string, unknown>,
  timeoutMs = 60_000,
): Promise<T> {
  return page.evaluate(
    ({ action, payload, timeoutMs }) =>
      new Promise<T>((resolve, reject) => {
        const ws = new WebSocket(
          `${location.protocol === "https:" ? "wss" : "ws"}://${location.host}/ws`,
        );
        const id = `slot-freshness-${Date.now()}-${Math.random().toString(36).slice(2, 8)}`;
        const timer = setTimeout(() => {
          ws.close();
          reject(new Error(`ws request ${action} timed out`));
        }, timeoutMs);
        ws.addEventListener("open", () => {
          ws.send(
            JSON.stringify({
              id,
              type: "request",
              action,
              payload,
              timestamp: new Date().toISOString(),
            }),
          );
        });
        ws.addEventListener("message", (event) => {
          const text = typeof event.data === "string" ? event.data : String(event.data);
          for (const part of text.split("\n")) {
            if (!part) continue;
            const message = JSON.parse(part) as {
              id?: string;
              type?: string;
              payload?: { message?: string };
            };
            if (message.id !== id) continue;
            clearTimeout(timer);
            ws.close();
            if (message.type === "error") {
              reject(new Error(message.payload?.message ?? `ws request ${action} failed`));
            } else {
              resolve(message.payload as T);
            }
          }
        });
        ws.addEventListener("error", () => {
          clearTimeout(timer);
          reject(new Error(`ws request ${action} failed`));
        });
      }),
    { action, payload, timeoutMs },
  );
}

async function waitForSessionSettled(setup: SharedSetup, sessionId: string) {
  await expect
    .poll(
      async () => {
        const response = await setup.owner.request.get(
          `${setup.baseUrl}/api/v1/task-sessions/${sessionId}`,
        );
        if (!response.ok()) return "missing";
        const { session } = (await response.json()) as { session: { state: string } };
        return session.state;
      },
      { timeout: 90_000 },
    )
    .toMatch(/WAITING_FOR_INPUT|COMPLETED/);
}

async function freshProvision(page: Page, fixture: SlotFixture): Promise<void> {
  const resetResponse = await fixture.setup.owner.request.post(
    `${fixture.setup.baseUrl}/api/v1/tasks/${fixture.taskId}/environment/reset`,
    { data: {} },
  );
  expect(resetResponse.ok(), await resetResponse.text()).toBe(true);
  const launched = await wsRequestInPage<{ session_id?: string }>(page, "session.launch", {
    task_id: fixture.taskId,
    agent_profile_id: fixture.agentProfileId,
    executor_profile_id: fixture.executorProfileId,
    workflow_step_id: fixture.workflowStepId,
    prompt: "/e2e:simple-message",
  });
  expect(launched.session_id, "fresh launch must create a session").toBeTruthy();
  fixture.sessionId = launched.session_id!;
  await waitForSessionSettled(fixture.setup, fixture.sessionId);
  await expect
    .poll(async () => {
      const response = await fixture.setup.owner.request.get(
        `${fixture.setup.baseUrl}/api/v1/tasks/${fixture.taskId}/environment`,
      );
      if (!response.ok()) return "";
      const environment = (await response.json()) as { id?: string; status?: string };
      return environment.id && environment.status === "ready" ? environment.id : "";
    })
    .not.toBe("");
  await openTaskSession(page, fixture.taskId);
}

async function rotateSecretB(fixture: SlotFixture): Promise<void> {
  const response = await fixture.setup.owner.request.put(
    `${fixture.setup.baseUrl}/api/v1/secrets/${fixture.secretB.id}?workspace_id=${fixture.workspaceId}`,
    {
      headers: { "X-Kandev-Interim-Settings-Interlock": fixture.setup.interlock },
      data: { value: SECRET_B_ROTATED },
    },
  );
  expect(response.ok(), await response.text()).toBe(true);
}

async function cleanupFixture(fixture: SlotFixture | undefined): Promise<void> {
  if (!fixture) return;
  const setup = fixture.setup;
  const headers = { "X-Kandev-Interim-Settings-Interlock": setup.interlock };
  await setup.owner.request
    .delete(`${setup.baseUrl}/api/v1/tasks/${fixture.taskId}?discard_worktree_changes=true`, {
      headers,
    })
    .catch(() => undefined);
  await setup.owner.request
    .delete(`${setup.baseUrl}/api/v1/executor-profiles/${fixture.executorProfileId}`, { headers })
    .catch(() => undefined);
  for (const secret of [fixture.secretA, fixture.secretB]) {
    await setup.owner.request
      .delete(
        `${setup.baseUrl}/api/v1/secrets/${secret.id}?workspace_id=${fixture.workspaceId}&force=true`,
        { headers },
      )
      .catch(() => undefined);
  }
}

function captureSuffix(retry: number): string | undefined {
  return retry ? `retry-${retry}` : undefined;
}

async function openPanel(page: Page, mobile: boolean) {
  if (mobile) return openPhoneEnvironmentPanel(page);
  const existing = page.getByTestId("environment-panel");
  return (await existing.isVisible()) ? existing : openDesktopEnvironmentPanel(page);
}

async function expectBodyHides(page: Page, forbidden: string[]): Promise<void> {
  const body = page.locator("body");
  for (const text of forbidden) {
    await expect(body).not.toContainText(text);
  }
}

async function expectPendingCause(
  panel: Awaited<ReturnType<typeof openPanel>>,
  cause: string,
): Promise<void> {
  const keyRow = panel
    .getByTestId("env-apply-notice")
    .getByTestId("env-apply-notice-key")
    .filter({ hasText: SLOT_KEY })
    .locator("xpath=..");
  await expect(keyRow.getByTestId("env-apply-notice-key-change")).toHaveAttribute(
    "data-cause",
    cause,
  );
}

async function expectVerifiedCurrent(
  page: Page,
  panel: Awaited<ReturnType<typeof openPanel>>,
): Promise<void> {
  // An unknown read is not re-checked on its own; re-requesting it through the
  // panel's Retry action is the path that reaches the verified current state.
  await expect(async () => {
    const status = panel.getByTestId("env-pending-status");
    if ((await status.getAttribute("data-status")) === "unknown") {
      await panel.getByRole("button", { name: "Retry", exact: true }).click();
    }
    await expect(status).toHaveAttribute("data-status", "current");
  }).toPass({ timeout: 15_000 });
  await expect(page.getByTestId("env-chat-warning")).toHaveCount(0);
}

async function editSlotFromAnotherClient(
  page: Page,
  fixture: SlotFixture,
  mobile: boolean,
  retry: number,
) {
  await patchSlot(fixture, fixture.secretB.id);
  const warning = page.getByTestId("env-chat-warning");
  await expect(warning).toHaveCount(1);
  await expect(warning).toHaveAttribute("role", "status");
  await expect(
    warning.getByRole("button", { name: "View environment", exact: true }),
  ).toBeVisible();
  await expect(warning).not.toContainText(SLOT_KEY);
  await expect(warning).not.toContainText(SECRET_A_VALUE);
  await expect(warning).not.toContainText(SECRET_B_VALUE);
  await captureEnvironmentSurface(
    page,
    mobile ? "phone/warning" : "desktop/warning",
    "The active chat shows one generic fresh-environment warning after a workspace slot is rebound from another client; no key or value is exposed.",
    { suffix: captureSuffix(retry) },
  );
  const panel = await openPanel(page, mobile);
  await expect(panel.getByTestId("env-pending-status")).toHaveAttribute("data-status", "pending");
  await expectPendingCause(panel, "definition");
  await expectBodyHides(page, [
    SECRET_A_VALUE,
    SECRET_B_VALUE,
    fixture.secretA.id,
    fixture.secretB.id,
  ]);
  await captureEnvironmentSurface(
    page,
    mobile ? "phone/definition" : "desktop/definition",
    "The Environment panel reports the effective slot key changed definition after the binding moved to another target.",
    { suffix: captureSuffix(retry) },
  );
  return panel;
}

async function reopenAfterRotation(
  setup: SharedSetup,
  fixture: SlotFixture,
  mobile: boolean,
  retry: number,
  wire: { events: ObservedSecretEvent[]; frames: string[] },
): Promise<{ page: Page; panel: Awaited<ReturnType<typeof openPanel>> }> {
  // The browser journey closes the previous page and opens a new one. This
  // checks persisted page-load recovery of a missed rotation, not a live
  // WebSocket reconnect inside an open page. Live reconnect and execution
  // generation fencing stay covered by task-environment-freshness.test.ts,
  // and subscription coalescing by environment-live-refresh.test.ts.
  const page = await setup.owner.newPage();
  observeSecretWire(page, wire.events, wire.frames);
  await rotateSecretB(fixture);
  await openTaskSession(page, fixture.taskId);
  await expect(page.getByTestId("env-chat-warning")).toBeVisible();
  const panel = await openPanel(page, mobile);
  await expect(panel.getByTestId("env-pending-status")).toHaveAttribute("data-status", "pending");
  await expectPendingCause(panel, "secret_value");
  await expectBodyHides(page, [SECRET_B_ROTATED]);
  await captureEnvironmentSurface(
    page,
    mobile ? "phone/rotation" : "desktop/rotation",
    "After reopening the page, the missed rotation of the bound target appears as a secret value change in Environment.",
    { suffix: captureSuffix(retry) },
  );
  return { page, panel };
}

async function unbindAndRetryUnknown(
  page: Page,
  fixture: SlotFixture,
  mobile: boolean,
  retry: number,
): Promise<void> {
  await patchSlot(fixture, "");
  const panel = await openPanel(page, mobile);
  const status = panel.getByTestId("env-pending-status");
  await expect(status).toHaveAttribute("data-status", "unknown");
  await expect(status).toHaveAttribute("role", "status");
  await expect(panel.getByTestId("env-pending-unavailable")).toBeVisible();
  const retryButton = panel.getByRole("button", { name: "Retry", exact: true });
  await expect(retryButton).toBeVisible();
  await retryButton.click();
  await expect(status).toHaveAttribute("data-status", "unknown");
  if (mobile) await expectNoHorizontalOverflow(page);
  await captureEnvironmentSurface(
    page,
    mobile ? "phone/unknown" : "desktop/unknown",
    "A still-declared unbound slot yields Unknown with Retry; retry stays Unknown and never claims current.",
    { suffix: captureSuffix(retry) },
  );
}

async function restoreAndProvision(
  page: Page,
  fixture: SlotFixture,
  mobile: boolean,
  retry: number,
): Promise<void> {
  await patchSlot(fixture, fixture.secretB.id);
  const panel = await openPanel(page, mobile);
  await expect(panel.getByTestId("env-pending-status")).toHaveAttribute("data-status", "pending");
  await freshProvision(page, fixture);
  await expectVerifiedCurrent(page, await openPanel(page, mobile));
  await expectBodyHides(page, [SECRET_B_ROTATED]);
  if (mobile) await expectNoHorizontalOverflow(page);
  await captureEnvironmentSurface(
    page,
    mobile ? "phone/current" : "desktop/current",
    "A fresh launch on the restored target verifies the baseline and clears the chat warning and panel notice.",
    { suffix: captureSuffix(retry) },
  );
}

function expectRedactedSecretWire(
  events: ObservedSecretEvent[],
  frames: string[],
  fixture: SlotFixture,
): void {
  expect(events.length).toBeGreaterThan(0);
  for (const event of events) {
    const keys = Object.keys(event.payload);
    expect(keys.length === 0 || (keys.length === 1 && keys[0] === "workspace_id")).toBe(true);
    if (keys.length === 1) expect(event.payload.workspace_id).toBe(fixture.workspaceId);
  }
  for (const frame of frames) {
    for (const forbidden of [
      SECRET_A_VALUE,
      SECRET_B_VALUE,
      SECRET_B_ROTATED,
      fixture.secretA.id,
      fixture.secretB.id,
    ]) {
      expect(frame).not.toContain(forbidden);
    }
  }
}

/** AC-010.1 through AC-010.4: real workspace slot changes refresh chat and Environment. */
export async function runFreshnessSlotJourney(
  backend: BackendContext,
  browser: Browser,
  mobile: boolean,
  retry: number,
): Promise<void> {
  const suffix = retry ? `-retry-${retry}` : "";
  let setup: SharedSetup | undefined;
  let fixture: SlotFixture | undefined;
  let page: Page | undefined;
  const secretEvents: ObservedSecretEvent[] = [];
  const wireFrames: string[] = [];
  try {
    setup = await setupSharedSecretUsers(
      backend,
      browser,
      mobile,
      `slot-freshness-${mobile ? "phone" : "desktop"}${retry ? `-${retry}` : ""}`,
    );
    fixture = await createSlotFixture(
      setup,
      mobile
        ? `Phone workspace slot freshness${suffix}`
        : `Desktop workspace slot freshness${suffix}`,
    );
    page = await setup.owner.newPage();
    observeSecretWire(page, secretEvents, wireFrames);
    await openTaskSession(page, fixture.taskId);
    await expect(page.getByTestId("env-chat-warning")).toHaveCount(0);
    await expect(page.getByTestId("environment-panel")).toHaveCount(0);

    await editSlotFromAnotherClient(page, fixture, mobile, retry);
    await freshProvision(page, fixture);
    await expectVerifiedCurrent(page, await openPanel(page, mobile));
    await expectBodyHides(page, [SECRET_A_VALUE, SECRET_B_VALUE]);

    await page.close();
    const reopened = await reopenAfterRotation(setup, fixture, mobile, retry, {
      events: secretEvents,
      frames: wireFrames,
    });
    page = reopened.page;
    await unbindAndRetryUnknown(page, fixture, mobile, retry);
    await restoreAndProvision(page, fixture, mobile, retry);
    expectRedactedSecretWire(secretEvents, wireFrames, fixture);
  } finally {
    await cleanupFixture(fixture);
    await page?.close().catch(() => undefined);
    if (setup) {
      await Promise.all([setup.owner.close(), setup.collaborator.close(), setup.viewer.close()]);
    }
    await backend.restart();
  }
}
