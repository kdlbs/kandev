import { expectPhoneAction } from "../../helpers/control-sizing";
import type { Page } from "@playwright/test";
import { test, expect } from "../../fixtures/test-base";
import type { ApiClient } from "../../helpers/api-client";
import type { SeedData } from "../../fixtures/test-base";
import { waitForAgentMessage, waitForSessionState } from "../../helpers/session";
import { seedStaleRuntimeConfigWithoutSettlement } from "../../helpers/session-store";
import { SessionPage } from "../../pages/session-page";

type E2EModelStoreWindow = Window & {
  __KANDEV_E2E_STORE__?: {
    getState: () => { sessionModels: E2ESessionModels };
    setState: (state: { sessionModels: E2ESessionModels }) => void;
  };
};

type E2ESessionModels = {
  bySessionId: Record<
    string,
    {
      currentModelId: string;
      models: { modelId: string; name: string }[];
      configOptions: {
        id: string;
        category?: string;
        options?: { value: string; name: string; description?: string }[];
      }[];
      configBaseline?: Record<string, string>;
    }
  >;
};

async function seedAndOpenTask(
  testPage: Page,
  apiClient: ApiClient,
  seedData: SeedData,
  agentProfileId = seedData.agentProfileId,
) {
  const task = await apiClient.createTaskWithAgent(
    seedData.workspaceId,
    "Mobile Model Selector",
    agentProfileId,
    {
      description: "/e2e:simple-message",
      workflow_id: seedData.workflowId,
      workflow_step_id: seedData.startStepId,
      repository_ids: [seedData.repositoryId],
    },
  );

  if (!task.session_id) throw new Error("expected an auto-started model-selector session");
  await waitForAgentMessage(
    apiClient,
    task.session_id,
    "This is a simple mock response for e2e testing.",
    30_000,
  );
  await waitForSessionState(apiClient, {
    taskId: task.id,
    sessionId: task.session_id,
    expectedState: "WAITING_FOR_INPUT",
    timeout: 30_000,
    message: "initial phone model-selector turn must settle before interaction",
  });

  await testPage.goto(`/t/${task.id}`);
  const session = new SessionPage(testPage);
  await session.waitForLoad();
  await session.waitForChatIdle({ timeout: 30_000 });
  return { session, task };
}

async function seedLongReasoningMenu(testPage: Page, sessionId: string) {
  await expect
    .poll(() =>
      testPage.evaluate((sid) => {
        const store = (window as E2EModelStoreWindow).__KANDEV_E2E_STORE__;
        if (!store) return false;
        const state = store.getState();
        const sessionModels = state.sessionModels.bySessionId[sid];
        if (!sessionModels?.configOptions.some((option) => option.id === "effort")) return false;
        store.setState({
          sessionModels: {
            ...state.sessionModels,
            bySessionId: {
              ...state.sessionModels.bySessionId,
              [sid]: {
                ...sessionModels,
                configBaseline: { ...sessionModels.configBaseline, effort: "medium" },
                configOptions: sessionModels.configOptions.map((option) =>
                  option.id === "effort"
                    ? {
                        ...option,
                        options: Array.from({ length: 10 }, (_, index) => ({
                          value: index === 0 ? "low" : `effort-${index + 1}`,
                          name: index === 0 ? "Low" : `Reasoning level ${index + 1}`,
                          description:
                            index === 0
                              ? "Faster responses with less reasoning"
                              : `Reasoning depth description for level ${index + 1}`,
                        })),
                      }
                    : option,
                ),
              },
            },
          },
        });
        return true;
      }, sessionId),
    )
    .toBe(true);
}

test.describe("Mobile chat model selector", () => {
  test.describe.configure({ timeout: 60_000 });

  test("keeps the reasoning effort readable beside a long model name", async ({
    testPage,
    apiClient,
    seedData,
  }) => {
    const { task } = await seedAndOpenTask(testPage, apiClient, seedData);
    const trigger = testPage.getByTestId("model-config-trigger");
    await expect(trigger).toHaveText("Mock Fast Medium");
    const longName = "Mock Fast with a long provider model name";
    await testPage.evaluate(
      ({ sessionId, name }) => {
        const store = (window as E2EModelStoreWindow).__KANDEV_E2E_STORE__!;
        const { sessionModels } = store.getState();
        const session = sessionModels.bySessionId[sessionId];
        const rename = <T extends { name: string }>(option: T) => ({ ...option, name });
        store.setState({
          sessionModels: {
            ...sessionModels,
            bySessionId: {
              ...sessionModels.bySessionId,
              [sessionId]: {
                ...session,
                models: session.models.map((model) =>
                  model.modelId === session.currentModelId ? rename(model) : model,
                ),
                configOptions: session.configOptions.map((option) =>
                  option.category === "model"
                    ? {
                        ...option,
                        options: option.options?.map((choice) =>
                          choice.value === session.currentModelId ? rename(choice) : choice,
                        ),
                      }
                    : option,
                ),
              },
            },
          },
        });
      },
      { sessionId: task.session_id!, name: longName },
    );
    const model = trigger.getByText(longName, { exact: true });
    const effort = trigger.getByText("Medium", { exact: true });
    await expect(model).toBeVisible();
    expect(await model.evaluate((el) => el.scrollWidth - el.clientWidth)).toBeGreaterThan(1);
    expect(await effort.evaluate((el) => el.scrollWidth - el.clientWidth)).toBeLessThanOrEqual(1);
  });

  test("Antigravity arch loads from the logo API in the phone model picker", async ({
    backend,
    testPage,
    apiClient,
    seedData,
    prCapture,
  }) => {
    test.setTimeout(90_000);
    const restoreBackend = await backend.useEnv({ KANDEV_E2E_MOCK_ANTIGRAVITY: "true" });
    try {
      const { agents } = await apiClient.listAgents();
      const agent = agents.find((candidate) => candidate.name === "antigravity-acp");
      if (!agent) throw new Error("Antigravity agent is not available in the E2E registry");
      const profile = await apiClient.createAgentProfile(agent.id, "Antigravity logo phone", {
        model: "mock-fast",
        cli_flags: [],
      });
      await testPage.addInitScript((theme) => localStorage.setItem("theme", theme), "light");
      const logoResponsePromise = testPage.waitForResponse((response) =>
        response.url().includes("/api/v1/agents/antigravity-acp/logo?variant=light"),
      );
      await seedAndOpenTask(testPage, apiClient, seedData, profile.id);

      const logoResponse = await logoResponsePromise;
      expect(logoResponse.status()).toBe(200);
      expect(logoResponse.headers()["content-type"]).toContain("image/svg+xml");
      const trigger = testPage
        .getByTestId("mobile-chat-toolbar-left-actions")
        .getByTestId("model-config-trigger");
      await expect(trigger).toContainText("Mock Fast");
      const icon = trigger.getByTestId("model-provider-icon");
      const image = icon.locator("img");
      await expect(image).toBeVisible();
      await expect
        .poll(() => image.evaluate((node) => (node as HTMLImageElement).naturalWidth))
        .toBeGreaterThan(0);
      expect((await trigger.boundingBox())!.height).toBeGreaterThanOrEqual(44);

      await trigger.tap();
      const pickerIcon = testPage
        .locator("[cmdk-group-heading]")
        .getByTestId("model-provider-icon");
      await expect(pickerIcon.locator("img")).toBeVisible();
      await expect(testPage.getByRole("option", { name: /Mock Smart/ })).toBeVisible();
      await prCapture.screenshot("antigravity-logo-phone", {
        caption: "Antigravity arch in the phone composer model picker",
      });
      const viewport = testPage.viewportSize()!;
      expect(
        await testPage.evaluate(() => document.documentElement.scrollWidth),
      ).toBeLessThanOrEqual(viewport.width);
    } finally {
      await restoreBackend();
    }
  });

  test("keeps model settings open after a persisted touch selection", async ({
    testPage,
    apiClient,
    seedData,
  }) => {
    const { task } = await seedAndOpenTask(testPage, apiClient, seedData);
    const trigger = testPage
      .getByTestId("mobile-chat-toolbar-left-actions")
      .getByTestId("model-config-trigger");
    await expect(trigger).toContainText("Mock Fast");
    const triggerBounds = await trigger.boundingBox();
    if (!triggerBounds) throw new Error("Model selector is not positioned");
    const openAndDismiss = async (fraction: number, pointer: "touch" | "mouse") => {
      const position = { x: triggerBounds.width * fraction, y: triggerBounds.height / 2 };
      if (pointer === "touch") await trigger.tap({ position });
      else await trigger.click({ position });
      await expect(trigger).toHaveAttribute("aria-expanded", "true");
      await expect(testPage.getByRole("option", { name: /Mock Smart/ })).toBeVisible();
      await testPage.keyboard.press("Escape");
      await expect(trigger).toHaveAttribute("aria-expanded", "false");
    };
    for (const fraction of [0.05, 0.3, 0.62, 0.95]) {
      await openAndDismiss(fraction, "touch");
    }
    await openAndDismiss(0.2, "mouse");
    await openAndDismiss(0.9, "mouse");
    await trigger.tap();
    const effort = testPage.getByTestId("config-option-trigger-effort");
    await expect(effort).toBeVisible();
    await testPage.getByRole("option", { name: /Mock Smart/ }).tap();
    await expect(trigger).toContainText("Mock Smart");
    await expect
      .poll(async () => {
        const { sessions } = await apiClient.listTaskSessionDetails(task.id);
        const runtime = sessions.find((item) => item.id === task.session_id)?.metadata
          ?.runtime_config as { model?: string } | undefined;
        return runtime?.model;
      })
      .toBe("mock-smart");
    await expect(effort).toBeVisible();
    await effort.tap();
    await expect(testPage.getByTestId("config-option-section-effort")).toBeVisible();
  });

  test("keeps the saved model after a rejected change and reload", async ({
    testPage,
    apiClient,
    seedData,
    prCapture,
  }) => {
    const { task } = await seedAndOpenTask(testPage, apiClient, seedData);
    const trigger = testPage
      .getByTestId("mobile-chat-toolbar-left-actions")
      .getByTestId("model-config-trigger");
    await expect(trigger).toContainText("Mock Fast");

    // The composer sends a model change as a config option or as set-model,
    // depending on what the agent advertises.
    const modelChange = /\/set-(model|config-option)$/;
    let rejectedChanges = 0;
    await testPage.route(modelChange, async (route) => {
      if (rejectedChanges === 0) {
        rejectedChanges += 1;
        await route.fulfill({
          status: 503,
          contentType: "application/json",
          body: JSON.stringify({ error: "model change unavailable" }),
        });
        return;
      }
      await route.continue();
    });

    await trigger.tap();
    await testPage.getByRole("option", { name: /Mock Smart/ }).tap();
    await expect.poll(() => rejectedChanges).toBe(1);
    await expect(trigger).toContainText("Mock Fast");
    await expect
      .poll(async () => {
        const { sessions } = await apiClient.listTaskSessionDetails(task.id);
        const runtime = sessions.find((item) => item.id === task.session_id)?.metadata
          ?.runtime_config as { model?: string } | undefined;
        return runtime?.model;
      })
      .toBe("mock-fast");

    await testPage.keyboard.press("Escape");
    await expect(trigger).toHaveAttribute("aria-expanded", "false");
    await prCapture.screenshot("phone-model-rejected", {
      caption: "A rejected model change leaves the saved model visible in the phone toolbar.",
    });
    await testPage.unroute(modelChange);
    await trigger.tap();
    await testPage.getByRole("option", { name: /Mock Smart/ }).tap();
    await expect(trigger).toContainText("Mock Smart");
    await expect
      .poll(async () => {
        const { sessions } = await apiClient.listTaskSessionDetails(task.id);
        const runtime = sessions.find((item) => item.id === task.session_id)?.metadata
          ?.runtime_config as { model?: string } | undefined;
        return runtime?.model;
      })
      .toBe("mock-smart");
    await prCapture.screenshot("phone-model-restored", {
      caption: "The phone toolbar shows the model after a successful retry.",
    });

    const awayTask = await apiClient.createTask(seedData.workspaceId, "Away from model task", {
      workflow_id: seedData.workflowId,
      workflow_step_id: seedData.startStepId,
      repository_ids: [seedData.repositoryId],
    });
    await testPage.goto(`/t/${awayTask.id}`);
    await new SessionPage(testPage).waitForLoad();
    await testPage.goto(`/t/${task.id}`);
    await new SessionPage(testPage).waitForLoad();
    await expect(trigger).toContainText("Mock Smart");

    await testPage.reload();
    await new SessionPage(testPage).waitForLoad();
    await expect(
      testPage.getByTestId("mobile-chat-toolbar-left-actions").getByTestId("model-config-trigger"),
    ).toContainText("Mock Smart");
  });

  test("shows compact changes and provider descriptions by touch", async ({
    testPage,
    apiClient,
    seedData,
    prCapture,
  }, testInfo) => {
    const { task } = await seedAndOpenTask(testPage, apiClient, seedData);
    expect(task.session_id).toBeTruthy();

    await expect
      .poll(async () => {
        const { sessions } = await apiClient.listTaskSessionDetails(task.id);
        const baseline = sessions[0]?.metadata?.acp_config_baseline as
          | Record<string, string>
          | undefined;
        return baseline?.effort;
      })
      .toBe("medium");

    const leftActions = testPage.getByTestId("mobile-chat-toolbar-left-actions");
    await expect(leftActions).toBeVisible({ timeout: 15_000 });
    await expect(testPage.getByTestId("toolbar-overflow-menu")).not.toBeVisible();
    await expect(leftActions.getByTestId("toolbar-item-sessions")).toHaveCount(0);

    await expect(leftActions.getByTestId("phone-composer-more")).toBeVisible();
    await expect
      .poll(() => leftActions.evaluate((el) => el.scrollWidth - el.clientWidth))
      .toBeLessThanOrEqual(1);

    const trigger = leftActions.getByTestId("model-config-trigger");
    await expect(trigger).toHaveText("Mock Fast Medium", { timeout: 15_000 });

    await expect(trigger.getByTestId("model-provider-icon")).toBeVisible();
    const originalViewport = testPage.viewportSize()!;
    const shell = testPage.getByTestId("chat-input-editor-shell");
    const field = shell.locator(".composer-editor-field");
    for (const width of [320, 360, 390, 767]) {
      await testPage.setViewportSize({ ...originalViewport, width });
      await expectPhoneAction(trigger);
      await expect(shell).toHaveCSS("min-height", "110px");
      await expect(field).toHaveCSS("flex-basis", "0px");
      await expect(field).toHaveCSS("min-height", "48px");
      const geometry = await leftActions.evaluate((row) => {
        const buttons = Array.from(row.querySelectorAll("button"), (button) =>
          button.getBoundingClientRect(),
        );
        const bounds = row.getBoundingClientRect();
        return buttons.every(
          (box) =>
            box.left >= bounds.left - 1 &&
            box.right <= bounds.right + 1 &&
            box.height >= 44 &&
            Math.abs(box.top - buttons[0].top) <= 1,
        );
      });
      expect(geometry).toBe(true);
      await prCapture.screenshot(`phone-${width}`);
    }
    await testPage.setViewportSize({ ...originalViewport, width: 768, height: 851 });
    await expect(leftActions.getByTestId("phone-composer-more")).toHaveCount(0);
    await expect(trigger).toBeVisible();
    await expect(shell).toHaveCSS("min-height", "0px");
    await expect(shell).toHaveCSS("height", "110px");
    await expect(field).toHaveCSS("flex-basis", "0%");
    await expect(field).toHaveCSS("min-height", "0px");
    await expect(trigger).not.toHaveCSS("border-top-width", "4px");
    await prCapture.screenshot("tablet");
    await testPage.setViewportSize({ width: 320, height: 760 });
    await expect(leftActions.getByTestId("phone-composer-more")).toBeVisible();
    const rootFont = await testPage.evaluate(() => document.documentElement.style.fontSize);
    await testPage.evaluate(() => {
      document.documentElement.style.fontSize = "20px";
    });
    const toolbar = testPage.getByTestId("mobile-chat-input-toolbar");
    const shellBox = (await shell.boundingBox())!;
    const toolbarBox = (await toolbar.boundingBox())!;
    expect(toolbarBox.y - shellBox.y).toBeGreaterThanOrEqual(44);
    expect(toolbarBox.y + toolbarBox.height).toBeLessThanOrEqual(shellBox.y + shellBox.height + 1);
    await testPage.evaluate((value) => {
      document.documentElement.style.fontSize = value;
    }, rootFont);
    await testPage.setViewportSize(originalViewport);
    expect((await trigger.boundingBox())!.height).toBeGreaterThanOrEqual(44);
    await trigger.tap();
    await expect(testPage.getByTestId("session-mode-selector")).toBeVisible();
    await expect(
      testPage.locator("[cmdk-group-heading]").getByTestId("model-provider-icon"),
    ).toBeVisible();
    const modelListbox = testPage.getByRole("listbox");
    await expect(modelListbox.getByRole("option", { name: /Mock Smart/ })).toBeVisible({
      timeout: 5_000,
    });
    const modelOptions = modelListbox.getByRole("option");
    await expect(modelOptions.first()).toContainText("Mock Fast");
    await expect(modelOptions.first()).toHaveClass(/bg-card/);
    await expect(modelOptions.first()).toHaveClass(/border-primary\/50/);
    await expect(
      modelListbox
        .getByRole("option", { name: /Mock Fast/ })
        .getByTitle("Fast mock model for testing"),
    ).toBeVisible();
    await expect(
      modelListbox
        .getByRole("option", { name: /Mock Smart/ })
        .getByTitle("Smart mock model for testing"),
    ).toBeVisible();

    // Seed after the selector opens so a late task-page hydration cannot
    // replace the synthetic long menu before this test exercises it.
    await seedLongReasoningMenu(testPage, task.session_id!);

    const effortTrigger = testPage.getByTestId("config-option-trigger-effort");
    await expect(effortTrigger).toBeVisible();
    await expect(
      testPage.getByText("Controls how much reasoning the mock model uses", { exact: true }),
    ).toHaveCount(0);
    await effortTrigger.tap();
    const effortSection = testPage.getByTestId("config-option-section-effort");
    await expect(effortSection).toBeVisible();
    const lastReasoningLevel = effortSection.getByText("Reasoning level 10", { exact: true });
    await expect
      .poll(
        async () => {
          if (await lastReasoningLevel.isVisible()) return true;
          await seedLongReasoningMenu(testPage, task.session_id!);
          return false;
        },
        { message: "waiting for the synthetic long reasoning menu" },
      )
      .toBe(true);
    const overflow = await effortSection.evaluate((element) => ({
      clientHeight: element.clientHeight,
      overflowY: getComputedStyle(element).overflowY,
      scrollHeight: element.scrollHeight,
    }));
    await expect(lastReasoningLevel).toBeVisible();
    expect(overflow.overflowY).toBe("auto");
    expect(overflow.scrollHeight).toBeGreaterThan(overflow.clientHeight);
    const effortBox = await effortSection.boundingBox();
    expect(effortBox).not.toBeNull();
    await testPage.mouse.move(
      effortBox!.x + effortBox!.width / 2,
      effortBox!.y + effortBox!.height / 2,
    );
    await testPage.mouse.wheel(0, 800);
    await expect
      .poll(() => effortSection.evaluate((element) => element.scrollTop))
      .toBeGreaterThan(0);
    await testInfo.attach("task-model-reasoning-scroll-mobile", {
      body: await testPage.screenshot(),
      contentType: "image/png",
    });
    await expect(
      testPage.getByText("Controls how much reasoning the mock model uses", { exact: true }),
    ).toBeVisible();
    await expect(
      testPage.getByText("Faster responses with less reasoning", { exact: true }),
    ).toBeVisible();
    await testPage.getByRole("button", { name: "Low", exact: true }).tap();
    await expect(trigger).toHaveText("Mock Fast Low");
    await expect(trigger).not.toContainText("Medium");

    await expect(
      testPage.getByRole("option", { name: /Mock Fast/ }).getByTitle("Fast mock model for testing"),
    ).toBeVisible();
    await testInfo.attach("task-model-selector-mobile", {
      body: await testPage.screenshot(),
      contentType: "image/png",
    });
    await prCapture.screenshot("mobile-model-selector", {
      caption: "Mobile model selector remains reachable by touch",
    });

    const viewport = testPage.viewportSize();
    expect(viewport).not.toBeNull();
    const popoverBox = await testPage.getByRole("option", { name: /Mock Smart/ }).boundingBox();
    expect(popoverBox).not.toBeNull();
    expect(popoverBox!.x).toBeGreaterThanOrEqual(0);
    expect(popoverBox!.x + popoverBox!.width).toBeLessThanOrEqual(viewport!.width);
    expect(await testPage.evaluate(() => document.documentElement.scrollWidth)).toBeLessThanOrEqual(
      viewport!.width,
    );
  });

  test("stale runtime config without settlement keeps touch controls usable", async ({
    testPage,
    apiClient,
    seedData,
  }) => {
    const { task } = await seedAndOpenTask(testPage, apiClient, seedData);
    const sessionId = task.session_id;
    if (!sessionId) throw new Error("expected a seeded model-selector session");

    const trigger = testPage
      .getByTestId("mobile-chat-toolbar-left-actions")
      .getByTestId("model-config-trigger");
    await expect(trigger).toContainText("Mock Fast", { timeout: 15_000 });

    const seeded = await seedStaleRuntimeConfigWithoutSettlement(testPage, sessionId);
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

    const triggerBox = await trigger.boundingBox();
    expect(triggerBox).not.toBeNull();
    expect(triggerBox!.height).toBeGreaterThanOrEqual(44);

    await trigger.tap();
    const smartOption = testPage.getByRole("option", { name: /Mock Smart/ });
    await expect(smartOption).toBeVisible({ timeout: 5_000 });

    const viewport = testPage.viewportSize();
    expect(viewport).not.toBeNull();
    const optionBox = await smartOption.boundingBox();
    expect(optionBox).not.toBeNull();
    expect(optionBox!.x).toBeGreaterThanOrEqual(0);
    expect(optionBox!.x + optionBox!.width).toBeLessThanOrEqual(viewport!.width);
    expect(await testPage.evaluate(() => document.documentElement.scrollWidth)).toBeLessThanOrEqual(
      viewport!.width,
    );

    await smartOption.tap();
    await expect(trigger).toContainText("Mock Smart", { timeout: 5_000 });
    await expect
      .poll(async () => {
        const { sessions } = await apiClient.listTaskSessionDetails(task.id);
        const runtime = sessions.find((item) => item.id === sessionId)?.metadata?.runtime_config as
          | { model?: string }
          | undefined;
        return runtime?.model;
      })
      .toBe("mock-smart");

    const effortTrigger = testPage.getByTestId("config-option-trigger-effort");
    await expect(effortTrigger).toBeVisible({ timeout: 5_000 });
    await effortTrigger.tap();
    await expect(testPage.getByTestId("config-option-section-effort")).toBeVisible();

    expect(configRequests).toEqual(["model"]);
  });
});
