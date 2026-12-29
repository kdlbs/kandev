import { waitForActiveTaskSession } from "../../helpers/session-store";
import { test, expect } from "../../fixtures/test-base";
import { KanbanPage } from "../../pages/kanban-page";
import { waitForSessionDone } from "../../helpers/session";
import { watchWs } from "../../helpers/causal-waits";

const DONE_STATES = ["COMPLETED", "WAITING_FOR_INPUT"];

const CREATE_PLAN_SCRIPT = [
  'e2e:thinking("creating plan")',
  "e2e:delay(100)",
  'e2e:mcp:kandev:create_task_plan_kandev({"task_id":"{task_id}","content":"## Preview Plan\\n\\nStep one","title":"Plan v1"})',
  "e2e:delay(100)",
  'e2e:message("plan created")',
].join("\n");

/**
 * Tests the session tabs on the kanban right-side preview panel:
 * - Every session of the task shows up as a tab
 * - Clicking a tab switches the rendered session body and updates the URL
 * - Right-clicking a tab opens the same lifecycle menu as the full-page view
 *
 * Session creation is deliberately NOT exposed in the preview panel — that
 * still lives on the full-page task view.
 */
test.describe("Preview session tabs", () => {
  test("shows all sessions as tabs and switches between them", async ({
    testPage,
    apiClient,
    seedData,
  }) => {
    test.setTimeout(180_000);

    // This fixture owns primary selection. Workflow automation must not replace
    // that selection after a session finishes.
    const workflow = await apiClient.createWorkflow(seedData.workspaceId, "Preview tabs");
    const step = await apiClient.createWorkflowStep(workflow.id, "Review", 0, {
      is_start_step: true,
    });

    // 1. Create a task — first session becomes primary.
    // Task descriptions use the scenario registry (`/e2e:<name>`), so we pick a
    // scenario with a unique, agent-only response string to avoid prompt/response
    // text collisions in `getByText` assertions.
    const task = await apiClient.createTaskWithAgent(
      seedData.workspaceId,
      "Preview Tabs Task",
      seedData.agentProfileId,
      {
        description: "/e2e:simple-message",
        workflow_id: workflow.id,
        workflow_step_id: step.id,
        repository_ids: [seedData.repositoryId],
      },
    );

    // 2. Wait for first session to finish.
    await expect
      .poll(
        async () => {
          const { sessions } = await apiClient.listTaskSessions(task.id);
          return DONE_STATES.includes(sessions[0]?.state);
        },
        { timeout: 30_000, message: "Waiting for first session to finish" },
      )
      .toBe(true);

    const { sessions: afterFirst } = await apiClient.listTaskSessions(task.id);
    const initialSessionId = afterFirst[0]?.id;
    if (!initialSessionId) throw new Error("Initial session not created");

    // 3. Launch a second session through the same WS API path the UI uses.
    // This spec is about preview tabs, not dialog mechanics, so it avoids the
    // separate new-session-dialog UI surface which has its own dedicated tests.
    const launched = await apiClient.launchSession(
      {
        task_id: task.id,
        agent_profile_id: seedData.agentProfileId,
        executor_profile_id: seedData.worktreeExecutorProfileId,
        workflow_step_id: step.id,
        prompt: 'e2e:message("secondary-session-response")',
      },
      60_000,
    );

    // 4. Wait for the launched second session to finish.
    await waitForSessionDone(
      apiClient,
      task.id,
      launched.session_id,
      "Waiting for second session to finish",
      60_000,
    );

    await apiClient.setPrimarySession(initialSessionId);
    await expect
      .poll(() => apiClient.getTask(task.id).then((current) => current.primary_session_id), {
        timeout: 30_000,
        message: "the original session should become primary before opening the preview",
      })
      .toBe(initialSessionId);

    const { sessions: afterSecond } = await apiClient.listTaskSessions(task.id);
    expect(afterSecond.map((session) => session.id)).toEqual(
      expect.arrayContaining([initialSessionId, launched.session_id]),
    );
    const primaryId = initialSessionId;
    const secondaryId = launched.session_id;
    const responseBySessionId: Record<string, string> = {
      [initialSessionId]: "simple mock response",
      [launched.session_id]: "secondary-session-response",
    };
    const primaryResponse = responseBySessionId[primaryId];
    const secondaryResponse = responseBySessionId[secondaryId];
    if (!primaryResponse || !secondaryResponse) {
      throw new Error("Session response markers do not match the task sessions");
    }

    // Mark the older session primary before the full page load so the fixture
    // checks the persisted default independently of launch-time promotion.
    expect(primaryId).toBe(initialSessionId);

    const kanban = new KanbanPage(testPage);

    // 5. Enable preview-on-click and open the kanban board.
    await apiClient.saveUserSettings({ enable_preview_on_click: true });
    await kanban.goto(workflow.id);

    const previewCard = kanban.taskCardByTitle("Preview Tabs Task");
    await expect(previewCard).toBeVisible({ timeout: 10_000 });
    await expect(previewCard.getByRole("button", { name: "Open full page" })).toBeVisible({
      timeout: 10_000,
    });
    await expect
      .poll(
        () =>
          testPage.evaluate((taskId) => {
            type KandevStore = {
              getState: () => {
                kanban: { tasks: { id: string; primarySessionId?: string | null }[] };
              };
            };
            const store = (window as unknown as { __KANDEV_E2E_STORE__?: KandevStore })
              .__KANDEV_E2E_STORE__;
            return store?.getState().kanban.tasks.find((task) => task.id === taskId)
              ?.primarySessionId;
          }, task.id),
        { timeout: 15_000, message: "Waiting for the board task's primary session projection" },
      )
      .toBe(primaryId);
    await previewCard.click();

    // 6. Preview panel + both tabs are visible.
    const previewPanel = testPage.getByTestId("task-preview-panel");
    await expect(previewPanel).toBeVisible({ timeout: 10_000 });

    const primaryTab = testPage.getByTestId(`preview-session-tab-${primaryId}`);
    const secondaryTab = testPage.getByTestId(`preview-session-tab-${secondaryId}`);
    await expect(primaryTab).toBeVisible({ timeout: 10_000 });
    await expect(secondaryTab).toBeVisible();

    // 7. The currently selected session is active and its matching response is visible.
    const activeSessionTab = previewPanel.locator(
      '[data-testid^="preview-session-tab-"][data-state="active"]',
    );
    await expect(activeSessionTab).toHaveCount(1);
    const activeTestId = await activeSessionTab.getAttribute("data-testid");
    const activeSessionId = activeTestId?.replace("preview-session-tab-", "");
    if (activeSessionId !== primaryId && activeSessionId !== secondaryId) {
      throw new Error("Preview selected a session tab that does not belong to this task");
    }
    const inactiveSessionId = activeSessionId === primaryId ? secondaryId : primaryId;
    const activeResponse = responseBySessionId[activeSessionId];
    const inactiveResponse = responseBySessionId[inactiveSessionId];
    const initiallyActiveTab = testPage.getByTestId(`preview-session-tab-${activeSessionId}`);
    const inactiveTab = testPage.getByTestId(`preview-session-tab-${inactiveSessionId}`);
    await expect(previewPanel.getByText(activeResponse, { exact: false }).first()).toBeVisible();

    // 8. Clicking the other session tab switches both the active state and content.
    await inactiveTab.click();
    await expect(inactiveTab).toHaveAttribute("data-state", "active");
    await expect(initiallyActiveTab).toHaveAttribute("data-state", "inactive");
    await expect(previewPanel.getByText(inactiveResponse, { exact: false }).first()).toBeVisible();
    await expect(previewPanel.getByText(activeResponse, { exact: false })).not.toBeVisible();
    await expect(testPage).toHaveURL(new RegExp(`sessionId=${inactiveSessionId}`), {
      timeout: 5_000,
    });

    // 9. Read-only tab bar: no close buttons and no add button are rendered.
    await expect(testPage.getByTestId(`preview-session-tab-close-${primaryId}`)).toHaveCount(0);
    await expect(testPage.getByTestId(`preview-session-tab-close-${secondaryId}`)).toHaveCount(0);
    await expect(previewPanel.getByRole("button", { name: "+" })).toHaveCount(0);
  });
});

/**
 * Verifies the lazy-workspace-setup behavior: opening the kanban preview for
 * a task with no sessions auto-launches one (using the workspace default agent
 * profile) so the user lands on a usable agent tab instead of the
 * "No agents yet." dead-end.
 */
test.describe("Preview auto-prepare", () => {
  test("auto-starts a session when previewing a task with no sessions", async ({
    testPage,
    apiClient,
    seedData,
  }) => {
    test.setTimeout(120_000);

    // 1. Make sure the workspace has a default agent profile so the preview
    //    can resolve one to start. The seed creates an agent profile but
    //    doesn't necessarily wire it as the workspace default.
    await apiClient.updateWorkspace(seedData.workspaceId, {
      default_agent_profile_id: seedData.agentProfileId,
    });

    // 2. Create a task with NO agent — it lands on the kanban with 0 sessions.
    const task = await apiClient.createTask(seedData.workspaceId, "Auto Prepare Task", {
      workflow_id: seedData.workflowId,
      workflow_step_id: seedData.startStepId,
      repository_ids: [seedData.repositoryId],
    });

    // Sanity-check the precondition: the freshly created task must have no
    // sessions. Otherwise the "auto-prepare" path is never exercised.
    const before = await apiClient.listTaskSessions(task.id);
    expect(before.sessions ?? []).toHaveLength(0);

    // 3. Enable preview-on-click and open the kanban.
    await apiClient.saveUserSettings({ enable_preview_on_click: true });
    const kanban = new KanbanPage(testPage);
    await kanban.goto();

    const card = kanban.taskCard(task.id);
    await expect(card).toBeVisible({ timeout: 10_000 });
    await card.click();

    // 4. Preview panel renders. The empty "No agents yet." state must NOT
    //    appear at any point — the user should see "Preparing workspace…"
    //    bridging the gap and then the session tab.
    const previewPanel = testPage.getByTestId("task-preview-panel");
    await expect(previewPanel).toBeVisible({ timeout: 10_000 });
    await expect(previewPanel.getByTestId("preview-empty-state")).toHaveCount(0);

    // 5. Eventually a session tab appears for the auto-started session.
    const sessionTab = previewPanel.locator('[data-testid^="preview-session-tab-"]');
    await expect(sessionTab.first()).toBeVisible({ timeout: 30_000 });

    // 6. The auto-launched session is reflected in the backend.
    await expect
      .poll(
        async () => {
          const { sessions } = await apiClient.listTaskSessions(task.id);
          return sessions.length;
        },
        { timeout: 30_000, message: "Waiting for auto-prepared session to be created" },
      )
      .toBeGreaterThan(0);
  });

  // Regression test for the snapshot/PR-review case: tasks that don't carry
  // their own metadata.agent_profile_id used to dead-end on "No agents yet."
  // The resolver now also walks the workflow step → workflow chain, so a step
  // with its own agent_profile_id is enough to auto-start even when the task
  // and workspace have nothing set.
  test("auto-starts using the workflow step's agent_profile_id when task has none", async ({
    testPage,
    apiClient,
    seedData,
  }) => {
    test.setTimeout(120_000);

    // 1. Create a second agent profile distinct from the seeded one so we can
    //    prove the resolver picked the step's profile (not the workspace
    //    default that the previous test in this file may have left set).
    const { agents } = await apiClient.listAgents();
    const stepProfile = await apiClient.createAgentProfile(agents[0].id, "Step Profile", {
      model: "mock-fast",
    });

    // 2. Pin that profile on the start step. The workspace default is left
    //    alone — whether or not it is set, the step value must win.
    await apiClient.updateWorkflowStep(seedData.startStepId, {
      agent_profile_id: stepProfile.id,
    });

    // 3. Task with NO agent and NO metadata override — the only place a
    //    profile can come from is the step.
    const task = await apiClient.createTask(seedData.workspaceId, "Step Profile Task", {
      workflow_id: seedData.workflowId,
      workflow_step_id: seedData.startStepId,
      repository_ids: [seedData.repositoryId],
    });

    const before = await apiClient.listTaskSessions(task.id);
    expect(before.sessions ?? []).toHaveLength(0);

    await apiClient.saveUserSettings({ enable_preview_on_click: true });
    const kanban = new KanbanPage(testPage);
    await kanban.goto();

    const card = kanban.taskCard(task.id);
    await expect(card).toBeVisible({ timeout: 10_000 });
    await card.click();

    // 4. Preview panel opens and skips the empty state.
    const previewPanel = testPage.getByTestId("task-preview-panel");
    await expect(previewPanel).toBeVisible({ timeout: 10_000 });
    await expect(previewPanel.getByTestId("preview-empty-state")).toHaveCount(0);

    // 5. A session tab appears for the auto-started session.
    const sessionTab = previewPanel.locator('[data-testid^="preview-session-tab-"]');
    await expect(sessionTab.first()).toBeVisible({ timeout: 30_000 });

    // 6. The auto-launched session uses the STEP's profile, not the workspace
    //    default — this is the regression-bait assertion that proves the
    //    backend session.ensure resolution chain (task metadata → step → workflow
    //    → workspace default) honors the step override.
    await expect
      .poll(
        async () => {
          const { sessions } = await apiClient.listTaskSessions(task.id);
          return sessions[0]?.agent_profile_id ?? null;
        },
        { timeout: 30_000, message: "Waiting for session created with step's profile" },
      )
      .toBe(stepProfile.id);

    // Restore the workflow step's agent_profile_id to null so subsequent
    // tests don't inherit a stale step-level override. The per-test
    // cleanupTestProfiles deletes stepProfile, but it doesn't touch the
    // workflow step itself; without this reset the next test creates a
    // task whose session resolves the (now-deleted) stepProfile.id and
    // fails with "agent profile not found".
    await apiClient
      .updateWorkflowStep(seedData.startStepId, { agent_profile_id: "" })
      .catch(() => undefined);
  });
});

/**
 * Right-clicking a preview session tab must open the same lifecycle menu as
 * the full-page task view (rename, set primary, stop/resume, delete, share,
 * handoff) — minus Close Others, which has no meaning in a tab bar that's
 * just a session switcher. Mirrors `e2e/tests/session/session-tab-rename.spec.ts`.
 */
test.describe("Preview session tab context menu", () => {
  test("opens the lifecycle menu on right-click and renames through it", async ({
    testPage,
    apiClient,
    seedData,
  }) => {
    test.setTimeout(120_000);

    const task = await apiClient.createTaskWithAgent(
      seedData.workspaceId,
      "Preview Tab Menu Task",
      seedData.agentProfileId,
      {
        description: "/e2e:simple-message",
        workflow_id: seedData.workflowId,
        workflow_step_id: seedData.startStepId,
        repository_ids: [seedData.repositoryId],
      },
    );

    await expect
      .poll(
        async () => {
          const { sessions } = await apiClient.listTaskSessions(task.id);
          return DONE_STATES.includes(sessions[0]?.state);
        },
        { timeout: 30_000, message: "Waiting for session to finish" },
      )
      .toBe(true);

    const { sessions } = await apiClient.listTaskSessions(task.id);
    const sessionId = sessions[0].id;

    await apiClient.renameSession(sessionId, "Opus 5.6 · Review");
    await apiClient.saveUserSettings({ enable_preview_on_click: true });
    const kanban = new KanbanPage(testPage);
    const wsWatcher = watchWs(testPage);
    await kanban.goto();

    const previewCard = kanban.taskCardByTitle("Preview Tab Menu Task");
    await expect(previewCard).toBeVisible({ timeout: 10_000 });
    await previewCard.click();

    const previewPanel = testPage.getByTestId("task-preview-panel");
    await expect(previewPanel).toBeVisible({ timeout: 10_000 });

    const tab = testPage.getByTestId(`preview-session-tab-${sessionId}`);
    await expect(tab).toBeVisible({ timeout: 10_000 });

    // Sole session of the task is primary by default — the menu must reflect
    // that (Set as Primary disabled) and offer the full lifecycle set, minus
    // Close Others.
    await tab.click({ button: "right" });
    await expect(testPage.getByRole("menuitem", { name: "Rename…" })).toBeVisible();
    const setPrimary = testPage.getByRole("menuitem", { name: "Set as Primary" });
    await expect(setPrimary).toBeVisible();
    await expect(setPrimary).toHaveAttribute("aria-disabled", "true");
    await expect(testPage.getByRole("menuitem", { name: "Delete" })).toBeVisible();
    await expect(testPage.getByRole("menuitem", { name: "Share" })).toBeVisible();
    await expect(testPage.getByTestId("session-handoff-submenu")).toBeVisible();
    await expect(testPage.getByRole("menuitem", { name: "Close Others" })).toHaveCount(0);

    // Drive rename end-to-end: the input opens, and committing it persists
    // through the same WS action ("session.rename") the full-page tab uses.
    await testPage.getByRole("menuitem", { name: "Rename…" }).click();
    const input = testPage.getByTestId("preview-session-tab-rename-input");
    await input.click();
    await expect(input).toBeFocused();
    await expect(input).toHaveValue("Opus 5.6 · Review");
    await input.fill("Renamed Preview Session");

    const renamed = wsWatcher.waitForResponse("session.rename");
    await input.press("Enter");
    await renamed;

    await expect(tab).toContainText("Mock Fast · Renamed Preview Session");
    await testPage.screenshot({ path: test.info().outputPath("preview.png") });
    await testPage.goto(`/t/${task.id}`);
    await waitForActiveTaskSession(testPage, task.id, sessionId);
    await expect(testPage.getByTestId(`session-tab-${sessionId}`)).toContainText(
      "Mock Fast · Renamed Preview Session",
    );
    expect((await apiClient.listTaskSessions(task.id)).sessions[0].name).toBe(
      "Renamed Preview Session",
    );
  });
});

/**
 * Tests the read-only Plan tab added to the preview panel's tab bar: it
 * carries the same unseen-plan indicator as the full-page Plan tab, and
 * selecting it swaps the chat body for the read-only plan render without
 * touching session selection.
 */
test.describe("Preview Plan tab", () => {
  test("shows the unseen indicator and swaps the chat body for the read-only plan", async ({
    testPage,
    apiClient,
    seedData,
  }) => {
    test.setTimeout(120_000);

    const task = await apiClient.createTaskWithAgent(
      seedData.workspaceId,
      "Preview Plan Tab Task",
      seedData.agentProfileId,
      {
        description: CREATE_PLAN_SCRIPT,
        workflow_id: seedData.workflowId,
        workflow_step_id: seedData.startStepId,
        repository_ids: [seedData.repositoryId],
      },
    );

    await expect
      .poll(
        async () => {
          const plan = await apiClient.getTaskPlan(task.id);
          return plan?.created_by === "agent" && plan.content.includes("Step one");
        },
        { timeout: 30_000, message: "Waiting for agent-authored plan" },
      )
      .toBe(true);

    await apiClient.saveUserSettings({ enable_preview_on_click: true });
    const kanban = new KanbanPage(testPage);
    await kanban.goto();

    const previewCard = kanban.taskCardByTitle("Preview Plan Tab Task");
    await expect(previewCard).toBeVisible({ timeout: 10_000 });
    await previewCard.click();

    const previewPanel = testPage.getByTestId("task-preview-panel");
    await expect(previewPanel).toBeVisible({ timeout: 10_000 });

    // Chat is the default body, and the agent's plan-creation reply is visible.
    // Scoped to the agent's message (not any getByText match) because the raw
    // script description is itself echoed as a user message and contains the
    // literal substring `e2e:message("plan created")`.
    await expect(
      previewPanel.getByTestId("agent-message-highlight").getByText("plan created", {
        exact: false,
      }),
    ).toBeVisible({
      timeout: 15_000,
    });

    // Capture the active session tab and the URL's sessionId before opening
    // Plan, so the round-trip back to it can be verified below.
    const sessionTab = previewPanel.locator('[data-testid^="preview-session-tab-"]');
    const sessionIdBeforePlan = new URL(testPage.url()).searchParams.get("sessionId");
    expect(sessionIdBeforePlan).toBeTruthy();

    // Plan tab is present with the unseen indicator (plan is agent-authored
    // and has never been marked seen in this browser).
    const planTab = previewPanel.getByTestId("preview-plan-tab");
    await expect(planTab).toBeVisible({ timeout: 15_000 });
    await expect(previewPanel.getByTestId("preview-plan-tab-indicator")).toBeVisible({
      timeout: 15_000,
    });

    // Selecting the Plan tab swaps the chat body for the read-only plan.
    await planTab.click();
    await expect(planTab).toHaveAttribute("data-state", "active");
    await expect(
      previewPanel.getByTestId("agent-message-highlight").getByText("plan created", {
        exact: false,
      }),
    ).not.toBeVisible();
    await expect(previewPanel.getByTestId("preview-plan-panel")).toBeVisible({ timeout: 10_000 });
    await expect(previewPanel.getByText("Step one")).toBeVisible({ timeout: 10_000 });

    // Selecting the tab cleared the unseen indicator, matching the full-page
    // Plan tab's behavior.
    await expect(previewPanel.getByTestId("preview-plan-tab-indicator")).toHaveCount(0);

    // Switching back to the session tab restores its body and leaves the
    // URL's sessionId untouched — the Plan tab swap never mutated session
    // selection, it only changed which body is displayed.
    await sessionTab.click();
    await expect(
      previewPanel.getByTestId("agent-message-highlight").getByText("plan created", {
        exact: false,
      }),
    ).toBeVisible({ timeout: 10_000 });
    expect(new URL(testPage.url()).searchParams.get("sessionId")).toBe(sessionIdBeforePlan);
  });

  test("keeps the Plan tab touch-sized on a coarse-pointer tablet", async ({
    tabletTestPage,
    apiClient,
    seedData,
  }) => {
    test.setTimeout(120_000);

    const task = await apiClient.createTaskWithAgent(
      seedData.workspaceId,
      "Preview Plan Tablet Task",
      seedData.agentProfileId,
      {
        description: CREATE_PLAN_SCRIPT,
        workflow_id: seedData.workflowId,
        workflow_step_id: seedData.startStepId,
        repository_ids: [seedData.repositoryId],
      },
    );

    await expect
      .poll(
        async () => {
          const plan = await apiClient.getTaskPlan(task.id);
          return plan?.content.includes("Step one") ?? false;
        },
        { timeout: 30_000, message: "Waiting for tablet preview plan" },
      )
      .toBe(true);

    await apiClient.saveUserSettings({ enable_preview_on_click: true });
    const kanban = new KanbanPage(tabletTestPage);
    await kanban.goto();

    const card = kanban.taskCardByTitle("Preview Plan Tablet Task");
    await expect(card).toBeVisible({ timeout: 10_000 });
    await card.tap();

    const previewPanel = tabletTestPage.getByTestId("task-preview-panel");
    await expect(previewPanel).toBeVisible({ timeout: 10_000 });
    const planTab = previewPanel.getByTestId("preview-plan-tab");
    await expect(planTab).toBeVisible({ timeout: 15_000 });

    const box = await planTab.boundingBox();
    const viewport = tabletTestPage.viewportSize();
    expect(box).not.toBeNull();
    expect(viewport).not.toBeNull();
    expect(box!.height).toBeGreaterThanOrEqual(44);
    expect(box!.x + box!.width).toBeLessThanOrEqual(viewport!.width);

    const hitTarget = await tabletTestPage.evaluate(
      ({ x, y }) =>
        document.elementFromPoint(x, y)?.closest<HTMLElement>('[data-testid="preview-plan-tab"]')
          ?.dataset.testid ?? null,
      { x: box!.x + box!.width / 2, y: box!.y + box!.height / 2 },
    );
    expect(hitTarget).toBe("preview-plan-tab");

    await planTab.tap();
    await expect(previewPanel.getByText("Step one")).toBeVisible({ timeout: 10_000 });
  });
});
