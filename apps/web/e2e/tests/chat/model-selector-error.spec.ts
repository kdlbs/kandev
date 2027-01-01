import type { Route } from "@playwright/test";
import type { ApiClient } from "../../helpers/api-client";
import { waitForHttp } from "../../helpers/causal-waits";
import { waitForAgentMessage, waitForSessionState } from "../../helpers/session";
import { seedStaleRuntimeConfigWithoutSettlement } from "../../helpers/session-store";
import { test, expect } from "../../fixtures/test-base";
import { SessionPage } from "../../pages/session-page";

async function waitForOpeningModelTurn(apiClient: ApiClient, taskId: string, sessionId: string) {
  await waitForAgentMessage(
    apiClient,
    sessionId,
    "This is a simple mock response for e2e testing.",
    30_000,
  );
  await waitForSessionState(apiClient, {
    taskId,
    sessionId,
    expectedState: "WAITING_FOR_INPUT",
    timeout: 30_000,
    message: "initial model-selector turn must settle before interaction",
  });
}

/**
 * Verifies the chat-input model selector's failure path:
 * when a model request fails without structured outcome evidence, the UI
 * shows unconfirmed feedback and keeps the last confirmed trigger label.
 *
 * mock-agent exposes "model" as a config option, so changing the model goes
 * through POST /set-config-option. Agents without a model config option use
 * POST /set-model — both routes are stubbed for resilience.
 */
test.describe("Chat model selector — RPC failure", () => {
  test("shows inline uncertainty and keeps the confirmed trigger label", async ({
    testPage,
    apiClient,
    seedData,
  }) => {
    const task = await apiClient.createTaskWithAgent(
      seedData.workspaceId,
      "Model Selector Error Test",
      seedData.agentProfileId,
      {
        description: "/e2e:simple-message",
        workflow_id: seedData.workflowId,
        workflow_step_id: seedData.startStepId,
        repository_ids: [seedData.repositoryId],
      },
    );
    if (!task.session_id) throw new Error("expected an auto-started session");
    await waitForOpeningModelTurn(apiClient, task.id, task.session_id);

    await testPage.goto(`/t/${task.id}`);

    const session = new SessionPage(testPage);
    await session.waitForLoad();
    await session.waitForChatIdle({ timeout: 30_000 });

    await expect
      .poll(
        async () => {
          const { sessions } = await apiClient.listTaskSessionDetails(task.id);
          const baseline = sessions[0]?.metadata?.acp_config_baseline as
            | Record<string, string>
            | undefined;
          return baseline?.effort;
        },
        {
          timeout: 30_000,
          message: "Waiting for the initial session's persisted ACP config baseline",
        },
      )
      .toBe("medium");

    const trigger = testPage.getByRole("button", { name: "Session model settings" });
    await expect(trigger).toBeVisible({ timeout: 15_000 });
    await expect(trigger).toHaveText("Mock Fast Medium", { timeout: 15_000 });
    const modelStyle = await trigger.getByText("Mock Fast", { exact: true }).evaluate((el) => {
      const { color, fontSize, fontWeight } = getComputedStyle(el);
      return { color, fontSize, fontWeight };
    });
    const effort = trigger.getByText("Medium", { exact: true });
    await expect(effort).not.toHaveCSS("color", modelStyle.color);
    await expect(effort).toHaveCSS("font-size", modelStyle.fontSize);
    await expect(effort).toHaveCSS("font-weight", modelStyle.fontWeight);

    await trigger.hover();
    const tooltip = testPage.getByRole("tooltip");
    await expect(tooltip).toContainText("Model: Mock Fast");
    await expect(tooltip).toContainText("Effort: Medium");
    await expect(tooltip).not.toContainText("Controls how much reasoning the mock model uses");
    await testPage.mouse.move(0, 0);

    const backendErrorMessage = "mock backend rejected model change";
    const fail = (route: import("@playwright/test").Route) =>
      route.fulfill({
        status: 500,
        contentType: "application/json",
        body: JSON.stringify({ error: backendErrorMessage }),
      });
    await testPage.route("**/set-model", fail);
    await testPage.route("**/set-config-option", fail);

    await trigger.click();
    const modelListbox = testPage.getByRole("listbox");
    const modelOptions = modelListbox.getByRole("option");
    await expect(modelOptions.first()).toContainText("Mock Fast");
    await expect(modelOptions.first()).toHaveClass(/bg-card/);
    await expect(modelOptions.first()).toHaveClass(/border-primary\/50/);
    const smartRow = modelListbox.getByRole("option", { name: /Mock Smart/ });
    await expect(smartRow).toBeVisible({ timeout: 5_000 });
    await smartRow.click();

    const feedback = session
      .activeChat()
      .locator(".chat-message-list")
      .getByTestId("session-configuration-feedback");
    await expect(feedback).toBeVisible({ timeout: 5_000 });
    await expect(feedback).toHaveAttribute("role", "status");
    await expect(feedback).toContainText("Could not confirm");
    await expect(feedback).toContainText(backendErrorMessage);
    await expect(testPage.getByTestId("toast-message")).toHaveCount(0);

    // An ambiguous failure cannot replace the trigger's last confirmed label.
    await expect(trigger).toContainText("Mock Fast", { timeout: 5_000 });
    await expect(trigger).not.toContainText("Mock Smart");
  });

  test("stale failure does not revert a newer successful change", async ({
    testPage,
    apiClient,
    seedData,
  }) => {
    const task = await apiClient.createTaskWithAgent(
      seedData.workspaceId,
      "Model Selector Race Test",
      seedData.agentProfileId,
      {
        description: "/e2e:simple-message",
        workflow_id: seedData.workflowId,
        workflow_step_id: seedData.startStepId,
        repository_ids: [seedData.repositoryId],
      },
    );
    if (!task.session_id) throw new Error("expected an auto-started session");
    await waitForOpeningModelTurn(apiClient, task.id, task.session_id);

    await testPage.goto(`/t/${task.id}`);

    const session = new SessionPage(testPage);
    await session.waitForLoad();
    await session.waitForChatIdle({ timeout: 30_000 });

    const trigger = testPage.getByRole("button", { name: "Session model settings" });
    await expect(trigger).toContainText("Mock Fast", { timeout: 15_000 });

    // Hold the first config-option request open so we can fire a second one
    // before the first settles. Resolve the first as a 500 after the second
    // has already been issued — the stale rejection must NOT clobber the
    // newer optimistic state.
    let releaseFirst: (() => void) | null = null;
    const firstHeld = new Promise<void>((resolve) => {
      releaseFirst = resolve;
    });
    // Resolves once the first (stale) request has fully completed its
    // route.fulfill, so the test can deterministically await propagation
    // instead of using a fixed sleep.
    let firstSettled: (() => void) | null = null;
    const firstSettledPromise = new Promise<void>((resolve) => {
      firstSettled = resolve;
    });
    let callCount = 0;
    const configRoute = async (route: Route) => {
      callCount += 1;
      if (callCount === 1) {
        await firstHeld;
        try {
          await route.fulfill({
            status: 500,
            contentType: "application/json",
            body: JSON.stringify({ error: "stale failure" }),
          });
        } finally {
          firstSettled?.();
        }
        return;
      }
      return route.fulfill({
        status: 200,
        contentType: "application/json",
        body: JSON.stringify({ ok: true }),
      });
    };
    await testPage.route("**/set-config-option", configRoute);

    try {
      await trigger.click();
      await testPage.getByRole("option", { name: /Mock Smart/ }).click();
      await expect.poll(() => callCount).toBe(1);
      // The picker stays open so the newer selection can succeed while the
      // first request is held. The mock exposes only these two models.
      const newerSaved = waitForHttp(testPage, "POST", /\/set-config-option$/, {
        predicate: (response) => response.ok(),
      });
      await testPage.getByRole("option", { name: /Mock Fast/ }).click();
      await newerSaved;

      releaseFirst?.();
      await firstSettledPromise;
      await expect(testPage.getByTestId("toast-message")).toHaveCount(0);
      await expect(trigger).toContainText("Mock Fast", { timeout: 5_000 });
    } finally {
      releaseFirst?.();
      if (callCount > 0) await firstSettledPromise;
      await testPage.unroute("**/set-config-option", configRoute);
    }
  });
});

/**
 * Verifies that a model change selected via the chat-input model selector
 * survives a full page reload. The regression this guards against: the
 * SetConfigOption RPC path used by mock-agent did not emit the session_models
 * convergence event, so the orchestrator never persisted the new model to the
 * session snapshot and SSR re-served the pre-change model on reload.
 */
test.describe("Chat model selector — persistence", () => {
  test("agent tab keeps the selected model title after reload", async ({
    testPage,
    apiClient,
    seedData,
    prCapture,
  }) => {
    const task = await apiClient.createTaskWithAgent(
      seedData.workspaceId,
      "Agent Tab Model Title Test",
      seedData.agentProfileId,
      {
        description: "/e2e:simple-message",
        workflow_id: seedData.workflowId,
        workflow_step_id: seedData.startStepId,
        repository_ids: [seedData.repositoryId],
      },
    );
    if (!task.session_id) throw new Error("expected an auto-started session");

    await waitForOpeningModelTurn(apiClient, task.id, task.session_id);

    await testPage.goto(`/t/${task.id}`);
    const session = new SessionPage(testPage);
    await session.waitForLoad();
    await session.waitForChatIdle({ timeout: 30_000 });

    const trigger = testPage.getByRole("button", { name: "Session model settings" });
    await trigger.click();
    await testPage.getByRole("option", { name: /Mock Smart/ }).click();
    await expect(trigger).toContainText("Mock Smart", { timeout: 5_000 });

    const agentTab = session.sessionTabBySessionId(task.session_id);
    await expect(agentTab).toHaveText("Mock Smart", { timeout: 5_000 });
    await prCapture.screenshot("desktop-agent-tab-model-only", {
      caption: "Desktop agent tab shows only the selected model",
    });
    await expect
      .poll(async () => {
        const { sessions } = await apiClient.listTaskSessionDetails(task.id);
        const metadata = sessions.find((item) => item.id === task.session_id)?.metadata;
        const runtime = metadata?.runtime_config as { model?: string } | undefined;
        const selector = metadata?.acp_model_state as
          | {
              config_options?: Array<{ id?: string; current_value?: string }>;
            }
          | undefined;
        const selectorModel = selector?.config_options?.find(
          (option) => option.id === "model",
        )?.current_value;
        return `${runtime?.model}/${selectorModel}`;
      })
      .toBe("mock-smart/mock-smart");

    await testPage.reload();
    await session.waitForLoad();
    await session.waitForChatIdle({ timeout: 30_000 });
    await expect(trigger).toContainText("Mock Smart", { timeout: 15_000 });
    await expect(agentTab).toHaveText("Mock Smart", { timeout: 15_000 });
  });

  test("completed turn metadata keeps changed options after a page reload", async ({
    testPage,
    apiClient,
    seedData,
  }) => {
    const task = await apiClient.createTaskWithAgent(
      seedData.workspaceId,
      "Turn Config Reload Test",
      seedData.agentProfileId,
      {
        description: "/e2e:simple-message",
        workflow_id: seedData.workflowId,
        workflow_step_id: seedData.startStepId,
        repository_ids: [seedData.repositoryId],
      },
    );
    if (!task.session_id) throw new Error("expected an auto-started session");

    await testPage.goto(`/t/${task.id}`);
    const session = new SessionPage(testPage);
    await session.waitForLoad();
    await session.waitForChatIdle({ timeout: 30_000 });

    const trigger = testPage.getByRole("button", { name: "Session model settings" });
    await trigger.click();
    await testPage.getByTestId("config-option-trigger-effort").click();
    await testPage.getByRole("button", { name: "High", exact: true }).click();
    await expect(trigger).toHaveText("Mock Fast High", { timeout: 5_000 });
    await testPage.keyboard.press("Escape");

    const prompt = "second turn uses high effort";
    await session.sendMessage(prompt);
    await session.expectChatResponseVisible(prompt);
    await session.waitForChatIdle({ timeout: 30_000 });

    const capturedConfig = testPage.getByText("mock-agent · mock-fast · Effort: High", {
      exact: true,
    });
    await expect(capturedConfig.first()).toHaveText("mock-agent · mock-fast · Effort: High");

    await testPage.reload();
    await session.waitForLoad();

    const messagesResponse = await testPage.request.get(
      `/api/v1/task-sessions/${task.session_id}/messages?limit=50&sort=desc`,
    );
    const messagesPayload = (await messagesResponse.json()) as {
      messages: { content: string; turn_id?: string }[];
    };
    const responseMessage = messagesPayload.messages.find((message) =>
      message.content.includes(prompt),
    );
    expect(responseMessage?.turn_id).toBeTruthy();

    const turnsResponse = await testPage.request.get(
      `/api/v1/task-sessions/${task.session_id}/turns`,
    );
    const turnsPayload = (await turnsResponse.json()) as {
      turns: { id: string; metadata?: Record<string, unknown> }[];
    };
    const responseTurn = turnsPayload.turns.find((turn) => turn.id === responseMessage?.turn_id);
    expect(responseTurn?.metadata).toMatchObject({
      runtime_config_snapshot: {
        config_options: expect.arrayContaining([
          expect.objectContaining({ id: "effort", value: "high" }),
        ]),
        config_baseline: { effort: "medium" },
      },
    });

    await expect(capturedConfig.first()).toHaveText("mock-agent · mock-fast · Effort: High");
  });

  test("profile config overrides provider defaults on the first rendered label", async ({
    testPage,
    apiClient,
    seedData,
  }) => {
    const { agents } = await apiClient.listAgents();
    const agent = agents.find((item) => item.name === "mock-agent") ?? agents[0];
    const profile = await apiClient.createAgentProfile(agent.id, "High Effort Task Profile", {
      model: "mock-fast",
      config_options: { effort: "high" },
    });

    try {
      const task = await apiClient.createTaskWithAgent(
        seedData.workspaceId,
        "Profile Model Selector Defaults Test",
        profile.id,
        {
          description: "/e2e:simple-message",
          workflow_id: seedData.workflowId,
          workflow_step_id: seedData.startStepId,
          repository_ids: [seedData.repositoryId],
        },
      );
      await testPage.goto(`/t/${task.id}`);
      const session = new SessionPage(testPage);
      await session.waitForLoad();
      await session.waitForChatIdle({ timeout: 30_000 });

      await expect
        .poll(async () => {
          const { sessions } = await apiClient.listTaskSessionDetails(task.id);
          const metadata = sessions[0]?.metadata;
          const runtime = metadata?.runtime_config as
            | { config_options?: Record<string, string> }
            | undefined;
          const baseline = metadata?.acp_config_baseline as Record<string, string> | undefined;
          return `${runtime?.config_options?.effort}/${baseline?.effort}`;
        })
        .toBe("high/medium");

      const trigger = testPage.getByRole("button", { name: "Session model settings" });
      await expect(trigger).toHaveText("Mock Fast High", { timeout: 15_000 });

      await testPage.addInitScript(() => {
        const win = window as Window & { __modelSelectorTexts?: string[] };
        const capture = () => {
          const text = document
            .querySelector('button[aria-label="Session model settings"]')
            ?.textContent?.trim();
          if (text && win.__modelSelectorTexts?.at(-1) !== text) {
            win.__modelSelectorTexts?.push(text);
          }
        };
        win.__modelSelectorTexts = [];
        new MutationObserver(capture).observe(document, {
          subtree: true,
          childList: true,
          characterData: true,
        });
        document.addEventListener("DOMContentLoaded", capture);
      });

      await testPage.reload();
      await session.waitForLoad();
      await expect(trigger).toHaveText("Mock Fast High", { timeout: 15_000 });
      const renderedLabels = await testPage.evaluate(
        () =>
          (window as Window & { __modelSelectorTexts?: string[] }).__modelSelectorTexts?.filter(
            (text) => text.startsWith("Mock Fast"),
          ) ?? [],
      );
      expect(renderedLabels.length).toBeGreaterThan(0);
      expect(renderedLabels).toEqual(renderedLabels.map(() => "Mock Fast High"));
    } finally {
      await apiClient.deleteAgentProfile(profile.id, true);
    }
  });

  test("model and effort survive backend restart", async ({
    testPage,
    apiClient,
    seedData,
    backend,
  }, testInfo) => {
    test.setTimeout(120_000);

    const task = await apiClient.createTaskWithAgent(
      seedData.workspaceId,
      "Model Selector Persistence Test",
      seedData.agentProfileId,
      {
        description: "/e2e:simple-message",
        workflow_id: seedData.workflowId,
        workflow_step_id: seedData.startStepId,
        repository_ids: [seedData.repositoryId],
      },
    );

    if (!task.session_id) throw new Error("expected an auto-started session");
    await waitForOpeningModelTurn(apiClient, task.id, task.session_id);

    await testPage.goto(`/t/${task.id}`);

    const session = new SessionPage(testPage);
    await session.waitForLoad();
    await session.waitForChatIdle({ timeout: 30_000 });

    await expect
      .poll(async () => {
        const { sessions } = await apiClient.listTaskSessionDetails(task.id);
        const baseline = sessions[0]?.metadata?.acp_config_baseline as
          | Record<string, string>
          | undefined;
        return baseline?.effort;
      })
      .toBe("medium");

    const trigger = testPage.getByRole("button", { name: "Session model settings" });
    await expect(trigger).toHaveText("Mock Fast Medium", { timeout: 15_000 });

    // Model help is visible in the model list. Option help remains hidden in
    // the compact top-level list until the user enters that option submenu.
    await trigger.click();
    await expect(testPage.getByText("Fast mock model for testing", { exact: true })).toBeVisible();
    await expect(testPage.getByText("Smart mock model for testing", { exact: true })).toBeVisible();
    await expect(
      testPage.getByText("Controls how much reasoning the mock model uses", { exact: true }),
    ).toHaveCount(0);

    // Switching to the Smart mock model also changes its provider-specific
    // effort default to High, so wait for the complete runtime snapshot
    // instead of asserting the transient model-only label.
    await testPage.getByRole("option", { name: /Mock Smart/ }).click();
    await expect(trigger).toContainText("Mock Smart", { timeout: 5_000 });
    await expect
      .poll(async () => {
        const { sessions } = await apiClient.listTaskSessionDetails(task.id);
        const runtime = sessions[0]?.metadata?.runtime_config as
          | { model?: string; config_options?: Record<string, string> }
          | undefined;
        return `${runtime?.model}/${runtime?.config_options?.effort}`;
      })
      .toBe("mock-smart/high");
    await expect(trigger).toHaveText("Mock Smart High", { timeout: 15_000 });
    await testPage.keyboard.press("Escape");
    await expect(testPage.getByRole("option", { name: /Mock Smart/ })).toBeHidden();
    await trigger.click();
    await testPage.getByTestId("config-option-trigger-effort").click();
    await expect(
      testPage.getByText("Controls the reasoning depth for the smart mock model", { exact: true }),
    ).toBeVisible();
    await testPage.getByRole("button", { name: "Low", exact: true }).click();
    await expect
      .poll(async () => {
        const { sessions } = await apiClient.listTaskSessionDetails(task.id);
        const runtime = sessions[0]?.metadata?.runtime_config as
          | { config_options?: Record<string, string> }
          | undefined;
        return runtime?.config_options?.effort;
      })
      .toBe("low");
    await expect(trigger).toHaveText("Mock Smart Low", { timeout: 5_000 });
    await expect(trigger).not.toContainText("Medium");

    await testInfo.attach("task-model-selector-desktop", {
      body: await testPage.screenshot(),
      contentType: "image/png",
    });

    // A full backend recreation keeps both the mutable values and the original
    // persisted baseline. The trigger shows the restored effort.
    await backend.restart();
    await testPage.reload();
    await session.waitForLoad();
    await session.waitForChatIdle({ timeout: 60_000 });

    await expect
      .poll(async () => {
        const { sessions } = await apiClient.listTaskSessionDetails(task.id);
        const metadata = sessions[0]?.metadata;
        const runtime = metadata?.runtime_config as
          | { config_options?: Record<string, string> }
          | undefined;
        const baseline = metadata?.acp_config_baseline as Record<string, string> | undefined;
        return `${runtime?.config_options?.effort}/${baseline?.effort}`;
      })
      .toBe("low/medium");
    await trigger.click();
    await expect(testPage.getByTestId("config-option-trigger-effort")).toContainText("Low");
    await testPage.keyboard.press("Escape");
    await expect(trigger).toHaveText("Mock Smart Low", { timeout: 15_000 });
    await expect(trigger).not.toContainText("Medium");
  });
});

/**
 * Verifies the chat-input model selector's popover stays open after picking a
 * model when extra config options (reasoning effort, thought level, …) are
 * present in the same selector. Picking a model is rarely the last thing a user
 * wants to do when there are other knobs available — they typically want to
 * adjust effort too. Auto-closing on model select forces a second open.
 *
 * mock-agent ships with model + effort config options, so the popover renders
 * an Effort row below the model list and opens the Effort picker from there.
 */
test.describe("Chat model selector — popover open/close behavior", () => {
  test("stays open after picking a model when extra config options exist", async ({
    testPage,
    apiClient,
    seedData,
  }) => {
    const task = await apiClient.createTaskWithAgent(
      seedData.workspaceId,
      "Model Selector Stay Open Test",
      seedData.agentProfileId,
      {
        description: "/e2e:simple-message",
        workflow_id: seedData.workflowId,
        workflow_step_id: seedData.startStepId,
        repository_ids: [seedData.repositoryId],
      },
    );

    if (!task.session_id) throw new Error("model selector task has no session identity");
    await waitForOpeningModelTurn(apiClient, task.id, task.session_id);

    await testPage.goto(`/t/${task.id}`);

    const session = new SessionPage(testPage);
    await session.waitForLoad();
    await session.waitForChatIdle({ timeout: 30_000 });

    const trigger = testPage.getByRole("button", { name: "Session model settings" });
    await expect(trigger).toContainText("Mock Fast", { timeout: 15_000 });

    await trigger.click();
    // The effort config row is the rendered marker that the popover content is
    // mounted. It opens the nested effort selector inside the same popover.
    const effortTrigger = testPage.getByTestId("config-option-trigger-effort");
    await expect(effortTrigger).toBeVisible({ timeout: 5_000 });

    await testPage.getByRole("option", { name: /Mock Smart/ }).click();

    await expect(trigger).toContainText("Mock Smart", { timeout: 5_000 });
    await expect
      .poll(
        async () => {
          const { sessions } = await apiClient.listTaskSessionDetails(task.id);
          const runtime = sessions.find((candidate) => candidate.id === task.session_id)?.metadata
            ?.runtime_config as { model?: string } | undefined;
          return runtime?.model;
        },
        { timeout: 5_000 },
      )
      .toBe("mock-smart");

    // Popover must still be open so the user can also pick an effort level
    // without re-opening. The effort row is rendered only while PopoverContent
    // is mounted (Radix unmounts it on close).
    const updatedEffortTrigger = testPage.getByTestId("config-option-trigger-effort");
    await expect(updatedEffortTrigger).toBeVisible();
  });
});

/**
 * Verifies a resumed session whose persisted runtime config still names option
 * keys the current agent never advertises, with no settlement marker. The
 * advertised catalog must keep the model and effort controls usable, and a
 * model change must send only the explicit advertised choice.
 */
test.describe("Chat model selector — stale runtime config", () => {
  test("stale runtime config without settlement keeps advertised controls usable", async ({
    testPage,
    apiClient,
    seedData,
  }) => {
    const task = await apiClient.createTaskWithAgent(
      seedData.workspaceId,
      "Model Selector Stale Config Test",
      seedData.agentProfileId,
      {
        description: "/e2e:simple-message",
        workflow_id: seedData.workflowId,
        workflow_step_id: seedData.startStepId,
        repository_ids: [seedData.repositoryId],
      },
    );
    if (!task.session_id) throw new Error("expected an auto-started session");
    await waitForOpeningModelTurn(apiClient, task.id, task.session_id);

    await testPage.goto(`/t/${task.id}`);
    const session = new SessionPage(testPage);
    await session.waitForLoad();
    await session.waitForChatIdle({ timeout: 30_000 });

    const trigger = testPage.getByRole("button", { name: "Session model settings" });
    await expect(trigger).toContainText("Mock Fast", { timeout: 15_000 });

    const seeded = await seedStaleRuntimeConfigWithoutSettlement(testPage, task.session_id);
    expect(seeded.configOptionsSettled).toBe(false);
    expect(seeded.staleKeyValues).toEqual({ context: "200k", reasoning_effort: "high" });
    expect(seeded.advertisedConfigOptionCount).toBeGreaterThan(0);
    await expect(trigger).toBeVisible({ timeout: 15_000 });

    const configRequests: string[] = [];
    await testPage.route("**/set-config-option", async (route) => {
      const body = route.request().postDataJSON() as { config_id?: string };
      if (body.config_id) configRequests.push(body.config_id);
      await route.continue();
    });
    await testPage.route("**/set-model", async (route) => {
      await route.continue();
    });

    await trigger.click();
    const modelListbox = testPage.getByRole("listbox");
    const smartOption = modelListbox.getByRole("option", { name: /Mock Smart/ });
    await expect(smartOption).toBeVisible({ timeout: 5_000 });
    await smartOption.click();
    await expect(trigger).toContainText("Mock Smart", { timeout: 5_000 });

    await expect
      .poll(async () => {
        const { sessions } = await apiClient.listTaskSessionDetails(task.id);
        const runtime = sessions.find((item) => item.id === task.session_id)?.metadata
          ?.runtime_config as { model?: string } | undefined;
        return runtime?.model;
      })
      .toBe("mock-smart");

    const effortTrigger = testPage.getByTestId("config-option-trigger-effort");
    await expect(effortTrigger).toBeVisible({ timeout: 5_000 });
    await effortTrigger.click();
    await expect(testPage.getByTestId("config-option-section-effort")).toBeVisible();

    expect(configRequests).toEqual(["model"]);
  });
});
