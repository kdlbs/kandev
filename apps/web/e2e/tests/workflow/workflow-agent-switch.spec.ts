import { test, expect, type SeedData } from "../../fixtures/test-base";
import { SessionPage } from "../../pages/session-page";
import { WorkflowSettingsPage } from "../../pages/workflow-settings-page";
import { dwell, watchWs } from "../../helpers/causal-waits";
import {
  createWorkflowAgentProfiles as createProfiles,
  pollWorkflowTaskSessions as pollSessions,
  waitForWorkflowProfileSession as waitForProfileSession,
  type WorkflowTaskSessions,
} from "./workflow-agent-switch-helpers";

async function waitForSessionEnvironmentId(
  apiClient: InstanceType<typeof import("../../helpers/api-client").ApiClient>,
  taskId: string,
  agentProfileId: string,
  timeoutMs = 30_000,
) {
  let environmentId = "";
  let details = "";
  await expect
    .poll(
      async () => {
        const { sessions } = await apiClient.listTaskSessions(taskId);
        // Captured on every attempt so the failure below describes the last
        // observed state rather than requiring an extra request.
        details = sessions
          .map((s) => `${s.id}:${s.agent_profile_id}:${s.state}:${s.task_environment_id ?? "none"}`)
          .join(", ");
        environmentId =
          sessions.find((s) => s.agent_profile_id === agentProfileId)?.task_environment_id ?? "";
        return environmentId !== "";
      },
      {
        timeout: timeoutMs,
        message: `session for profile ${agentProfileId} did not get environment id`,
      },
    )
    .toBe(true)
    .catch((err: Error) => {
      // expect.poll's own message reports only the final polled value, so the
      // captured session states have to be re-thrown here to reach the log.
      throw new Error(`${err.message}; last observed sessions: ${details}`);
    });
  return environmentId;
}

async function pollSessionsForEnvironmentInheritance(
  apiClient: InstanceType<typeof import("../../helpers/api-client").ApiClient>,
  taskId: string,
  sourceProfileId: string,
  targetProfileId: string,
  timeoutMs = 30_000,
) {
  let latestSessions: WorkflowTaskSessions = [];
  let lastRequestError: unknown;
  // Returns the last observed sessions either way: callers assert on the
  // inheritance themselves, so a timeout here must not throw.
  await expect
    .poll(
      async () => {
        try {
          const { sessions } = await apiClient.listTaskSessions(taskId);
          lastRequestError = undefined;
          latestSessions = sessions;
          const sourceSession = sessions.find((s) => s.agent_profile_id === sourceProfileId);
          const targetSession = sessions.find((s) => s.agent_profile_id === targetProfileId);
          return Boolean(
            sourceSession?.task_environment_id &&
            targetSession?.task_environment_id === sourceSession.task_environment_id,
          );
        } catch (err) {
          // Retry a transient request failure, but remember the last one: the
          // blanket catch below is meant to tolerate "inheritance not visible
          // yet", not to turn a dead endpoint into an empty session list.
          lastRequestError = err;
          return false;
        }
      },
      { timeout: timeoutMs },
    )
    .toBe(true)
    .catch(() => undefined);
  if (lastRequestError) throw lastRequestError;
  return latestSessions;
}

const PROFILE_SESSION_START_LABELS = {
  reuse: "Reuse on start",
  new: "New on start",
} as const;

const PROFILE_SESSION_END_LABELS = {
  complete: "Complete on end",
  park: "Park on end",
} as const;

type ProfileSessionStartPolicy = keyof typeof PROFILE_SESSION_START_LABELS;
type ProfileSessionEndPolicy = keyof typeof PROFILE_SESSION_END_LABELS;

async function configureProfileSessionWorkflow(
  apiClient: InstanceType<typeof import("../../helpers/api-client").ApiClient>,
  seedData: SeedData,
  page: WorkflowSettingsPage,
  startPolicy: ProfileSessionStartPolicy,
  endPolicy: ProfileSessionEndPolicy,
) {
  const { profileA, profileB } = await createProfiles(apiClient, seedData.agentProfileId);
  const workflow = await apiClient.createWorkflow(
    seedData.workspaceId,
    `Profile Session ${startPolicy}-${endPolicy}`,
  );
  const inbox = await apiClient.createWorkflowStep(workflow.id, "Inbox", 0);
  const stepA = await apiClient.createWorkflowStep(workflow.id, "Profile A", 1);
  const stepB = await apiClient.createWorkflowStep(workflow.id, "Profile B", 2);
  const stepAAgain = await apiClient.createWorkflowStep(workflow.id, "Profile A Again", 3);

  await apiClient.updateWorkflowStep(stepA.id, {
    agent_profile_id: profileA.id,
    profile_session_start_policy: "reuse",
    profile_session_end_policy: "park",
    events: { on_enter: [{ type: "auto_start_agent" }] },
  });
  await apiClient.updateWorkflowStep(stepB.id, {
    agent_profile_id: profileB.id,
    profile_session_start_policy: "reuse",
    profile_session_end_policy: endPolicy,
    events: { on_enter: [{ type: "auto_start_agent" }] },
  });
  await apiClient.updateWorkflowStep(stepAAgain.id, {
    agent_profile_id: profileA.id,
    prompt: "/e2e:simple-message",
    // Seed the opposite values so every lifecycle combination exercises the
    // shared draft, dirty, and save path, including the default pair.
    profile_session_start_policy: startPolicy === "reuse" ? "new" : "reuse",
    profile_session_end_policy: endPolicy === "complete" ? "park" : "complete",
    events: { on_enter: [{ type: "auto_start_agent" }] },
  });

  await page.goto(seedData.workspaceId);
  const workflowName = `Profile Session ${startPolicy}-${endPolicy}`;
  const card = await page.findWorkflowCard(workflowName);
  await expect(card).toBeVisible();
  await page.setStepProfileSessionLifecycle(card, "Profile A Again", stepAAgain.id, {
    startPolicy,
    endPolicy,
  });
  await page.saveChanges();

  const savedStep = (await apiClient.listWorkflowSteps(workflow.id)).steps.find(
    (item) => item.id === stepAAgain.id,
  );
  expect(savedStep?.profile_session_start_policy).toBe(startPolicy);
  expect(savedStep?.profile_session_end_policy).toBe(endPolicy);

  await page.goto(seedData.workspaceId);
  const reloadedCard = await page.findWorkflowCard(workflowName);
  await page.selectStep(reloadedCard, "Profile A Again");
  await expect(page.stepAgentProfileSelect(reloadedCard)).toContainText(
    PROFILE_SESSION_START_LABELS[startPolicy],
  );
  await expect(page.stepAgentProfileSelect(reloadedCard)).toContainText(
    PROFILE_SESSION_END_LABELS[endPolicy],
  );

  return { workflow, inbox, stepA, stepB, stepAAgain, profileA, profileB };
}

type ProfileSessionLifecycleScenario = {
  startPolicy: ProfileSessionStartPolicy;
  endPolicy: ProfileSessionEndPolicy;
};

const PROFILE_SESSION_LIFECYCLE_SCENARIOS: ProfileSessionLifecycleScenario[] = [
  { startPolicy: "reuse", endPolicy: "complete" },
  { startPolicy: "reuse", endPolicy: "park" },
  { startPolicy: "new", endPolicy: "complete" },
  { startPolicy: "new", endPolicy: "park" },
];

async function assertDesktopWorkflowSessionTabs({
  testPage,
  taskId,
  sessions,
  profileAId,
  profileBId,
  primarySessionId,
}: {
  testPage: Parameters<typeof SessionPage>[0];
  taskId: string;
  sessions: WorkflowTaskSessions;
  profileAId: string;
  profileBId: string;
  primarySessionId: string;
}) {
  await testPage.goto(`/t/${taskId}`);
  const details = new SessionPage(testPage);
  await details.waitForLoad();

  const assertTabs = async () => {
    for (const taskSession of sessions) {
      const tab = details.sessionTabBySessionId(taskSession.id);
      expect([profileAId, profileBId]).toContain(taskSession.agent_profile_id);
      await expect(tab).toBeVisible({ timeout: 30_000 });
      await expect(tab).toContainText(
        taskSession.agent_profile_id === profileAId ? "Mock Fast" : "Mock Slow",
      );
    }
    await expect(details.primaryStarInSessionTab(primarySessionId)).toBeVisible();
    expect(sessions.some((taskSession) => taskSession.agent_profile_id === profileBId)).toBe(true);
  };

  await assertTabs();
  await testPage.reload();
  await details.waitForLoad();
  await assertTabs();
}

async function runProfileSessionLifecycleScenario(
  testPage: Parameters<typeof WorkflowSettingsPage>[0],
  apiClient: InstanceType<typeof import("../../helpers/api-client").ApiClient>,
  seedData: SeedData,
  startPolicy: ProfileSessionStartPolicy,
  endPolicy: ProfileSessionEndPolicy,
) {
  const page = new WorkflowSettingsPage(testPage);
  const { workflow, inbox, stepA, stepB, stepAAgain, profileA, profileB } =
    await configureProfileSessionWorkflow(apiClient, seedData, page, startPolicy, endPolicy);

  const task = await apiClient.createTask(
    seedData.workspaceId,
    `${endPolicy === "park" ? "Park" : "Complete"} ${startPolicy} runtime task`,
    {
      workflow_id: workflow.id,
      workflow_step_id: inbox.id,
      agent_profile_id: profileA.id,
      repository_ids: [seedData.repositoryId],
      // Keep the lifecycle assertion independent of natural-language model
      // response time, especially for the intentionally slower profile B.
      description: "/e2e:simple-message",
    },
  );
  await apiClient.moveTask(task.id, workflow.id, stepA.id);
  const originalASessionId = await waitForProfileSession(apiClient, task.id, profileA.id);

  await apiClient.moveTask(task.id, workflow.id, stepB.id);
  await pollSessions(apiClient, task.id, 2);
  await waitForProfileSession(apiClient, task.id, profileB.id, 60_000);

  const priorATurnIds = new Set(
    (await apiClient.listSessionTurns(originalASessionId)).turns.map((turn) => turn.id),
  );
  await apiClient.moveTask(task.id, workflow.id, stepAAgain.id);
  let sessions: WorkflowTaskSessions = [];
  await expect
    .poll(
      async () => {
        const movedTask = await apiClient.getTask(task.id);
        if (Object.hasOwn(movedTask.metadata ?? {}, "manual_move_lifecycle_pending")) return false;
        sessions = (await apiClient.listTaskSessions(task.id)).sessions;
        const priorB = sessions.find((item) => item.agent_profile_id === profileB.id);
        if (priorB?.state !== (endPolicy === "park" ? "WAITING_FOR_INPUT" : "COMPLETED"))
          return false;
        const primaryA = sessions.find(
          (item) =>
            item.agent_profile_id === profileA.id &&
            item.is_primary &&
            (startPolicy === "reuse"
              ? item.id === originalASessionId
              : item.id !== originalASessionId),
        );
        if (!primaryA || primaryA.state !== "WAITING_FOR_INPUT") return false;
        const { turns } = await apiClient.listSessionTurns(primaryA.id);
        return turns.some(
          (turn) =>
            !priorATurnIds.has(turn.id) &&
            turn.metadata?.lifecycle_only !== true &&
            Boolean(turn.completed_at),
        );
      },
      { timeout: 30_000 },
    )
    .toBe(true);
  await expect
    .poll(async () => {
      sessions = (await apiClient.listTaskSessions(task.id)).sessions;
      return {
        originalA: sessions.find((item) => item.id === originalASessionId)?.state,
        returnedA: sessions.find((item) => item.agent_profile_id === profileA.id && item.is_primary)
          ?.state,
        parkedB: sessions.find((item) => item.agent_profile_id === profileB.id)?.state,
      };
    })
    .toEqual({
      originalA: "WAITING_FOR_INPUT",
      returnedA: "WAITING_FOR_INPUT",
      parkedB: endPolicy === "park" ? "WAITING_FOR_INPUT" : "COMPLETED",
    });

  expect(sessions).toHaveLength(startPolicy === "reuse" ? 2 : 3);
  const originalA = sessions.find((item) => item.id === originalASessionId);
  const returnedA = sessions.find(
    (item) => item.agent_profile_id === profileA.id && item.is_primary,
  );
  const parkedB = sessions.find((item) => item.agent_profile_id === profileB.id);
  if (startPolicy === "reuse") {
    expect(returnedA).toMatchObject({
      id: originalASessionId,
      agent_profile_id: profileA.id,
      state: "WAITING_FOR_INPUT",
    });
  } else {
    expect(originalA).toMatchObject({
      agent_profile_id: profileA.id,
      is_primary: false,
      state: "WAITING_FOR_INPUT",
    });
    expect(returnedA).toMatchObject({ agent_profile_id: profileA.id, is_primary: true });
  }
  expect(parkedB).toMatchObject({
    agent_profile_id: profileB.id,
    is_primary: false,
    state: endPolicy === "park" ? "WAITING_FOR_INPUT" : "COMPLETED",
  });
  expect(returnedA).toBeDefined();
  await assertDesktopWorkflowSessionTabs({
    testPage,
    taskId: task.id,
    sessions,
    profileAId: profileA.id,
    profileBId: profileB.id,
    primarySessionId: returnedA!.id,
  });
}

test.use({ trace: "retain-on-failure" });

test.describe("Workflow agent profile switching", () => {
  test.afterEach(async ({ backend }, testInfo) => {
    if (testInfo.status === testInfo.expectedStatus) return;
    await testInfo.attach("workflow-agent-switch-backend.log", {
      path: backend.logPath,
      contentType: "text/plain",
    });
  });

  for (const scenario of PROFILE_SESSION_LIFECYCLE_SCENARIOS) {
    test(`${scenario.startPolicy} on start and ${scenario.endPolicy} on end saves, reloads, and applies independently`, async ({
      testPage,
      apiClient,
      seedData,
    }) => {
      test.setTimeout(120_000);
      await runProfileSessionLifecycleScenario(
        testPage,
        apiClient,
        seedData,
        scenario.startPolicy,
        scenario.endPolicy,
      );
    });
  }

  test("manual step move creates new session with step's agent profile", async ({
    apiClient,
    seedData,
  }) => {
    test.setTimeout(60_000);
    const { profileA, profileB } = await createProfiles(apiClient, seedData.agentProfileId);

    // Create workflow: Inbox → Step1 (profileA, auto_start) → Step2 (profileB, auto_start) → Done
    const workflow = await apiClient.createWorkflow(seedData.workspaceId, "Agent Switch Manual");
    const inbox = await apiClient.createWorkflowStep(workflow.id, "Inbox", 0);
    const step1 = await apiClient.createWorkflowStep(workflow.id, "Step1", 1);
    const step2 = await apiClient.createWorkflowStep(workflow.id, "Step2", 2);
    await apiClient.createWorkflowStep(workflow.id, "Done", 3);

    await apiClient.updateWorkflowStep(step1.id, {
      agent_profile_id: profileA.id,
      events: { on_enter: [{ type: "auto_start_agent" }] },
    });
    await apiClient.updateWorkflowStep(step2.id, {
      agent_profile_id: profileB.id,
      events: { on_enter: [{ type: "auto_start_agent" }] },
    });

    // Create task in Inbox (no auto_start)
    const task = await apiClient.createTask(seedData.workspaceId, "Manual Switch Task", {
      workflow_id: workflow.id,
      workflow_step_id: inbox.id,
      agent_profile_id: profileA.id,
      repository_ids: [seedData.repositoryId],
    });

    // Move to Step1 — triggers auto_start with profileA
    await apiClient.moveTask(task.id, workflow.id, step1.id);

    // Wait for first session
    const initialSessions = await pollSessions(apiClient, task.id, 1);
    expect(initialSessions.length).toBeGreaterThanOrEqual(1);
    expect(initialSessions[0].agent_profile_id).toBe(profileA.id);

    // Wait for the agent to actually settle rather than budgeting 3s for it.
    await expect
      .poll(
        async () => {
          const { sessions } = await apiClient.listTaskSessions(task.id);
          return sessions.some(
            (s) => s.state === "WAITING_FOR_INPUT" || s.state === "IDLE" || s.state === "RUNNING",
          );
        },
        { timeout: 30_000, message: "first session never became ready" },
      )
      .toBe(true);

    // Move task to Step2 — should create new session with profileB
    await apiClient.moveTask(task.id, workflow.id, step2.id);

    // Poll for second session
    const finalSessions = await pollSessions(apiClient, task.id, 2);
    expect(finalSessions.length).toBeGreaterThanOrEqual(2);

    // Sort by started_at to get chronological order
    finalSessions.sort((a, b) => a.started_at.localeCompare(b.started_at));

    // First session should be profileA (completed), second should be profileB
    expect(finalSessions[0].agent_profile_id).toBe(profileA.id);
    expect(finalSessions[1].agent_profile_id).toBe(profileB.id);
  });

  test("on_turn_start transition to step with agent override uses correct profile", async ({
    testPage,
    apiClient,
    seedData,
  }) => {
    test.setTimeout(60_000);
    const { profileA, profileB } = await createProfiles(apiClient, seedData.agentProfileId);

    // Backlog (on_turn_start: move_to_next) → Step1 (profileB)
    // Per PR #743, on_turn_start fires on user-message dispatch (not agent boot),
    // and on_turn_start transitions skip on_enter — the user's prompt is delivered
    // to the new step's profile via maybeSwitchSessionForProfile.
    const workflow = await apiClient.createWorkflow(
      seedData.workspaceId,
      "Agent Switch OnTurnStart",
    );
    const backlog = await apiClient.createWorkflowStep(workflow.id, "Backlog", 0);
    const step1 = await apiClient.createWorkflowStep(workflow.id, "Step1", 1);
    await apiClient.createWorkflowStep(workflow.id, "Done", 2);

    await apiClient.updateWorkflowStep(backlog.id, {
      events: { on_turn_start: [{ type: "move_to_next" }] },
    });
    await apiClient.updateWorkflowStep(step1.id, {
      agent_profile_id: profileB.id,
    });

    const task = await apiClient.createTaskWithAgent(
      seedData.workspaceId,
      "OnTurnStart Switch",
      profileA.id,
      {
        workflow_id: workflow.id,
        workflow_step_id: backlog.id,
        repository_ids: [seedData.repositoryId],
      },
    );

    // Wait for profileA session to be ready before sending the message
    // that triggers on_turn_start.
    await testPage.goto(`/t/${task.id}`);
    const session = new SessionPage(testPage);
    await expect(session.chat).toBeVisible({ timeout: 15_000 });
    await expect
      .poll(
        async () => {
          const { sessions } = await apiClient.listTaskSessions(task.id);
          return sessions.some((s) => s.state === "WAITING_FOR_INPUT");
        },
        { timeout: 30_000, message: "Waiting for profileA agent to be ready" },
      )
      .toBe(true);

    // The backend can settle before this page's WS subscription observes the
    // ready transition. Recover the persisted idle state before interacting
    // with the editor instead of racing the boot-hydrated starting UI.
    await session.waitForChatIdle({ timeout: 30_000 });

    // User message → dispatchPromptAsync → on_turn_start → move_to_next → Step1 (profileB)
    await session.sendMessage("hello");
    // The on-turn-start action can activate profileB before this assertion.
    // Check the submitted prompt on its original session across that handoff.
    await expect
      .poll(
        async () => {
          const { messages } = await apiClient.listSessionMessages(task.session_id!);
          return messages.some(
            (message) => message.author_type === "user" && message.content === "hello",
          );
        },
        { timeout: 10_000 },
      )
      .toBe(true);

    // Profile switch produces (or reuses) a session with profileB on this task.
    await expect
      .poll(
        async () => {
          const { sessions } = await apiClient.listTaskSessions(task.id);
          return sessions.some((s) => s.agent_profile_id === profileB.id);
        },
        { timeout: 30_000, message: "Waiting for profileB session after on_turn_start" },
      )
      .toBe(true);
  });

  test("auto-launches agent when step has profile override and prompt", async ({
    apiClient,
    seedData,
  }) => {
    test.setTimeout(60_000);
    const { profileA, profileB } = await createProfiles(apiClient, seedData.agentProfileId);

    // Step1 (profileA, auto_start, is_start) → Step2 (profileB, prompt but NO auto_start)
    const workflow = await apiClient.createWorkflow(
      seedData.workspaceId,
      "Agent Switch AutoLaunch",
    );
    const step1 = await apiClient.createWorkflowStep(workflow.id, "Step1", 0, {
      is_start_step: true,
    });
    const step2 = await apiClient.createWorkflowStep(workflow.id, "Step2", 1);
    await apiClient.createWorkflowStep(workflow.id, "Done", 2);

    await apiClient.updateWorkflowStep(step1.id, {
      agent_profile_id: profileA.id,
      events: { on_enter: [{ type: "auto_start_agent" }] },
    });
    // Step2 has profile + prompt but NO auto_start_agent — should still auto-launch
    await apiClient.updateWorkflowStep(step2.id, {
      agent_profile_id: profileB.id,
      prompt: "hello from step2",
    });

    const task = await apiClient.createTaskWithAgent(
      seedData.workspaceId,
      "AutoLaunch Task",
      profileA.id,
      {
        workflow_id: workflow.id,
        workflow_step_id: step1.id,
        repository_ids: [seedData.repositoryId],
      },
    );

    // Wait for Step1 agent to finish
    await expect
      .poll(
        async () => {
          const { sessions } = await apiClient.listTaskSessions(task.id);
          return sessions.some((s) => s.state === "WAITING_FOR_INPUT");
        },
        { timeout: 10_000, message: "no session reached WAITING_FOR_INPUT" },
      )
      .toBe(true);

    // Move to Step2 — should auto-launch agent despite no auto_start_agent
    await apiClient.moveTask(task.id, workflow.id, step2.id);

    // Poll until a session with profileB progresses past CREATED (agent launched).
    // The agent launch is async (goroutine), so we need to wait for state progression.
    await expect
      .poll(
        async () => {
          const { sessions } = await apiClient.listTaskSessions(task.id);
          const step2Session = sessions.find((s) => s.agent_profile_id === profileB.id);
          if (!step2Session || step2Session.state === "CREATED") return "CREATED";
          return step2Session.state;
        },
        { timeout: 30_000, message: "Waiting for step2 agent to launch past CREATED" },
      )
      .not.toBe("CREATED");
  });

  test("manual New Agent picker overrides the pinned workflow profile", async ({
    testPage,
    apiClient,
    seedData,
  }) => {
    test.setTimeout(120_000);
    const { profileA, profileB } = await createProfiles(apiClient, seedData.agentProfileId);

    const workflow = await apiClient.createWorkflow(seedData.workspaceId, "Manual Profile Picker");
    const step1 = await apiClient.createWorkflowStep(workflow.id, "Step1", 0, {
      is_start_step: true,
    });
    await apiClient.createWorkflowStep(workflow.id, "Done", 1);
    await apiClient.updateWorkflowStep(step1.id, {
      agent_profile_id: profileA.id,
      events: { on_enter: [{ type: "auto_start_agent" }] },
    });

    const task = await apiClient.createTaskWithAgent(
      seedData.workspaceId,
      "Manual Profile Picker Task",
      profileA.id,
      {
        workflow_id: workflow.id,
        workflow_step_id: step1.id,
        repository_ids: [seedData.repositoryId],
      },
    );

    const initialSessions = await pollSessions(apiClient, task.id, 1, 60_000);
    const profileASession = initialSessions.find((item) => item.agent_profile_id === profileA.id);
    expect(profileASession).toBeDefined();

    const ws = watchWs(testPage);
    await testPage.goto(`/t/${task.id}`);
    const session = new SessionPage(testPage);
    await session.waitForLoad();
    await session.openNewSessionDialog();

    const dialog = session.newSessionDialog();
    await expect(dialog).toBeVisible({ timeout: 10_000 });
    const selector = dialog.getByTestId("agent-profile-selector");
    await expect(selector).toBeVisible({ timeout: 10_000 });
    await selector.click();

    const listbox = testPage.getByRole("listbox");
    await expect(listbox.getByRole("option", { name: profileB.name, exact: false })).toBeVisible({
      timeout: 10_000,
    });
    await listbox.getByRole("option", { name: profileB.name, exact: false }).click();
    await expect(selector).toContainText(profileB.name);

    await session.newSessionPromptInput().fill("/e2e:simple-message");
    const sessionCreated = ws.waitForEvent("session.state_changed", {
      where: (payload) =>
        payload.task_id === task.id &&
        payload.agent_profile_id === profileB.id &&
        payload.new_state === "CREATED",
    });
    await session.newSessionStartButton().click();
    await expect(dialog).not.toBeVisible({ timeout: 15_000 });

    const sessionCreatedFrame = await sessionCreated;
    const profileBSessionId = String(sessionCreatedFrame.payload.session_id ?? "");
    expect(profileBSessionId).not.toBe("");

    const finalSessions = await pollSessions(apiClient, task.id, 2, 60_000);
    const profileBSession = finalSessions.find((item) => item.id === profileBSessionId);
    expect(profileBSession?.agent_profile_id).toBe(profileB.id);

    const profileBTab = session.sessionTabBySessionId(profileBSessionId);
    await expect(profileBTab).toBeVisible({ timeout: 30_000 });
    // Session tabs use the active model as their title. The API assertion
    // above proves the selected profile; the stable session-id locator proves
    // that the corresponding tab was mounted without coupling this test to
    // display-title resolution.
  });

  /**
   * Verifies the switchSessionForStep WS event fix: when a task is manually moved
   * to a step with a different agent profile, the new session is created and
   * promoted to primary.
   *
   * Note: Per PR #743 (pinnedSessionId), navigating to /t/<taskId> calls
   * setActiveSession which pins the initial primary. Workflow profile switches
   * no longer yank focus from a pinned session, so this test asserts on the
   * primary star indicator (not the active dockview tab).
   */
  test("manual step move promotes new agent session to primary", async ({
    testPage,
    apiClient,
    seedData,
  }) => {
    // Two agent boots (git worktree checkouts) — one before the move, one after —
    // can outlast the default budget under CI shard contention; give headroom.
    test.setTimeout(180_000);
    const { profileA, profileB } = await createProfiles(apiClient, seedData.agentProfileId);

    // Step1 (profileA, auto_start, is_start) → Step2 (profileB, auto_start)
    const workflow = await apiClient.createWorkflow(seedData.workspaceId, "Active Tab Switch");
    const step1 = await apiClient.createWorkflowStep(workflow.id, "Step1", 0, {
      is_start_step: true,
    });
    const step2 = await apiClient.createWorkflowStep(workflow.id, "Step2", 1);
    await apiClient.createWorkflowStep(workflow.id, "Done", 2);

    await apiClient.updateWorkflowStep(step1.id, {
      agent_profile_id: profileA.id,
      events: { on_enter: [{ type: "auto_start_agent" }] },
    });
    await apiClient.updateWorkflowStep(step2.id, {
      agent_profile_id: profileB.id,
      events: { on_enter: [{ type: "auto_start_agent" }] },
    });

    const task = await apiClient.createTaskWithAgent(
      seedData.workspaceId,
      "Tab Switch Task",
      profileA.id,
      {
        workflow_id: workflow.id,
        workflow_step_id: step1.id,
        repository_ids: [seedData.repositoryId],
      },
    );

    // Navigate and wait for first session
    await testPage.goto(`/t/${task.id}`);
    const session = new SessionPage(testPage);
    await expect(session.chat).toBeVisible({ timeout: 15_000 });

    await test.step("initial task creation uses step's agent profile for the session tab", async () => {
      const initialSessions = await pollSessions(apiClient, task.id, 1, 60_000);
      const profileASession = initialSessions.find((item) => item.agent_profile_id === profileA.id);
      expect(profileASession).toBeDefined();
      await expect(session.sessionTabBySessionId(profileASession!.id)).toBeVisible({
        timeout: 60_000,
      });
    });

    // Wait for agent to be ready (WAITING_FOR_INPUT)
    await expect
      .poll(
        async () => {
          const { sessions } = await apiClient.listTaskSessions(task.id);
          return sessions.some((s) => s.state === "WAITING_FOR_INPUT");
        },
        { timeout: 60_000, message: "Waiting for agent to be ready" },
      )
      .toBe(true);

    const step1EnvironmentId = await waitForSessionEnvironmentId(apiClient, task.id, profileA.id);

    // Move through the visible workflow stepper — this triggers profileB's launch.
    await session.moveToWorkflowStep({ id: step2.id, name: "Step2" });

    // The new Profile B session tab should appear and the primary star should move to it.
    // The active tab stays on Profile A because the SSR-load pin protects it.
    const profileBSession =
      await test.step("manual step move updates chat UI to show new agent profile", async () => {
        const finalSessions = await pollSessions(apiClient, task.id, 2, 60_000);
        const replacement = finalSessions.find((item) => item.agent_profile_id === profileB.id);
        expect(replacement).toBeDefined();
        await expect(session.sessionTabBySessionId(replacement!.id)).toBeVisible({
          timeout: 60_000,
        });
        return replacement!;
      });
    await test.step("primary star icon appears on new session tab after step move", async () => {
      await expect(session.primaryStarInSessionTab(profileBSession.id)).toBeVisible({
        timeout: 60_000,
      });
    });
    await test.step("new session inherits task_environment_id from old session", async () => {
      const finalSessions = await pollSessionsForEnvironmentInheritance(
        apiClient,
        task.id,
        profileA.id,
        profileB.id,
      );
      const replacement = finalSessions.find((item) => item.agent_profile_id === profileB.id);
      expect(replacement).toBeDefined();
      expect(replacement?.task_environment_id).toBe(step1EnvironmentId);
    });
  });

  /**
   * Verifies that an on_turn_complete cascade that switches agent profiles
   * promotes the new session to primary.
   *
   * Note: pinned tabs are preserved while their session is non-terminal; this
   * cascade can terminal-handoff to the replacement, so assert the durable
   * primary star marker rather than active-tab timing.
   */
  test("on_turn_complete cascade promotes new agent session to primary", async ({
    testPage,
    apiClient,
    seedData,
  }) => {
    // Cascade boots two agents sequentially (step1 turn, then step2 on move_to_next);
    // under CI shard contention that can outlast the default budget — give headroom.
    test.setTimeout(180_000);
    const { profileA, profileB } = await createProfiles(apiClient, seedData.agentProfileId);

    // Step1 (profileA, auto_start, move_to_next) → Step2 (profileB, auto_start)
    const workflow = await apiClient.createWorkflow(seedData.workspaceId, "Cascade Tab Switch");
    const inbox = await apiClient.createWorkflowStep(workflow.id, "Inbox", 0);
    const step1 = await apiClient.createWorkflowStep(workflow.id, "Step1", 1);
    const step2 = await apiClient.createWorkflowStep(workflow.id, "Step2", 2);
    await apiClient.createWorkflowStep(workflow.id, "Done", 3);

    await apiClient.updateWorkflowStep(step1.id, {
      agent_profile_id: profileA.id,
      prompt: 'e2e:delay(1000)\ne2e:message("step1 done")',
      events: {
        on_enter: [{ type: "auto_start_agent" }],
        on_turn_complete: [{ type: "move_to_next" }],
      },
    });
    await apiClient.updateWorkflowStep(step2.id, {
      agent_profile_id: profileB.id,
      events: { on_enter: [{ type: "auto_start_agent" }] },
    });

    const task = await apiClient.createTask(seedData.workspaceId, "Cascade Tab Task", {
      workflow_id: workflow.id,
      workflow_step_id: inbox.id,
      agent_profile_id: profileA.id,
      repository_ids: [seedData.repositoryId],
    });

    // Navigate to task page first so WS is connected
    await testPage.goto(`/t/${task.id}`);
    const session = new SessionPage(testPage);
    await expect(session.chat).toBeVisible({ timeout: 15_000 });

    // Move to Step1 → auto_start with profileA → on_turn_complete → Step2 (profileB)
    await apiClient.moveTask(task.id, workflow.id, step1.id);

    // After the cascade, the Profile B session tab should appear and own the primary star.
    const finalSessions = await pollSessions(apiClient, task.id, 2, 90_000);
    await test.step("on_turn_complete transition creates new session with next step's agent profile", async () => {
      expect(finalSessions.length).toBeGreaterThanOrEqual(2);
      const chronological = [...finalSessions].sort((a, b) =>
        a.started_at.localeCompare(b.started_at),
      );
      expect(chronological[0].agent_profile_id).toBe(profileA.id);
      expect(chronological[1].agent_profile_id).toBe(profileB.id);
    });
    const profileBSession = finalSessions.find((item) => item.agent_profile_id === profileB.id);
    expect(profileBSession).toBeDefined();
    const profileBTab = session.sessionTabBySessionId(profileBSession!.id);
    await expect(profileBTab).toBeVisible({ timeout: 90_000 });
    await expect(session.primaryStarInSessionTab(profileBSession!.id)).toBeVisible({
      timeout: 90_000,
    });
  });

  /**
   * Verifies that moving to a step with NO agent_profile override keeps the
   * active workflow-spawned agent instead of silently reverting to the task's
   * original default profile.
   */
  test("moving to step without agent override preserves workflow agent", async ({
    testPage,
    apiClient,
    seedData,
  }) => {
    test.setTimeout(180_000);
    const { profileA, profileB } = await createProfiles(apiClient, seedData.agentProfileId);

    // Step1 (profileB, auto_start) → Step2 (NO override, auto_start)
    // Task created with profileA → Step1 overrides to profileB → Step2 preserves profileB.
    const workflow = await apiClient.createWorkflow(seedData.workspaceId, "Revert Agent Test");
    const step1 = await apiClient.createWorkflowStep(workflow.id, "Step1", 0, {
      is_start_step: true,
    });
    const step2 = await apiClient.createWorkflowStep(workflow.id, "Step2", 1);
    await apiClient.createWorkflowStep(workflow.id, "Done", 2);

    await apiClient.updateWorkflowStep(step1.id, {
      agent_profile_id: profileB.id,
      events: { on_enter: [{ type: "auto_start_agent" }] },
    });
    // Step2 has NO agent_profile_id — it should not force a default-profile switch.
    await apiClient.updateWorkflowStep(step2.id, {
      events: { on_enter: [{ type: "auto_start_agent" }] },
    });

    const task = await apiClient.createTaskWithAgent(
      seedData.workspaceId,
      "Revert Agent Task",
      profileA.id,
      {
        workflow_id: workflow.id,
        workflow_step_id: step1.id,
        repository_ids: [seedData.repositoryId],
      },
    );

    await testPage.goto(`/t/${task.id}`);
    const session = new SessionPage(testPage);
    await expect(session.chat).toBeVisible({ timeout: 15_000 });

    // Wait for the Profile B session (Step1 override) to be ready.
    const initialSessions = await pollSessions(apiClient, task.id, 1, 60_000);
    const profileBSession = initialSessions.find((item) => item.agent_profile_id === profileB.id);
    expect(profileBSession).toBeDefined();
    const profileBTab = session.sessionTabBySessionId(profileBSession!.id);
    await expect(profileBTab).toBeVisible({ timeout: 60_000 });
    await expect
      .poll(
        async () => {
          const { sessions } = await apiClient.listTaskSessions(task.id);
          return sessions.some((s) => s.state === "WAITING_FOR_INPUT");
        },
        { timeout: 60_000, message: "Waiting for agent to be ready" },
      )
      .toBe(true);

    // Move to Step2 (no override) — should preserve profileB.
    await apiClient.moveTask(task.id, workflow.id, step2.id);

    // The existing Profile B session should remain primary, and no default-profile
    // session should appear just because the target step omitted an override.
    await expect
      .poll(
        async () => {
          const { sessions } = await apiClient.listTaskSessions(task.id);
          const profileBSessions = sessions.filter((s) => s.agent_profile_id === profileB.id);
          const profileASessions = sessions.filter((s) => s.agent_profile_id === profileA.id);
          return {
            profileBPrimary: profileBSessions.some((s) => s.is_primary),
            profileBCompleted: profileBSessions.some((s) => s.state === "COMPLETED"),
            profileACount: profileASessions.length,
          };
        },
        { timeout: 60_000, message: "Waiting for workflow agent to stay primary" },
      )
      .toEqual({ profileBPrimary: true, profileBCompleted: false, profileACount: 0 });
    await expect(profileBTab).toBeVisible({ timeout: 60_000 });
  });

  /**
   * A user manually adds a session with a different agent (the "New Agent"
   * button), and the active step has on_turn_complete: move_to_next with the
   * next step having no agent override. The user's explicit profileB choice
   * must win — we must NOT silently respawn a profileA session after each
   * completed turn.
   */
  test("user-added agent session is not respawned to task default on turn complete", async ({
    apiClient,
    seedData,
  }) => {
    test.setTimeout(60_000);
    const { profileA, profileB } = await createProfiles(apiClient, seedData.agentProfileId);

    // Step1: no override, auto_start + on_turn_complete → next.
    // Step2: no override (this is the trigger condition for the bug).
    const workflow = await apiClient.createWorkflow(seedData.workspaceId, "Respawn Regression");
    const step1 = await apiClient.createWorkflowStep(workflow.id, "Step1", 0, {
      is_start_step: true,
    });
    const step2 = await apiClient.createWorkflowStep(workflow.id, "Step2", 1);
    await apiClient.createWorkflowStep(workflow.id, "Done", 2);

    // step1 has auto_start + on_turn_complete:move_to_next but NO startup
    // prompt — a prompt would race the user's New Agent launch and could
    // advance the task to step2 before the user-added session even exists,
    // letting this test pass without exercising the bug path.
    await apiClient.updateWorkflowStep(step1.id, {
      events: {
        on_enter: [{ type: "auto_start_agent" }],
        on_turn_complete: [{ type: "move_to_next" }],
      },
    });
    // step2 deliberately has no agent_profile_id and no on_enter.

    // Task is created with profileA as the default agent.
    const task = await apiClient.createTaskWithAgent(
      seedData.workspaceId,
      "Respawn Regression Task",
      profileA.id,
      {
        workflow_id: workflow.id,
        workflow_step_id: step1.id,
        repository_ids: [seedData.repositoryId],
      },
    );

    // Wait for the auto-started profileA session to be ready AND confirm the
    // task is still on step1 — without a startup prompt the only way to
    // advance is via the user-added session's turn-complete below.
    await expect
      .poll(
        async () => {
          const { sessions } = await apiClient.listTaskSessions(task.id);
          return sessions.find((s) => s.agent_profile_id === profileA.id)?.state ?? "";
        },
        { timeout: 30_000, message: "Waiting for profileA session to be ready" },
      )
      .toBe("WAITING_FOR_INPUT");
    await expect
      .poll(async () => (await apiClient.getTask(task.id)).workflow_step_id, {
        timeout: 5_000,
        message: "Task should still be on step1 before New Agent",
      })
      .toBe(step1.id);

    // User clicks "New Agent" — launch a profileB session on the same task.
    await apiClient.launchSession({
      task_id: task.id,
      agent_profile_id: profileB.id,
      prompt: 'e2e:message("hello from B")',
      intent: "start",
    });

    // Wait for the on_turn_complete handler to advance the task to Step2 —
    // a deterministic signal that the handler ran (and either spawned a new
    // session, the bug, or correctly did not).
    await expect
      .poll(
        async () => {
          const t = await apiClient.getTask(task.id);
          return t.workflow_step_id;
        },
        { timeout: 30_000, message: "Waiting for task to advance to step2" },
      )
      .toBe(step2.id);

    // The handler runs in a goroutine after the step-id write, so a buggy
    // respawn could land a few moments after the advance is visible. Sample
    // the session count repeatedly across a short window and fail fast if
    // it ever exceeds 2. `expect.poll(...).toBe(2)` would return on the
    // first matching sample and miss a delayed respawn — we need to prove
    // the count *stays* at 2.
    const stabilityWindowMs = 3_000;
    const stabilityStart = Date.now();
    while (Date.now() - stabilityStart < stabilityWindowMs) {
      const { sessions: stableSessions } = await apiClient.listTaskSessions(task.id);
      expect(stableSessions.length, "no extra session should spawn within stability window").toBe(
        2,
      );
      await dwell(
        250,
        "poll-interval",
        "sampling interval for the stability window above; the assertion is that no extra session appears during it, so the loop keeps sampling across real elapsed time",
      );
    }

    // Critical assertion: no extra profileA session was spawned after the
    // user's profileB turn completed. The task must still have exactly two
    // sessions (the original profileA and the user-added profileB).
    const { sessions } = await apiClient.listTaskSessions(task.id);
    const profileASessions = sessions.filter((s) => s.agent_profile_id === profileA.id);
    const profileBSessions = sessions.filter((s) => s.agent_profile_id === profileB.id);
    expect(profileBSessions.length).toBe(1);
    expect(profileASessions.length).toBe(1);
  });

  test("reset context checkbox is disabled when step has agent profile override", async ({
    testPage,
    apiClient,
    seedData,
  }) => {
    const { profileA } = await createProfiles(apiClient, seedData.agentProfileId);
    const stepId = seedData.steps[0].id;

    try {
      // Ensure clean state
      await apiClient.updateWorkflowStep(stepId, { agent_profile_id: "" });

      const page = new WorkflowSettingsPage(testPage);
      await page.goto(seedData.workspaceId);

      const card = await page.findWorkflowCard("E2E Workflow");
      await expect(card).toBeVisible();

      // Click first step to open config panel
      const stepNodes = card.locator(".group.relative");
      await stepNodes.first().click();

      // Reset context checkbox should be enabled (no agent profile set)
      const resetCheckbox = card.getByRole("checkbox", { name: "Reset agent context" });
      await expect(resetCheckbox).toBeEnabled();

      // Set an agent profile on this step via API
      await apiClient.updateWorkflowStep(stepId, { agent_profile_id: profileA.id });

      // Reload and re-open the step
      await page.goto(seedData.workspaceId);
      const reloadedCard = await page.findWorkflowCard("E2E Workflow");
      const reloadedSteps = reloadedCard.locator(".group.relative");
      await reloadedSteps.first().click();

      // Reset context checkbox should be disabled
      const reloadedCheckbox = reloadedCard.getByRole("checkbox", {
        name: "Reset agent context",
      });
      await expect(reloadedCheckbox).toBeDisabled();
    } finally {
      // Always clean up the seeded step to avoid leaking into other tests
      await apiClient.updateWorkflowStep(stepId, { agent_profile_id: "" });
    }
  });
});
