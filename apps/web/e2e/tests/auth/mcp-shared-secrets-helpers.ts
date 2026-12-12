import { expect, type Locator, type Page } from "@playwright/test";
import { backendFixture as test } from "../../fixtures/backend";
import { waitForHttp, watchWs } from "../../helpers/causal-waits";
import { waitForFiniteAnimations } from "../../helpers/animations";
import {
  assertNoDocumentHorizontalOverflow,
  assertVerticalCentersAligned,
} from "../../helpers/layout-assertions";
import type { MCPServerDefinition } from "../../../lib/types/http-mcp";
import type { SecretUsage } from "../../../lib/types/http-secrets";
import type { Automation, AutomationRun } from "../../../lib/types/automation";
import { adoptionWS as authenticatedWS } from "../../helpers/workspace-adoption";
import {
  clickOrTap,
  createSharedViaUI,
  listShared,
  setupSharedSecretUsers,
  sharedAction,
  SHARED_NAME,
  type SharedSetup,
} from "./shared-secrets-helpers";

const SERVER_NAME = "Portal Shared MCP";
const INPUT_NAME = "Authorization";
const TASK_TITLE = "Collaborator repo-free Shared MCP task";
const LONG_SECRET_NAME =
  "Shared documentation search credential for the Atlas platform and infrastructure team";

async function definitions(setup: SharedSetup) {
  const response = await setup.owner.request.get(
    `${setup.baseUrl}/api/v1/workspaces/${setup.workspaceId}/mcp-servers`,
  );
  expect(response.ok(), await response.text()).toBe(true);
  return ((await response.json()) as { servers: MCPServerDefinition[] }).servers;
}

async function openDefinition(page: Page, setup: SharedSetup, mobile: boolean, readOnly = false) {
  await page.goto(`/settings/workspaces/${setup.workspaceId}/mcp-servers`);
  const server = (await definitions(setup)).find((entry) => entry.display_name === SERVER_NAME);
  expect(server).toBeDefined();
  const card = page.getByTestId(`mcp-server-card-${server!.id}`);
  await expect(card).toHaveCount(1);
  await clickOrTap(
    card.getByRole("button", { name: readOnly ? "View definition" : "Edit", exact: true }),
    mobile,
  );
  const form = page.getByTestId("mcp-definition-form");
  await expect(form).toHaveCount(1);
  return form;
}

async function checkNarrowBindingPicker(page: Page, selector: Locator) {
  const viewport = page.viewportSize()!;
  await page.setViewportSize({ width: 320, height: 660 });
  await selector.tap();
  const option = page.getByRole("option").filter({ hasText: LONG_SECRET_NAME });
  await expect(option).toContainText("Shared / Owner and collaborators");
  await option.tap();
  await expect(selector).toContainText(LONG_SECRET_NAME);
  await expect(selector).toHaveAccessibleDescription("Shared / Owner and collaborators");
  await expect(page.getByRole("listbox")).toBeHidden();
  expect((await selector.boundingBox())!.height).toBeGreaterThanOrEqual(44);
  const textFits = await selector.evaluate((trigger) => {
    const value = trigger.querySelector("[data-slot=select-value]");
    const label = value?.querySelector<HTMLElement>("span");
    if (!value || !label) return false;
    const text = document.createRange();
    text.selectNodeContents(label);
    const lines = [...text.getClientRects()];
    const bounds = trigger.getBoundingClientRect();
    const valueStyle = getComputedStyle(value);
    const labelStyle = getComputedStyle(label);
    return (
      lines.length > 0 &&
      valueStyle.textAlign === "start" &&
      labelStyle.whiteSpace === "normal" &&
      label.scrollWidth <= label.clientWidth + 1 &&
      lines.every(
        (line) =>
          line.left >= bounds.left - 1 &&
          line.right <= bounds.right + 1 &&
          line.top >= bounds.top - 1 &&
          line.bottom <= bounds.bottom + 1,
      ) &&
      lines.every((line) => Math.abs(line.left - lines[0].left) <= 1)
    );
  });
  expect(textFits, "The full selected credential name wraps within the 320px picker").toBe(true);
  await assertNoDocumentHorizontalOverflow(page, "320px Shared MCP binding picker");
  const bindings = page
    .getByTestId("mcp-definition-form")
    .getByRole("group", { name: "Secret bindings", exact: true });
  await bindings.screenshot({ path: test.info().outputPath("shared-mcp-narrow-binding.png") });
  await page.setViewportSize(viewport);
  await selector.tap();
  await page.getByRole("option").filter({ hasText: SHARED_NAME }).tap();
}

async function createLongBindingSecret(setup: SharedSetup) {
  const response = await setup.owner.request.post(`${setup.baseUrl}/api/v1/secrets`, {
    headers: { "X-Kandev-Interim-Settings-Interlock": setup.interlock },
    data: {
      name: LONG_SECRET_NAME,
      value: "synthetic-long-name-value",
      scope: "workspace",
      workspace_id: setup.workspaceId,
      owner_kind: "workspace",
      use_policy: "collaborators",
    },
  });
  expect(response.status(), await response.text()).toBe(201);
  return ((await response.json()) as { id: string }).id;
}

export async function createRepoFreeTask(
  setup: SharedSetup,
  definitionId: string,
  options?: {
    envVars?: { key: string; secret_id?: string; value?: string }[];
    title?: string;
  },
) {
  const templatesResponse = await setup.owner.request.get(
    `${setup.baseUrl}/api/v1/workflow/templates`,
  );
  expect(templatesResponse.ok(), await templatesResponse.text()).toBe(true);
  const { templates } = (await templatesResponse.json()) as { templates: { id: string }[] };
  expect(templates.length).toBeGreaterThan(0);
  const workflowResponse = await setup.owner.request.post(`${setup.baseUrl}/api/v1/workflows`, {
    headers: { "X-Kandev-Interim-Settings-Interlock": setup.interlock },
    data: {
      workspace_id: setup.workspaceId,
      name: "Shared MCP workflow",
      workflow_template_id: templates[0].id,
    },
  });
  expect(workflowResponse.ok(), await workflowResponse.text()).toBe(true);
  const workflow = (await workflowResponse.json()) as { id: string };
  const agentsResponse = await setup.owner.request.get(`${setup.baseUrl}/api/v1/agents`);
  expect(agentsResponse.ok(), await agentsResponse.text()).toBe(true);
  const { agents } = (await agentsResponse.json()) as { agents: { profiles: { id: string }[] }[] };
  const agent = agents.find((entry) => entry.profiles?.length);
  expect(agent).toBeDefined();
  const executorsResponse = await setup.owner.request.get(`${setup.baseUrl}/api/v1/executors`);
  expect(executorsResponse.ok(), await executorsResponse.text()).toBe(true);
  const { executors } = (await executorsResponse.json()) as {
    executors: { id: string; type: string }[];
  };
  const local = executors.find((entry) => entry.type === "local");
  expect(local).toBeDefined();
  const profileResponse = await setup.owner.request.post(
    `${setup.baseUrl}/api/v1/executors/${local!.id}/profiles`,
    {
      headers: { "X-Kandev-Interim-Settings-Interlock": setup.interlock },
      data: {
        name: "Shared MCP local",
        ...(options?.envVars ? { env_vars: options.envVars } : {}),
      },
    },
  );
  expect(profileResponse.ok(), await profileResponse.text()).toBe(true);
  const profile = (await profileResponse.json()) as { id: string };
  const taskResponse = await setup.collaborator.request.post(`${setup.baseUrl}/api/v1/tasks`, {
    data: {
      workspace_id: setup.workspaceId,
      workflow_id: workflow.id,
      title: options?.title ?? TASK_TITLE,
      description: "/e2e:simple-message",
      agent_profile_id: agent!.profiles[0].id,
      executor_profile_id: profile.id,
      start_agent: true,
      mcp_server_ids: [definitionId],
      repositories: [],
    },
  });
  expect(taskResponse.ok(), await taskResponse.text()).toBe(true);
  const task = (await taskResponse.json()) as { id: string; session_id: string };
  expect(task.session_id).toBeTruthy();
  await expect
    .poll(
      async () => {
        const response = await setup.collaborator.request.get(
          `${setup.baseUrl}/api/v1/task-sessions/${task.session_id}`,
        );
        expect(response.ok(), await response.text()).toBe(true);
        return ((await response.json()) as { session: { state: string } }).session.state;
      },
      { timeout: 45_000 },
    )
    .toBe("WAITING_FOR_INPUT");
  return {
    ...task,
    workflowId: workflow.id,
    agentProfileId: agent!.profiles[0].id,
    executorProfileId: profile.id,
  };
}

export function registerMCPSharedSecretTests(mobile: boolean) {
  let setup: SharedSetup;
  let taskTarget: Awaited<ReturnType<typeof createRepoFreeTask>>;
  test.describe.serial(`Shared MCP ${mobile ? "phone" : "desktop"}`, () => {
    test.beforeAll(async ({ backend, browser }) => {
      setup = await setupSharedSecretUsers(backend, browser, mobile, "mcp-shared-secrets-auth");
    });
    test.afterAll(async ({ backend }) => {
      await Promise.all([setup?.owner.close(), setup?.collaborator.close(), setup?.viewer.close()]);
      await backend.restart();
    });

    test("manager saves a Shared credential binding with visible ownership and policy", async () => {
      const page = await setup.owner.newPage();
      await createSharedViaUI(page, setup, mobile);
      const [secret] = await listShared(setup.owner, setup);
      const longSecretID = mobile ? await createLongBindingSecret(setup) : undefined;
      await page.goto(`/settings/workspaces/${setup.workspaceId}/mcp-servers`);
      const settings = page.getByTestId("workspace-mcp-settings");
      await expect(settings).toHaveCount(1);
      await clickOrTap(settings.getByTestId("mcp-add-server"), mobile);
      const form = page.getByTestId("mcp-definition-form");
      await expect(form).toHaveCount(1);
      await form.getByLabel("Runtime name", { exact: true }).fill("portal-shared");
      await form.getByLabel("Display name", { exact: true }).fill(SERVER_NAME);
      await clickOrTap(form.getByLabel("Setup mode", { exact: true }), mobile);
      await clickOrTap(page.getByRole("option", { name: "Remote endpoint", exact: true }), mobile);
      await form.getByLabel("Remote URL", { exact: true }).fill("https://mcp.example.test/shared");
      await clickOrTap(
        form.getByRole("button", { name: "Add secret binding", exact: true }),
        mobile,
      );
      const input = form.getByLabel("Input name 1", { exact: true });
      await input.fill(INPUT_NAME);
      const selector = form.getByLabel("Secret 1", { exact: true });
      await clickOrTap(selector, mobile);
      const option = page.getByRole("option").filter({ hasText: SHARED_NAME });
      await expect(option).toHaveCount(1);
      await expect(option).toContainText("Shared / Owner and collaborators");
      if (mobile) {
        await waitForFiniteAnimations(page.getByRole("listbox"));
        expect((await selector.boundingBox())!.height).toBeGreaterThanOrEqual(44);
        expect((await option.boundingBox())!.height).toBeGreaterThanOrEqual(44);
      }
      await clickOrTap(option, mobile);
      await expect(form.locator("#mcp-secret-reference-0-policy")).toHaveText(
        "Shared / Owner and collaborators",
      );
      await expect(page.getByRole("listbox")).toBeHidden();
      if (mobile) {
        await checkNarrowBindingPicker(page, selector);
      } else {
        expect((await selector.boundingBox())!.height).toBeCloseTo(28, 0);
        const remove = form.getByRole("button", { name: "Remove input 1" });
        await assertVerticalCentersAligned(input, selector, "Input name and picker");
        await assertVerticalCentersAligned(remove, selector, "Remove and picker");
      }
      await assertNoDocumentHorizontalOverflow(page, "Shared MCP binding form");
      await form
        .locator("#mcp-secret-reference-0-policy")
        .evaluate((element) => element.closest("fieldset")?.scrollIntoView({ block: "center" }));
      await page.screenshot({
        path: test.info().outputPath("shared-mcp-binding.png"),
        fullPage: true,
      });
      const save = page
        .getByTestId("settings-floating-save")
        .getByRole("button", { name: "Save changes" });
      if (mobile) expect((await save.boundingBox())!.height).toBeGreaterThanOrEqual(44);
      const savedDefinition = waitForHttp(page, "POST", /\/mcp-servers$/);
      await clickOrTap(save, mobile);
      await savedDefinition;
      await expect(form).toHaveCount(0);
      const created = (await definitions(setup)).filter(
        (entry) => entry.display_name === SERVER_NAME,
      );
      expect(created).toHaveLength(1);
      expect(created[0].secret_bindings).toEqual([
        { input_name: INPUT_NAME, secret_id: secret.id },
      ]);
      if (longSecretID) {
        const response = await setup.owner.request.delete(
          `${setup.baseUrl}/api/v1/secrets/${longSecretID}?workspace_id=${setup.workspaceId}`,
          { headers: { "X-Kandev-Interim-Settings-Interlock": setup.interlock } },
        );
        expect(response.ok(), await response.text()).toBe(true);
      }
      await page.reload();
      const saved = await openDefinition(page, setup, mobile);
      await expect(saved.getByLabel("Secret 1", { exact: true })).toContainText(SHARED_NAME);
      await expect(saved.locator("#mcp-secret-reference-0-policy")).toHaveText(
        "Shared / Owner and collaborators",
      );
      await page.route(
        `**/api/v1/workspaces/${setup.workspaceId}/mcp-servers/${created[0].id}`,
        async (route) => {
          if (route.request().method() !== "PATCH") return route.continue();
          await route.fulfill({
            status: 403,
            json: { error: "internal English permission failure", error_code: "forbidden" },
          });
        },
      );
      await saved.getByLabel("Description", { exact: true }).fill("Unsaved permission-race draft");
      const denied = waitForHttp(page, "PATCH", new RegExp(`/mcp-servers/${created[0].id}$`));
      await clickOrTap(
        page.getByTestId("settings-floating-save").getByRole("button", { name: "Save changes" }),
        mobile,
      );
      expect((await denied).status()).toBe(403);
      await expect(saved.getByRole("alert")).toHaveText(
        "You can view MCP server definitions. Managing definitions requires workspace secret management permission.",
      );
      await expect(saved.getByLabel("Description", { exact: true })).toHaveValue(
        "Unsaved permission-race draft",
      );
      expect(
        (await definitions(setup)).find((entry) => entry.id === created[0].id)?.description,
      ).toBe(created[0].description);
      await page.close();
    });

    test("collaborator reads definitions and retains independent session selection and attributed use", async () => {
      test.setTimeout(120_000);
      const page = await setup.collaborator.newPage();
      watchWs(page);
      await page.goto(`/settings/workspaces/${setup.workspaceId}/mcp-servers`);
      const settings = page.getByTestId("workspace-mcp-settings");
      await expect(
        settings.getByRole("button", { name: "Add MCP server", exact: true }),
      ).toBeDisabled();
      await expect(settings.getByRole("tab", { name: "Marketplace", exact: true })).toBeDisabled();
      const server = (await definitions(setup)).find(
        (entry) => entry.display_name === SERVER_NAME,
      )!;
      const card = settings.getByTestId(`mcp-server-card-${server.id}`);
      await expect(card).toContainText("Read only");
      await expect(card.getByRole("button", { name: "Edit", exact: true })).toHaveCount(0);
      await expect(card.getByRole("button", { name: "Disable", exact: true })).toHaveCount(0);
      await expect(
        card.getByRole("button", { name: "Delete MCP server", exact: true }),
      ).toHaveCount(0);
      await expect(card.getByRole("button", { name: "Use in", exact: true })).toBeEnabled();
      const form = await openDefinition(page, setup, mobile, true);
      await expect(form.getByLabel("Display name", { exact: true })).toBeDisabled();
      await expect(form.getByLabel("Secret 1", { exact: true })).toBeDisabled();
      await expect(form.locator("#mcp-secret-reference-0-policy")).toHaveText(
        "Shared / Owner and collaborators",
      );
      await expect(page.getByTestId("settings-floating-save")).toHaveCount(0);
      await assertNoDocumentHorizontalOverflow(page, "read-only Shared MCP form");
      await page.screenshot({
        path: test.info().outputPath("shared-mcp-read-only.png"),
        fullPage: true,
      });
      await form
        .locator("#mcp-secret-reference-0-policy")
        .evaluate((element) => element.closest("fieldset")?.scrollIntoView({ block: "center" }));
      await page.screenshot({
        path: test.info().outputPath("shared-mcp-read-only-binding.png"),
        fullPage: true,
      });

      const task = await createRepoFreeTask(setup, server.id);
      taskTarget = task;
      await page.goto(`/t/${task.id}`);
      await clickOrTap(page.getByTestId("mcp-status-trigger"), mobile);
      const explorer = page.getByTestId("mcp-server-explorer");
      await expect(explorer).toHaveCount(1);
      await clickOrTap(explorer.getByTestId("mcp-customize-tab"), mobile);
      const inherited = explorer.getByTestId(`mcp-inherited-server-${server.id}`);
      await expect(inherited).toHaveCount(1);
      const saved = waitForHttp(
        page,
        "PUT",
        new RegExp(`/api/v1/task-sessions/${task.session_id}/mcp-selections`),
      );
      await clickOrTap(
        inherited.getByRole("button", { name: "Exclude for this session", exact: true }),
        mobile,
      );
      expect((await saved).ok()).toBe(true);
      await expect(
        inherited.getByRole("button", { name: "Restore inheritance", exact: true }),
      ).toBeEnabled();
      await assertNoDocumentHorizontalOverflow(page, "collaborator MCP selection");
      await page.route(
        `**/api/v1/task-sessions/${task.session_id}/mcp-selections*`,
        async (route) => {
          if (route.request().method() !== "GET") return route.continue();
          const response = await route.fetch();
          const body = await response.json();
          body.mcp_state = {
            ...body.mcp_state,
            apply_state: "failed",
            failure_code: "secret_resolution_failed",
            failure_summary: JSON.stringify({
              runtime_name: "portal-shared",
              input_name: INPUT_NAME,
            }),
          };
          await route.fulfill({ response, json: body });
        },
      );
      await page.reload();
      await clickOrTap(page.getByTestId("mcp-status-trigger"), mobile);
      const failureExplorer = page.getByTestId("mcp-server-explorer");
      await clickOrTap(failureExplorer.getByTestId("mcp-customize-tab"), mobile);
      const notice = failureExplorer
        .getByTestId("mcp-customization-scroll")
        .getByTestId("mcp-application-summary");
      await expect(notice).toHaveCount(1);
      await expect(notice).toHaveAttribute("data-state", "failed");
      await expect(notice).toContainText(
        'MCP "portal-shared" input "Authorization" is unavailable to this account.',
      );
      await expect(notice).toContainText("The last accepted setup is kept for comparison.");
      await notice.evaluate((element) => element.scrollIntoView({ block: "center" }));
      await expect(
        notice.getByText(
          'MCP "portal-shared" input "Authorization" is unavailable to this account.',
          { exact: true },
        ),
      ).toBeVisible();
      await assertNoDocumentHorizontalOverflow(page, "Shared MCP unavailable credential context");
      await waitForFiniteAnimations(failureExplorer);
      await failureExplorer.screenshot({
        path: test.info().outputPath("shared-mcp-unavailable.png"),
      });
      await page.close();

      const ownerPage = await setup.owner.newPage();
      watchWs(ownerPage);
      await ownerPage.goto(`/settings/workspaces/${setup.workspaceId}/secrets`);
      const usageLoaded = waitForHttp(ownerPage, "GET", /\/secrets\/[^/]+\/uses$/);
      await sharedAction(ownerPage, "View usage", mobile);
      await usageLoaded;
      const usage = ownerPage.getByTestId("secret-usage-dialog");
      await expect(usage).toContainText("Shared Collaborator");
      const [secret] = await listShared(setup.owner, setup);
      const usesResponse = await setup.owner.request.get(
        `${setup.baseUrl}/api/v1/secrets/${secret.id}/uses?workspace_id=${setup.workspaceId}`,
      );
      expect(usesResponse.ok(), await usesResponse.text()).toBe(true);
      const taskUses = ((await usesResponse.json()) as SecretUsage[]).filter(
        (use) => use.task_id === task.id,
      );
      expect(taskUses.length).toBeGreaterThan(0);
      for (const use of taskUses) {
        expect(use.actor_user_id).toBe(setup.collaboratorId);
        expect(use.env_key).toBe(`mcp.${server.id}.${INPUT_NAME}`);
      }
      const taskLinks = usage.getByRole("link", { name: TASK_TITLE, exact: true });
      await expect(taskLinks).toHaveCount(taskUses.length);
      for (const link of await taskLinks.all()) {
        await expect(link).toBeVisible();
        await expect(link).toHaveAttribute("href", `/t/${task.id}`);
      }
      await ownerPage.close();
    });

    test("native automation records a denied firing and a new admitted firing under its saved creator", async () => {
      test.setTimeout(120_000);
      const server = (await definitions(setup)).find(
        (entry) => entry.display_name === SERVER_NAME,
      )!;
      const [secret] = await listShared(setup.owner, setup);
      const readUses = async () => {
        const response = await setup.owner.request.get(
          `${setup.baseUrl}/api/v1/secrets/${secret.id}/uses?workspace_id=${setup.workspaceId}`,
        );
        expect(response.ok(), await response.text()).toBe(true);
        return (await response.json()) as SecretUsage[];
      };
      const setPolicy = async (use_policy: "owner" | "collaborators") => {
        const response = await setup.owner.request.put(
          `${setup.baseUrl}/api/v1/secrets/${secret.id}?workspace_id=${setup.workspaceId}`,
          {
            headers: { "X-Kandev-Interim-Settings-Interlock": setup.interlock },
            data: { use_policy },
          },
        );
        expect(response.ok(), await response.text()).toBe(true);
      };
      const baselineUses = await readUses();
      const page = await setup.collaborator.newPage();
      const watcher = watchWs(page);
      await page.goto(`/settings/workspaces/${setup.workspaceId}/automations`);
      const stepsResponse = await setup.owner.request.get(
        `${setup.baseUrl}/api/v1/workflows/${taskTarget.workflowId}/workflow/steps`,
      );
      expect(stepsResponse.ok(), await stepsResponse.text()).toBe(true);
      const { steps } = (await stepsResponse.json()) as {
        steps: { id: string; is_start_step?: boolean }[];
      };
      const start = steps.find((step) => step.is_start_step);
      expect(start).toBeDefined();
      const automation = await authenticatedWS<Automation>(
        page,
        setup.baseUrl,
        "automation.create",
        {
          workspace_id: setup.workspaceId,
          name: "Shared MCP creator attribution",
          workflow_id: taskTarget.workflowId,
          workflow_step_id: start!.id,
          agent_profile_id: taskTarget.agentProfileId,
          executor_profile_id: taskTarget.executorProfileId,
          task_mode: "normal_task",
          repository_mode: "none",
          repository_ids: [],
          prompt: "/e2e:simple-message",
          max_concurrent_runs: 1,
          continuation_policy: "new_task",
          mcp_selection: { builtin_packages: ["core"], definition_ids: [server.id] },
          enabled: true,
          retry_policy: { mode: "disabled" },
          triggers: [],
        },
      );
      expect(automation.id).toBeTruthy();
      expect(automation.triggers ?? []).toEqual([]);
      const readRuns = () =>
        authenticatedWS<AutomationRun[]>(page, setup.baseUrl, "automation.runs.list", {
          automation_id: automation.id,
        });
      const fire = async () => {
        const triggered = watcher.waitForResponse("automation.trigger");
        await clickOrTap(page.getByTestId("automation-run-now"), mobile);
        expect((await triggered).rawPayload).toMatchObject({ triggered: true });
      };
      try {
        await setPolicy("owner");
        await page.goto(`/automations/${automation.id}`);
        await fire();
        await expect
          .poll(
            async () => {
              const runs = await readRuns();
              return runs.length === 1 && runs[0].status;
            },
            { timeout: 45_000 },
          )
          .toBe("failed");
        const [failed] = await readRuns();
        expect(failed.task_id).toBeFalsy();
        expect(failed.session_id).toBeFalsy();
        expect(failed.turn_id).toBeFalsy();
        expect(failed.error_message).toMatch(/credential.*unavailable/i);
        expect(failed.error_message).not.toContain("team-secret-value");
        expect(await readUses()).toEqual(baselineUses);
        const refreshed = watcher.waitForResponse("automation.runs.list", {
          requestWhere: (payload) => payload.automation_id === automation.id,
        });
        await clickOrTap(page.getByTestId("automation-refresh"), mobile);
        await refreshed;
        await expect(page.getByTestId("automation-activity")).toContainText("Failed");
        await expect(page.getByTestId("automation-credential-error")).toContainText(
          "Authorization from MCP server portal-shared is unavailable.",
        );
        await expect(page.getByTestId("automation-run-read-restricted")).toHaveCount(0);

        await page.reload();
        await expect(page.getByTestId("automation-credential-error")).toContainText(
          "Authorization from MCP server portal-shared is unavailable.",
        );
        await expect(page.getByTestId("automation-run-read-restricted")).toHaveCount(0);
        await page.screenshot({
          path: test.info().outputPath("shared-mcp-automation-denied.png"),
          fullPage: true,
        });

        await setPolicy("collaborators");
        await fire();
        await expect
          .poll(
            async () => {
              const runs = (await readRuns()).filter((run) => run.id !== failed.id);
              return runs.length === 1 && runs[0].status;
            },
            { timeout: 45_000 },
          )
          .toBe("succeeded");
        const runs = await readRuns();
        expect(runs).toHaveLength(2);
        const admitted = runs.find((run) => run.id !== failed.id)!;
        expect(admitted.task_id).toBeTruthy();
        const uses = (await readUses()).filter((use) => use.automation_run_id === admitted.id);
        expect(uses.length).toBeGreaterThan(0);
        for (const use of uses) {
          expect(use.actor_user_id).toBe(setup.collaboratorId);
          expect(use.task_id).toBe(admitted.task_id);
          expect(use.env_key).toBe(`mcp.${server.id}.${INPUT_NAME}`);
        }
        await page.reload();
        await expect(page.getByTestId("automation-activity")).toContainText("Succeeded");
        await assertNoDocumentHorizontalOverflow(page, "Shared MCP native automation history");
      } finally {
        await setPolicy("collaborators");
        await page.close();
      }
    });

    test("deletion names the MCP input and unavailable metadata preserves the missing binding", async () => {
      const page = await setup.owner.newPage();
      watchWs(page);
      await page.goto(`/settings/workspaces/${setup.workspaceId}/secrets`);
      const referencesLoaded = waitForHttp(page, "GET", /\/secrets\/[^/]+\/references$/);
      await sharedAction(page, "Delete secret", mobile);
      await referencesLoaded;
      const conflict = page.getByTestId("secret-delete-conflict-dialog");
      await expect(conflict).toHaveCount(1);
      await expect(conflict).toContainText(INPUT_NAME);
      const link = conflict.getByRole("link", { name: SERVER_NAME, exact: true });
      await expect(link).toHaveAttribute(
        "href",
        new RegExp(`/settings/workspaces/${setup.workspaceId}/mcp-servers\\?`),
      );
      await waitForFiniteAnimations(conflict);
      if (mobile) expect((await link.boundingBox())!.height).toBeGreaterThanOrEqual(44);
      await assertNoDocumentHorizontalOverflow(page, "Shared MCP deletion references");
      await clickOrTap(link, mobile);
      await expect(page).toHaveURL(
        new RegExp(`/settings/workspaces/${setup.workspaceId}/mcp-servers\\?`),
      );
      await page.route("**/api/v1/secrets?**", async (route) => {
        await route.fulfill({ json: [] });
      });
      const form = await openDefinition(page, setup, mobile);
      await expect(form.getByLabel("Secret 1", { exact: true })).toContainText(
        "Missing secret reference",
      );
      await expect(form.locator("#mcp-secret-name-0")).toHaveValue(INPUT_NAME);
      await expect(page.getByTestId("settings-floating-save")).toHaveCount(0);
      await page.close();
    });
  });
}
