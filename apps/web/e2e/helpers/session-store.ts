import { expect, type Page } from "@playwright/test";

type E2EStoreWindow = Window & {
  __KANDEV_E2E_STORE__?: {
    getState: () => {
      taskSessions: { items: Record<string, Record<string, unknown>> };
      taskSessionsByTask: {
        loadingByTaskId: Record<string, boolean | undefined>;
        loadedByTaskId: Record<string, boolean | undefined>;
      };
      tasks: { activeTaskId: string | null; activeSessionId: string | null };
      connection: { status: string };
      quickChat: { activeSessionId: string | null };
      sessionModels: {
        bySessionId: Record<string, SessionModelsData | undefined>;
      };
      sessionAgentctl: {
        itemsBySessionId: Record<string, { status?: string; agentExecutionId?: string }>;
      };
      connection: { status?: string };
      setAvailableCommands: (sessionId: string, commands: AvailableCommand[]) => void;
      setSessionModels: (sessionId: string, data: SessionModelsData) => void;
      setAuthState: (state: {
        mode: string;
        authenticated: boolean;
        user: StoreUser;
        ssoProviders: unknown[];
      }) => void;
    };
    setState: (
      updater: (state: {
        taskSessions: { items: Record<string, Record<string, unknown>> };
        sessionModels: {
          bySessionId: Record<string, SessionModelsData | undefined>;
        };
      }) => void,
    ) => void;
  };
};

type StoreUser = {
  id: string;
  email: string;
  display_name: string;
  role: string;
  status: string;
};

type AvailableCommand = {
  name: string;
  description?: string;
  input_hint?: string;
  kind?: string;
  action?: {
    kind: string;
    config_id: string;
    value: string;
    reset_value: string;
  };
};

type SessionModelsData = {
  currentModelId: string;
  models: unknown[];
  configOptions: unknown[];
  confirmedConfigOptions?: Record<string, string>;
  [key: string]: unknown;
};

/**
 * Inject an authenticated identity through the store bridge.
 *
 * E2E runs with authentication disabled, which leaves the role undefined and
 * every role-gated control in its permissive single-user state. Specs that
 * need to prove a member/admin difference set the identity directly rather
 * than standing up a real login, matching what the system settings specs do.
 */
export async function setStoreRole(
  page: Page,
  role: "member" | "admin",
  overrides: Partial<StoreUser> = {},
): Promise<void> {
  await page.waitForFunction(() => Boolean((window as E2EStoreWindow).__KANDEV_E2E_STORE__));
  await page.evaluate(
    ({ role, overrides }) => {
      const store = (window as E2EStoreWindow).__KANDEV_E2E_STORE__;
      if (!store) throw new Error("E2E store bridge is unavailable");
      store.getState().setAuthState({
        mode: "enabled",
        authenticated: true,
        user: {
          id: `e2e-${role}`,
          email: `${role}@e2e.dev`,
          display_name: role === "admin" ? "E2E Admin" : "E2E Member",
          role,
          status: "active",
          ...overrides,
        },
        ssoProviders: [],
      });
    },
    { role, overrides },
  );
}

/** Wait until the app-level WebSocket is connected before starting a session. */
export async function waitForWebSocketConnected(page: Page, timeout = 15_000): Promise<void> {
  await page.waitForFunction(
    () =>
      (window as E2EStoreWindow).__KANDEV_E2E_STORE__?.getState().connection.status === "connected",
    undefined,
    { timeout, message: "the app WebSocket did not connect" },
  );
}

/** Wait until the session agentctl is ready for controls that require it. */
export async function waitForSessionAgentctlReady(
  page: Page,
  sessionId: string,
  timeout = 60_000,
): Promise<void> {
  await page.waitForFunction(
    (sid) => {
      const store = (window as E2EStoreWindow).__KANDEV_E2E_STORE__;
      return store?.getState().sessionAgentctl.itemsBySessionId[sid]?.status === "ready";
    },
    sessionId,
    { timeout, message: `agentctl did not become ready for session ${sessionId}` },
  );
}

export async function activeTaskSessionId(page: Page): Promise<string> {
  await page.waitForFunction(() => {
    return Boolean(
      (window as E2EStoreWindow).__KANDEV_E2E_STORE__?.getState().tasks.activeSessionId,
    );
  });
  const sessionId = await page.evaluate(
    () => (window as E2EStoreWindow).__KANDEV_E2E_STORE__?.getState().tasks.activeSessionId ?? null,
  );
  if (!sessionId) throw new Error("No active task session is available in the E2E store");
  return sessionId;
}

/** Wait until the task route has selected the expected task and session. */
export async function waitForActiveTaskSession(
  page: Page,
  taskId: string,
  sessionId: string,
  timeout = 30_000,
): Promise<void> {
  await page.waitForFunction(
    ({ expectedTaskId, expectedSessionId }) => {
      const tasks = (window as E2EStoreWindow).__KANDEV_E2E_STORE__?.getState().tasks;
      return tasks?.activeTaskId === expectedTaskId && tasks.activeSessionId === expectedSessionId;
    },
    { expectedTaskId: taskId, expectedSessionId: sessionId },
    { timeout, message: `task ${taskId} did not activate session ${sessionId}` },
  );
}

export async function waitForActiveSessionForegroundActivity(
  page: Page,
  activity: "generating" | "background" | null,
  targetSessionId?: string,
  timeoutMs = 20_000,
): Promise<void> {
  await page.waitForFunction(
    ({ expected, sessionId: targetSessionId }) => {
      const store = (window as E2EStoreWindow).__KANDEV_E2E_STORE__;
      if (!store) return false;
      const state = store.getState();
      const sessionId = targetSessionId ?? state.tasks.activeSessionId;
      if (!sessionId) return false;
      const current = state.taskSessions.items[sessionId]?.foreground_activity;
      return expected === null ? current == null : current === expected;
    },
    { expected: activity, sessionId: targetSessionId },
    {
      timeout: timeoutMs,
      message: `Session ${targetSessionId ?? "active"} did not reach foreground activity ${activity}`,
    },
  );
}

/** Wait until the connected task page has no session-list hydration in flight. */
export async function waitForTaskSessionsSettled(page: Page, taskId: string): Promise<void> {
  await page.waitForFunction(
    (targetTaskId) => {
      const state = (window as E2EStoreWindow).__KANDEV_E2E_STORE__?.getState();
      return Boolean(
        state &&
        state.connection.status === "connected" &&
        state.taskSessionsByTask.loadedByTaskId[targetTaskId] === true &&
        state.taskSessionsByTask.loadingByTaskId[targetTaskId] !== true,
      );
    },
    taskId,
    { timeout: 20_000, message: `Sessions for task ${taskId} did not settle after reconnect` },
  );
  await page.evaluate(
    () =>
      new Promise<void>((resolve) =>
        window.requestAnimationFrame(() => window.requestAnimationFrame(() => resolve())),
      ),
  );
  await page.waitForFunction(
    (targetTaskId) => {
      const state = (window as E2EStoreWindow).__KANDEV_E2E_STORE__?.getState();
      return Boolean(
        state &&
        state.connection.status === "connected" &&
        state.taskSessionsByTask.loadedByTaskId[targetTaskId] === true &&
        state.taskSessionsByTask.loadingByTaskId[targetTaskId] !== true,
      );
    },
    taskId,
    { timeout: 20_000, message: `Sessions for task ${taskId} did not remain settled` },
  );
}

export async function waitForActiveSessionSupportsSteering(
  page: Page,
  expected = false,
): Promise<void> {
  await page.waitForFunction(
    (expectedValue) => {
      const store = (window as E2EStoreWindow).__KANDEV_E2E_STORE__;
      if (!store) return false;
      const state = store.getState();
      const sessionId = state.tasks.activeSessionId;
      if (!sessionId) return false;
      const session = state.taskSessions.items[sessionId];
      if (!session) return false;
      return expectedValue
        ? session.supports_steering === true
        : session.supports_steering !== true;
    },
    expected,
    {
      timeout: 15_000,
      message: "Active session exposed an unexpected steering capability",
    },
  );
}

/** Seed the stale activity projection that can survive a missed reconnect event. */
export async function seedActiveSessionForegroundActivity(
  page: Page,
  activity: "generating" | "background" | null,
  targetSessionId?: string,
): Promise<void> {
  await page.evaluate(
    ({ nextActivity, targetSessionId }) => {
      const store = (window as E2EStoreWindow).__KANDEV_E2E_STORE__;
      if (!store) {
        throw new Error("E2E store bridge missing — is __KANDEV_E2E_EXPOSE_STORE__ set?");
      }
      store.setState((state) => {
        const sessionId = targetSessionId ?? store.getState().tasks.activeSessionId;
        if (!sessionId) throw new Error("No active session is available in the E2E store");
        const session = state.taskSessions.items[sessionId];
        if (!session) throw new Error(`Session ${sessionId} not found in store`);
        // Intentionally skip the activity epoch: this stale projection predates
        // the current backend process and its reconnect events.
        state.taskSessions.items[sessionId] = {
          ...session,
          foreground_activity: nextActivity,
        };
      });
    },
    { nextActivity: activity, targetSessionId },
  );
}

/** Wait for the backend-owned cancellation projection on the active session. */
export async function waitForActiveSessionCancellationPending(
  page: Page,
  pending: boolean,
  targetSessionId?: string,
  minimumCancellationRevision?: number,
): Promise<void> {
  await page.waitForFunction(
    ({ expected, sessionId: targetSessionId, minimumRevision }) => {
      const store = (window as E2EStoreWindow).__KANDEV_E2E_STORE__;
      if (!store) return false;
      const sessionId = targetSessionId ?? store.getState().tasks.activeSessionId;
      if (!sessionId) return false;
      const session = store.getState().taskSessions.items[sessionId];
      return (
        session?.cancellation_pending === expected &&
        (minimumRevision === undefined ||
          (typeof session.cancellation_revision === "number" &&
            session.cancellation_revision >= minimumRevision))
      );
    },
    {
      expected: pending,
      sessionId: targetSessionId,
      minimumRevision: minimumCancellationRevision,
    },
    {
      timeout: 45_000,
      message: `Session ${targetSessionId ?? "active"} did not reach cancellation_pending=${pending}`,
    },
  );
}

/**
 * Wait until cancellation is backend-owned, or until the fast path has already
 * settled before the projection event can be observed by the browser.
 */
export async function waitForActiveSessionCancellationPendingOrSettled(
  page: Page,
  targetSessionId?: string,
): Promise<void> {
  await page.waitForFunction(
    (sessionIdOverride) => {
      const store = (window as E2EStoreWindow).__KANDEV_E2E_STORE__;
      if (!store) return false;
      const state = store.getState();
      const sessionId = sessionIdOverride ?? state.tasks.activeSessionId;
      if (!sessionId) return false;
      const session = state.taskSessions.items[sessionId];
      if (session?.cancellation_pending === true) return true;
      if (session?.foreground_activity !== null && session?.foreground_activity !== undefined) {
        return false;
      }
      return Array.from(document.querySelectorAll<HTMLElement>("[data-placeholder]"))
        .filter((element) => element.offsetWidth > 0 && element.offsetHeight > 0)
        .some((element) => element.dataset.placeholder?.startsWith("Continue working on the "));
    },
    targetSessionId,
    { timeout: 20_000 },
  );
}

export async function waitForActiveQuickChatSupportsSteering(
  page: Page,
  expected = false,
): Promise<string> {
  await page.waitForFunction(
    (expectedValue) => {
      const store = (window as E2EStoreWindow).__KANDEV_E2E_STORE__;
      if (!store) return false;
      const state = store.getState();
      const sessionId = state.quickChat.activeSessionId;
      if (sessionId === null) return false;
      const session = state.taskSessions.items[sessionId];
      if (!session) return false;
      return expectedValue
        ? session.supports_steering === true
        : session.supports_steering !== true;
    },
    expected,
    { timeout: 20_000, message: "Quick Chat exposed an unexpected steering capability" },
  );
  return page.evaluate(() => {
    const sessionId = (window as E2EStoreWindow).__KANDEV_E2E_STORE__?.getState().quickChat
      .activeSessionId;
    if (!sessionId) throw new Error("Quick Chat has no active session");
    return sessionId;
  });
}

export async function waitForActiveQuickChatForegroundActivity(
  page: Page,
  activity: "generating" | "background" | null,
): Promise<void> {
  await page.waitForFunction(
    (expected) => {
      const store = (window as E2EStoreWindow).__KANDEV_E2E_STORE__;
      if (!store) return false;
      const state = store.getState();
      const sessionId = state.quickChat.activeSessionId;
      if (!sessionId) return false;
      const current = state.taskSessions.items[sessionId]?.foreground_activity;
      return expected === null ? current == null : current === expected;
    },
    activity,
    { timeout: 20_000, message: "Quick Chat foreground activity did not reach the expected state" },
  );
}

export async function waitForQuickChatCancellationPending(
  page: Page,
  sessionId: string,
  pending: boolean,
): Promise<void> {
  await page.waitForFunction(
    ({ expected, sid }) => {
      const store = (window as E2EStoreWindow).__KANDEV_E2E_STORE__;
      return store?.getState().taskSessions.items[sid]?.cancellation_pending === expected;
    },
    { expected: pending, sid: sessionId },
    { timeout: 20_000, message: `Quick Chat cancellation_pending did not become ${pending}` },
  );
}

export async function waitForQuickChatSessionSettled(
  page: Page,
  sessionId: string,
  timeoutMs = 20_000,
  minimumCancellationRevision?: number,
): Promise<void> {
  await page.waitForFunction(
    ({ sid, minimumRevision }) => {
      const store = (window as E2EStoreWindow).__KANDEV_E2E_STORE__;
      const session = store?.getState().taskSessions.items[sid];
      if (!session) return false;
      return (
        ["IDLE", "WAITING_FOR_INPUT", "COMPLETED", "FAILED", "CANCELLED"].includes(
          String(session.state),
        ) &&
        session.cancellation_pending === false &&
        session.foreground_activity == null &&
        (minimumRevision === undefined ||
          (typeof session.cancellation_revision === "number" &&
            session.cancellation_revision >= minimumRevision))
      );
    },
    { sid: sessionId, minimumRevision: minimumCancellationRevision },
    { timeout: timeoutMs, message: `Quick Chat session ${sessionId} did not settle` },
  );
}

/**
 * Simulate a lean session-list / partial WS update: preserve `is_passthrough`
 * but drop `agent_profile_snapshot` from the client store.
 *
 * Uses `setState` directly so we bypass `mergeTaskSession`'s nullish-coalescing
 * guard on `agent_profile_snapshot` (see session-slice.ts).
 */
export async function stripSessionProfileSnapshot(page: Page, sessionId: string): Promise<void> {
  await page.evaluate((sid) => {
    const store = (window as E2EStoreWindow).__KANDEV_E2E_STORE__;
    if (!store) {
      throw new Error("E2E store bridge missing — is __KANDEV_E2E_EXPOSE_STORE__ set?");
    }
    store.setState((state) => {
      const session = state.taskSessions.items[sid];
      if (!session) {
        throw new Error(`Session ${sid} not found in store`);
      }
      state.taskSessions.items[sid] = {
        ...session,
        agent_profile_snapshot: undefined,
      };
    });
    const updated = store.getState().taskSessions.items[sid];
    if (updated?.agent_profile_snapshot !== undefined) {
      throw new Error("Failed to strip agent_profile_snapshot from session store");
    }
  }, sessionId);
}

export async function seedAvailableCommands(
  page: Page,
  sessionId: string,
  commands: AvailableCommand[],
): Promise<void> {
  await page.evaluate(
    ({ sid, commandList }) => {
      const store = (window as E2EStoreWindow).__KANDEV_E2E_STORE__;
      if (!store) {
        throw new Error("E2E store bridge missing — is __KANDEV_E2E_EXPOSE_STORE__ set?");
      }
      store.getState().setAvailableCommands(sid, commandList);
    },
    { sid: sessionId, commandList: commands },
  );
}

export async function seedConfirmedConfigOptions(
  page: Page,
  sessionId: string,
  options: Record<string, string>,
): Promise<void> {
  await page.evaluate(
    ({ sid, confirmedOptions }) => {
      const store = (window as E2EStoreWindow).__KANDEV_E2E_STORE__;
      if (!store) {
        throw new Error("E2E store bridge missing — is __KANDEV_E2E_EXPOSE_STORE__ set?");
      }
      const current = store.getState().sessionModels.bySessionId[sid] ?? {
        currentModelId: "",
        models: [],
        configOptions: [],
      };
      store.getState().setSessionModels(sid, {
        ...current,
        confirmedConfigOptions: confirmedOptions,
      });
    },
    { sid: sessionId, confirmedOptions: options },
  );
}

export type StaleRuntimeConfigSeed = {
  configOptionsSettled: boolean;
  staleKeyValues: Record<string, string>;
  advertisedConfigOptionCount: number;
};

/**
 * Seeds historical runtime option keys the current agent never advertised and
 * clears the session-model settlement marker. The retained advertised catalog
 * must still keep the model selector usable.
 */
export async function seedStaleRuntimeConfigWithoutSettlement(
  page: Page,
  sessionId: string,
  staleKeys: Record<string, string> = { context: "200k", reasoning_effort: "high" },
): Promise<StaleRuntimeConfigSeed> {
  await page.waitForFunction(() => Boolean((window as E2EStoreWindow).__KANDEV_E2E_STORE__));
  return page.evaluate(
    ({ sid, keys }) => {
      const store = (window as E2EStoreWindow).__KANDEV_E2E_STORE__;
      if (!store) {
        throw new Error("E2E store bridge missing — is __KANDEV_E2E_EXPOSE_STORE__ set?");
      }
      store.setState((state) => {
        const session = state.taskSessions.items[sid];
        const sessionModels = state.sessionModels.bySessionId[sid];
        if (!session) throw new Error(`Session ${sid} not found in store`);
        if (!sessionModels) throw new Error(`Session models ${sid} not found in store`);
        const metadata = (session.metadata as Record<string, unknown> | undefined) ?? {};
        const runtime = (metadata.runtime_config as Record<string, unknown> | undefined) ?? {};
        const runtimeOptions = (runtime.config_options as Record<string, string> | undefined) ?? {};
        state.taskSessions.items[sid] = {
          ...session,
          metadata: {
            ...metadata,
            runtime_config: {
              ...runtime,
              config_options: { ...runtimeOptions, ...keys },
            },
          },
        };
        state.sessionModels.bySessionId[sid] = {
          ...sessionModels,
          configOptionsSettled: undefined,
        };
      });

      const updated = store.getState();
      const entry = updated.sessionModels.bySessionId[sid];
      const metadata = updated.taskSessions.items[sid]?.metadata as
        | { runtime_config?: { config_options?: Record<string, string> } }
        | undefined;
      const persistedOptions = metadata?.runtime_config?.config_options ?? {};
      if (!entry) throw new Error(`Session models ${sid} disappeared after seeding`);
      if (entry.configOptionsSettled === true) {
        throw new Error("Session model settlement marker was not cleared");
      }
      if (entry.configOptions.length === 0) {
        throw new Error("Advertised config options were not retained");
      }
      const staleKeyValues: Record<string, string> = {};
      for (const [key, value] of Object.entries(keys)) {
        if (persistedOptions[key] !== value) {
          throw new Error(`Stale runtime key ${key} was not seeded`);
        }
        staleKeyValues[key] = value;
      }
      return {
        configOptionsSettled: entry.configOptionsSettled === true,
        staleKeyValues,
        advertisedConfigOptionCount: entry.configOptions.length,
      };
    },
    { sid: sessionId, keys: staleKeys },
  );
}

export async function getSessionAgentExecutionId(
  page: Page,
  sessionId: string,
): Promise<string | null> {
  return page.evaluate((sid) => {
    const store = (window as E2EStoreWindow).__KANDEV_E2E_STORE__;
    const executionId = store?.getState().sessionAgentctl.itemsBySessionId[sid]?.agentExecutionId;
    return typeof executionId === "string" ? executionId : null;
  }, sessionId);
}

/**
 * Wait until `sessionId` is the active session AND has stopped changing.
 *
 * Clicking a session tab settles asynchronously, and the flicker specs install
 * their observers straight afterwards: starting to observe mid-settle records
 * the tail of the switch as if it were oscillation. Requiring two consecutive
 * agreeing samples gives those specs the quiet baseline the fixed sleeps were
 * approximating, while returning immediately once the switch is genuinely done.
 */
export async function waitForStableActiveSession(
  page: Page,
  sessionId: string,
  timeout = 15_000,
): Promise<void> {
  let previous: string | null = null;
  await expect
    .poll(
      async () => {
        const current = await page.evaluate(
          () => (window as E2EStoreWindow).__KANDEV_E2E_STORE__?.getState().tasks.activeSessionId,
        );
        const stable = current === sessionId && previous === sessionId;
        previous = current ?? null;
        return stable;
      },
      { timeout, message: `active session did not settle on ${sessionId}` },
    )
    .toBe(true);
}
