import type { Automation } from "../../../lib/types/automation";
import { adoptionWS as authenticatedWS } from "../../helpers/workspace-adoption";
import { expect, type Page } from "@playwright/test";
import { backendFixture as test } from "../../fixtures/backend";
import { assertNoDocumentHorizontalOverflow } from "../../helpers/layout-assertions";
import { runAxeScan, summarizeAxeViolations } from "../../helpers/axe";
import { waitForFiniteAnimations } from "../../helpers/animations";
import { waitForHttp, watchWs } from "../../helpers/causal-waits";
import {
  clickOrTap,
  openExecutorEnvironmentTab,
  setupSharedSecretUsers,
  type SharedSetup,
} from "./shared-secrets-helpers";
import type { WorkspaceProfileSlot } from "../../../lib/api/domains/workspace-profile-bindings-api";

const KEY = "TEAM_SLOT_TOKEN";
const ORG_NAME = "Organization credential for the shared platform engineering workspace";
const SHARED_NAME = "Workspace credential for the shared platform engineering workspace";

async function slots(setup: SharedSetup) {
  const response = await setup.owner.request.get(
    `${setup.baseUrl}/api/v1/workspaces/${setup.workspaceId}/profile-secret-bindings`,
  );
  expect(response.ok(), await response.text()).toBe(true);
  return ((await response.json()) as { slots: WorkspaceProfileSlot[] }).slots;
}
async function seedProfileAndSecrets(setup: SharedSetup) {
  const response = await setup.owner.request.get(`${setup.baseUrl}/api/v1/executors`);
  expect(response.ok()).toBe(true);
  const { executors } = (await response.json()) as { executors: { id: string; type: string }[] };
  const executor = executors.find((item) => item.type === "local");
  expect(executor).toBeDefined();
  const profileResponse = await setup.owner.request.post(
    `${setup.baseUrl}/api/v1/executors/${executor!.id}/profiles`,
    {
      headers: { "X-Kandev-Interim-Settings-Interlock": setup.interlock },
      data: { name: "Workspace slot executor", env_vars: [{ key: KEY, value: "prior-literal" }] },
    },
  );
  expect(profileResponse.ok(), await profileResponse.text()).toBe(true);
  const profile = (await profileResponse.json()) as { id: string };
  const created = [];
  for (const ownerKind of ["org", "workspace"]) {
    const secretResponse = await setup.owner.request.post(`${setup.baseUrl}/api/v1/secrets`, {
      data: {
        name: ownerKind === "org" ? ORG_NAME : SHARED_NAME,
        value: `synthetic-${ownerKind}-value`,
        owner_kind: ownerKind,
        ...(ownerKind === "org"
          ? { access_policy: "selected_workspaces", allowed_workspace_ids: [setup.workspaceId] }
          : { scope: "workspace", workspace_id: setup.workspaceId, use_policy: "collaborators" }),
      },
    });
    expect(secretResponse.ok(), await secretResponse.text()).toBe(true);
    created.push((await secretResponse.json()) as { id: string });
  }
  return { profile, org: created[0], shared: created[1] };
}
async function choose(page: Page, slotId: string, label: string, mobile: boolean) {
  const trigger = page.getByTestId(`workspace-profile-slot-${slotId}`);
  await clickOrTap(trigger, mobile);
  if (mobile)
    await expect(
      page.getByRole("dialog", { name: "Choose credential", exact: true }),
    ).toBeVisible();
  const option = page.getByRole("option", { name: label, exact: false });
  await expect(option).toBeVisible();
  await expect(option).toContainText(label === ORG_NAME ? "Organization" : "Shared");
  const name = option.getByText(label, { exact: true });
  expect(
    await name.evaluate((element) => element.scrollWidth <= element.clientWidth + 1),
    "Show the complete credential name while choosing",
  ).toBe(true);
  if (label === SHARED_NAME) {
    await waitForFiniteAnimations(
      mobile
        ? page.getByRole("dialog", { name: "Choose credential", exact: true })
        : page.getByTestId("workspace-profile-slot-options"),
    );
    await page.screenshot({
      path: test.info().outputPath("workspace-profile-credential-picker.png"),
    });
  }
  await clickOrTap(option, mobile);
  await expect(trigger).toContainText(label);
  await expect(trigger).toHaveAccessibleDescription(label);
  await expect(trigger).toBeFocused();
}
async function save(page: Page, mobile: boolean, expectedStatus = 200) {
  const saved = waitForHttp(page, "PATCH", /\/profile-secret-bindings$/);
  await clickOrTap(
    page
      .getByTestId("settings-floating-save")
      .getByRole("button", { name: /^(Save changes|Retry save)$/ }),
    mobile,
  );
  expect((await saved).status()).toBe(expectedStatus);
}

type SlotAgent = { id: string; name: string; profiles: { id: string }[] };
type SlotAgentProfile = {
  id: string;
  env_vars: { key: string; workspace_secret_slot_id?: string }[];
  provider_api_key_workspace_slot_id?: string;
};
async function createSlotAgent(
  setup: SharedSetup,
  name: string,
  env_vars: { key: string; value?: string; secret_id?: string }[],
) {
  const response = await setup.owner.request.get(`${setup.baseUrl}/api/v1/agents`);
  expect(response.ok()).toBe(true);
  const { agents } = (await response.json()) as { agents: SlotAgent[] };
  const agent = agents.find((item) => item.name === "mock-agent")!;
  expect(agent).toBeDefined();
  const created = await setup.owner.request.post(
    `${setup.baseUrl}/api/v1/agents/${agent.id}/profiles`,
    {
      headers: { "X-Kandev-Interim-Settings-Interlock": setup.interlock },
      data: { name, model: "mock-fast", auto_approve: true, env_vars },
    },
  );
  expect(created.ok(), await created.text()).toBe(true);
  return { agent, profile: (await created.json()) as SlotAgentProfile };
}
async function readSlotAgent(setup: SharedSetup, id: string) {
  const response = await setup.owner.request.get(`${setup.baseUrl}/api/v1/agents`);
  expect(response.ok()).toBe(true);
  const { agents } = (await response.json()) as { agents: { profiles: SlotAgentProfile[] }[] };
  const profile = agents.flatMap((agent) => agent.profiles).find((item) => item.id === id);
  expect(profile).toBeDefined();
  return profile!;
}

async function saveAgentProfile(page: Page, id: string, mobile: boolean) {
  const saved = waitForHttp(page, "PATCH", new RegExp(`/api/v1/agent-profiles/${id}$`));
  await clickOrTap(
    page
      .getByTestId("settings-floating-save")
      .getByRole("button", { name: "Save changes", exact: true }),
    mobile,
  );
  expect((await saved).ok()).toBe(true);
}
async function createSlotWorkflow(setup: SharedSetup) {
  const templatesResponse = await setup.owner.request.get(
    `${setup.baseUrl}/api/v1/workflow/templates`,
  );
  expect(templatesResponse.ok()).toBe(true);
  const { templates } = (await templatesResponse.json()) as { templates: { id: string }[] };
  const workflowResponse = await setup.owner.request.post(`${setup.baseUrl}/api/v1/workflows`, {
    headers: { "X-Kandev-Interim-Settings-Interlock": setup.interlock },
    data: {
      workspace_id: setup.workspaceId,
      name: "Slot automation workflow",
      workflow_template_id: templates[0].id,
    },
  });
  expect(workflowResponse.ok()).toBe(true);
  const workflow = (await workflowResponse.json()) as { id: string };
  const stepsResponse = await setup.owner.request.get(
    `${setup.baseUrl}/api/v1/workflows/${workflow.id}/workflow/steps`,
  );
  expect(stepsResponse.ok()).toBe(true);
  const { steps } = (await stepsResponse.json()) as {
    steps: { id: string; is_start_step?: boolean }[];
  };
  const executorsResponse = await setup.owner.request.get(`${setup.baseUrl}/api/v1/executors`);
  const { executors } = (await executorsResponse.json()) as {
    executors: { id: string; type: string }[];
  };
  const executor = executors.find((item) => item.type === "local")!;
  const profileResponse = await setup.owner.request.post(
    `${setup.baseUrl}/api/v1/executors/${executor.id}/profiles`,
    {
      headers: { "X-Kandev-Interim-Settings-Interlock": setup.interlock },
      data: { name: "Slot automation local" },
    },
  );
  expect(profileResponse.ok()).toBe(true);
  const profile = (await profileResponse.json()) as { id: string };
  return {
    workflowId: workflow.id,
    stepId: steps.find((item) => item.is_start_step)!.id,
    executorProfileId: profile.id,
  };
}

export function registerWorkspaceProfileSlotTests(mobile: boolean) {
  let setup: SharedSetup;
  test.describe.serial(`workspace profile slots ${mobile ? "phone" : "desktop"}`, () => {
    test.setTimeout(120_000);
    test.beforeAll(async ({ backend, browser }) => {
      setup = await setupSharedSecretUsers(
        backend,
        browser,
        mobile,
        `profile-slots-${mobile ? "phone" : "desktop"}`,
      );
    });
    test.afterAll(async ({ backend }) => {
      await Promise.all([setup?.owner.close(), setup?.collaborator.close(), setup?.viewer.close()]);
      await backend.restart();
    });
    // @covers AC-WORKSPACES-PROFILE-SLOTS-001.1 AC-WORKSPACES-PROFILE-SLOTS-004.1 AC-WORKSPACES-PROFILE-SLOTS-004.2
    test("declares, binds, replaces and removes credentials with safe collaborator views", async () => {
      const { profile, org, shared } = await seedProfileAndSecrets(setup);
      const page = await setup.owner.newPage();
      watchWs(page);
      if (mobile) await page.setViewportSize({ width: 320, height: 740 });
      await page.goto(`/settings/executors/${profile.id}`);
      await openExecutorEnvironmentTab(page, mobile);
      const row = page.getByTestId("env-var-row-0");
      await expect(row.getByRole("textbox", { name: "Key", exact: true })).toHaveValue(KEY);
      await clickOrTap(row.getByRole("combobox", { name: "Mode", exact: true }), mobile);
      await clickOrTap(
        page.getByRole("option", { name: "Workspace-provided", exact: true }),
        mobile,
      );
      const declared = waitForHttp(
        page,
        "PATCH",
        new RegExp(`/api/v1/executors/[^/]+/profiles/${profile.id}$`),
      );
      await clickOrTap(
        page
          .getByTestId("settings-floating-save")
          .getByRole("button", { name: "Save changes", exact: true }),
        mobile,
      );
      expect((await declared).ok()).toBe(true);
      const [slot] = (await slots(setup)).filter(
        (item) => item.profile_id === profile.id && item.key === KEY,
      );
      expect(slot.state).toBe("unbound");
      await clickOrTap(page.getByRole("tab", { name: "General", exact: true }), mobile);
      await page.locator("#profile-name").fill("Workspace slot executor updated");
      const secondSave = waitForHttp(
        page,
        "PATCH",
        new RegExp(`/api/v1/executors/[^/]+/profiles/${profile.id}$`),
      );
      await clickOrTap(
        page
          .getByTestId("settings-floating-save")
          .getByRole("button", { name: "Save changes", exact: true }),
        mobile,
      );
      expect((await secondSave).ok()).toBe(true);
      expect(
        (await slots(setup)).find((item) => item.profile_id === profile.id && item.key === KEY)
          ?.slot_id,
      ).toBe(slot.slot_id);

      await page.goto(`/settings/workspaces/${setup.workspaceId}`);
      const workspaceTabs = page.getByTestId("workspace-settings-tabs");
      await clickOrTap(workspaceTabs.getByRole("link", { name: "Profile credentials" }), mobile);
      const root = page.getByTestId("workspace-profile-credentials");
      await expect(root).toBeVisible();
      await expect(page.getByTestId(`workspace-profile-slot-${slot.slot_id}`)).toBeEnabled();
      const accessibility = await runAxeScan(page);
      const critical = accessibility.violations.filter(
        (violation) => violation.impact === "critical",
      );
      expect(critical, summarizeAxeViolations({ ...accessibility, violations: critical })).toEqual(
        [],
      );
      await choose(page, slot.slot_id, ORG_NAME, mobile);
      await save(page, mobile);
      expect((await slots(setup)).find((item) => item.slot_id === slot.slot_id)?.secret_id).toBe(
        org.id,
      );
      await page.reload();
      const credentialPicker = page.getByTestId(`workspace-profile-slot-${slot.slot_id}`);
      await expect(credentialPicker).toContainText(ORG_NAME);
      if (mobile) {
        await choose(page, slot.slot_id, ORG_NAME, mobile);
      } else {
        await credentialPicker.press("Enter");
        await page
          .getByTestId("workspace-profile-slot-options")
          .getByRole("combobox")
          .press("Enter");
        await expect(credentialPicker).toBeFocused();
        await expect(credentialPicker).toHaveAccessibleDescription(ORG_NAME);
      }
      await expect(page.getByTestId("settings-floating-save")).toHaveCount(0);
      await choose(page, slot.slot_id, SHARED_NAME, mobile);
      const stale = (await slots(setup)).find((item) => item.slot_id === slot.slot_id)!;
      const concurrent = await setup.owner.request.patch(
        `${setup.baseUrl}/api/v1/workspaces/${setup.workspaceId}/profile-secret-bindings`,
        {
          data: {
            bindings: [
              {
                slot_id: slot.slot_id,
                profile_kind: slot.profile_kind,
                profile_id: profile.id,
                secret_id: "",
                expected_revision: stale.revision,
              },
            ],
          },
        },
      );
      expect(concurrent.ok(), await concurrent.text()).toBe(true);
      await save(page, mobile, 409);
      await expect(root.getByRole("alert").first()).toContainText("Credentials changed elsewhere");
      await expect(page.getByTestId(`workspace-profile-slot-${slot.slot_id}`)).toContainText(
        SHARED_NAME,
      );
      await clickOrTap(
        root.getByRole("button", { name: "Reload and review", exact: true }),
        mobile,
      );
      await expect(
        page
          .getByTestId("settings-floating-save")
          .getByRole("button", { name: /^(Save changes|Retry save)$/ }),
      ).toBeEnabled();
      await save(page, mobile);
      expect((await slots(setup)).find((item) => item.slot_id === slot.slot_id)?.secret_id).toBe(
        shared.id,
      );
      await assertNoDocumentHorizontalOverflow(page, "workspace profile credentials");
      const sectionBox = (await root.boundingBox())!;
      const removeBox = (await root
        .getByRole("button", { name: "Remove", exact: true })
        .boundingBox())!;
      expect(removeBox.x + removeBox.width).toBeLessThanOrEqual(sectionBox.x + sectionBox.width);
      if (mobile)
        expect(
          (await page.getByTestId(`workspace-profile-slot-${slot.slot_id}`).boundingBox())!.height,
        ).toBeGreaterThanOrEqual(44);
      await page.screenshot({
        path: test.info().outputPath("workspace-profile-credentials.png"),
        fullPage: true,
      });
      const collaborator = await setup.collaborator.newPage();
      watchWs(collaborator);
      await collaborator.goto(`/settings/workspaces/${setup.workspaceId}/profile-credentials`);
      await expect(collaborator.getByTestId("workspace-profile-credentials")).toContainText(
        "Configured",
      );
      await expect(collaborator.getByTestId(`workspace-profile-slot-${slot.slot_id}`)).toHaveCount(
        0,
      );
      await expect(collaborator.getByTestId("workspace-profile-credentials")).not.toContainText(
        SHARED_NAME,
      );
      const safe = await setup.collaborator.request.get(
        `${setup.baseUrl}/api/v1/workspaces/${setup.workspaceId}/profile-secret-bindings`,
      );
      expect(await safe.text()).not.toContain(shared.id);
      const denied = await setup.collaborator.request.patch(
        `${setup.baseUrl}/api/v1/workspaces/${setup.workspaceId}/profile-secret-bindings`,
        { data: { bindings: [] } },
      );
      expect(denied.status()).toBe(403);
      await clickOrTap(root.getByRole("button", { name: "Remove", exact: true }), mobile);
      await save(page, mobile);
      await page.reload();
      await expect(page.getByTestId(`workspace-profile-slot-${slot.slot_id}`)).toContainText(
        "Not configured",
      );
    });
    // @covers AC-WORKSPACES-PROFILE-SLOTS-001.1 AC-WORKSPACES-PROFILE-SLOTS-004.1
    test("Agent environment and provider workspace sources survive save, reload and rename", async () => {
      const { agent, profile } = await createSlotAgent(setup, "Agent slot settings", [
        { key: "AGENT_SLOT", value: "prior" },
      ]);
      const page = await setup.owner.newPage();
      watchWs(page);
      if (mobile) await page.setViewportSize({ width: 320, height: 740 });
      await page.goto(`/settings/agents/${agent.name}/profiles/${profile.id}`);
      const row = page.getByTestId("env-var-row-0");
      await clickOrTap(row.getByRole("combobox", { name: "Mode", exact: true }), mobile);
      await clickOrTap(
        page.getByRole("option", { name: "Workspace-provided", exact: true }),
        mobile,
      );
      await clickOrTap(page.getByTestId("provider-kind-select"), mobile);
      await clickOrTap(page.getByRole("option", { name: /OpenAI-compatible provider/i }), mobile);
      await page.getByTestId("provider-base-url-input").fill("https://provider.example.invalid/v1");
      const optionalKeyHelp = page.getByText("Leave unset for a router that needs no auth.", {
        exact: false,
      });
      await expect(optionalKeyHelp).toBeVisible();
      await clickOrTap(page.getByTestId("provider-key-source"), mobile);
      await clickOrTap(
        page.getByRole("option", { name: "Workspace-provided", exact: true }),
        mobile,
      );
      await expect(optionalKeyHelp).toHaveCount(0);
      await saveAgentProfile(page, profile.id, mobile);
      let stored = await readSlotAgent(setup, profile.id);
      const providerSlot = stored.provider_api_key_workspace_slot_id;
      const originalSlot = stored.env_vars[0].workspace_secret_slot_id;
      expect(providerSlot).toBeTruthy();
      expect(originalSlot).toBeTruthy();
      await page.reload();
      await expect(page.getByTestId("provider-key-source")).toContainText("Workspace-provided");
      await expect(
        page.getByTestId("env-var-row-0").getByRole("combobox", { name: "Mode", exact: true }),
      ).toContainText("Workspace-provided");
      await page
        .getByTestId("env-var-row-0")
        .getByRole("textbox", { name: "Key", exact: true })
        .fill("RENAMED_AGENT_SLOT");
      await saveAgentProfile(page, profile.id, mobile);
      stored = await readSlotAgent(setup, profile.id);
      expect(stored.env_vars[0].key).toBe("RENAMED_AGENT_SLOT");
      expect(stored.env_vars[0].workspace_secret_slot_id).toBeTruthy();
      expect(stored.env_vars[0].workspace_secret_slot_id).not.toBe(originalSlot);
      expect(stored.provider_api_key_workspace_slot_id).toBe(providerSlot);
      const patchPattern = `**/api/v1/agent-profiles/${profile.id}`;
      let releaseRequest!: () => void;
      const release = new Promise<void>((resolve) => {
        releaseRequest = resolve;
      });
      let observedRequest!: () => void;
      const observed = new Promise<void>((resolve) => {
        observedRequest = resolve;
      });
      await page.route(patchPattern, async (route) => {
        if (route.request().method() !== "PATCH") {
          await route.continue();
          return;
        }
        observedRequest();
        await release;
        const response = await route.fetch();
        await route.fulfill({ response });
      });
      try {
        await page
          .getByTestId("provider-base-url-input")
          .fill("https://submitted-provider.example.invalid/v1");
        const pendingSave = waitForHttp(
          page,
          "PATCH",
          new RegExp(`/api/v1/agent-profiles/${profile.id}$`),
        );
        await clickOrTap(
          page
            .getByTestId("settings-floating-save")
            .getByRole("button", { name: "Save changes", exact: true }),
          mobile,
        );
        await observed;
        await page
          .getByTestId("provider-base-url-input")
          .fill("https://later-provider.example.invalid/v1");
        releaseRequest();
        expect((await pendingSave).ok()).toBe(true);
      } finally {
        releaseRequest();
        await page.unroute(patchPattern);
      }
      const reassigned = await readSlotAgent(setup, profile.id);
      expect(reassigned.provider_api_key_workspace_slot_id).toBeTruthy();
      expect(reassigned.provider_api_key_workspace_slot_id).not.toBe(providerSlot);
      await expect(page.getByTestId("provider-base-url-input")).toHaveValue(
        "https://later-provider.example.invalid/v1",
      );
      await saveAgentProfile(page, profile.id, mobile);
      const finalProvider = await readSlotAgent(setup, profile.id);
      expect(finalProvider.provider_api_key_workspace_slot_id).toBeTruthy();
      expect(finalProvider.provider_api_key_workspace_slot_id).not.toBe(
        reassigned.provider_api_key_workspace_slot_id,
      );

      await page.reload();
      await expect(
        page.getByTestId("env-var-row-0").getByRole("textbox", { name: "Key", exact: true }),
      ).toHaveValue("RENAMED_AGENT_SLOT");
      await assertNoDocumentHorizontalOverflow(page, "Agent workspace source editor");
      await page.screenshot({
        path: test.info().outputPath("agent-workspace-sources.png"),
        fullPage: true,
      });
    });

    // @covers AC-WORKSPACES-PROFILE-SLOTS-003.2 AC-WORKSPACES-PROFILE-SLOTS-004.1
    test("automation creators explicitly remove a saved personal choice after workspace conversion", async () => {
      const secretResponse = await setup.owner.request.post(`${setup.baseUrl}/api/v1/secrets`, {
        data: {
          name: "Automation creator personal token",
          value: "synthetic-personal-token",
          scope: "global",
        },
      });
      expect(secretResponse.ok(), await secretResponse.text()).toBe(true);
      const personal = (await secretResponse.json()) as { id: string };
      const { profile } = await createSlotAgent(setup, "Automation slot conversion", [
        { key: "AUTOMATION_SLOT", secret_id: personal.id },
      ]);
      const page = await setup.owner.newPage();
      const watcher = watchWs(page);
      if (mobile) await page.setViewportSize({ width: 320, height: 740 });
      await page.goto(`/settings/workspaces/${setup.workspaceId}/automations`);
      const target = await createSlotWorkflow(setup);
      const automation = await authenticatedWS<Automation>(
        page,
        setup.baseUrl,
        "automation.create",
        {
          workspace_id: setup.workspaceId,
          name: "Workspace credential conversion",
          workflow_id: target.workflowId,
          workflow_step_id: target.stepId,
          agent_profile_id: profile.id,
          executor_profile_id: target.executorProfileId,
          task_mode: "automation_run",
          repository_mode: "none",
          repository_ids: [],
          prompt: "/e2e:simple-message",
          continuation_policy: "new_task",
          enabled: false,
          triggers: [],
          retry_policy: { mode: "disabled" },
          personal_credential_bindings: [
            { profile_id: profile.id, key: "AUTOMATION_SLOT", secret_id: personal.id },
          ],
        },
      );
      const converted = await setup.owner.request.patch(
        `${setup.baseUrl}/api/v1/agent-profiles/${profile.id}`,
        {
          headers: { "X-Kandev-Interim-Settings-Interlock": setup.interlock },
          data: { env_vars: [{ key: "AUTOMATION_SLOT", workspace_provided: true }] },
        },
      );
      expect(converted.ok(), await converted.text()).toBe(true);
      const declared = await readSlotAgent(setup, profile.id);
      const slot = (await slots(setup)).find(
        (item) => item.slot_id === declared.env_vars[0].workspace_secret_slot_id,
      )!;
      const sharedResponse = await setup.owner.request.post(`${setup.baseUrl}/api/v1/secrets`, {
        data: {
          name: "Automation workspace credential",
          value: "synthetic-automation-shared",
          owner_kind: "workspace",
          scope: "workspace",
          workspace_id: setup.workspaceId,
          use_policy: "collaborators",
        },
      });
      expect(sharedResponse.ok(), await sharedResponse.text()).toBe(true);
      const shared = (await sharedResponse.json()) as { id: string };
      const binding = await setup.owner.request.patch(
        `${setup.baseUrl}/api/v1/workspaces/${setup.workspaceId}/profile-secret-bindings`,
        {
          data: {
            bindings: [
              {
                slot_id: slot.slot_id,
                profile_kind: "agent",
                profile_id: profile.id,
                secret_id: shared.id,
                expected_revision: slot.revision,
              },
            ],
          },
        },
      );
      expect(binding.ok(), await binding.text()).toBe(true);
      await page.goto(`/settings/workspaces/${setup.workspaceId}/automations/${automation.id}`);
      const field = page.getByTestId("automation-workspace-slot-AUTOMATION_SLOT");
      await expect(field.getByRole("alert")).toContainText("Remove the saved personal choice");
      await expect(page.getByTestId("automation-personal-secret-AUTOMATION_SLOT")).toHaveCount(0);
      await clickOrTap(
        field.getByRole("button", { name: "Remove personal choice", exact: true }),
        mobile,
      );
      const saved = watcher.waitForResponse("automation.update");
      await clickOrTap(
        page
          .getByTestId("settings-floating-save")
          .getByRole("button", { name: "Save changes", exact: true }),
        mobile,
      );
      await saved;
      const current = await authenticatedWS<Automation>(page, setup.baseUrl, "automation.get", {
        id: automation.id,
      });
      expect(
        (current.credential_choices ?? []).filter((choice) => choice.kind === "personal"),
      ).toEqual([]);
      expect(current.enabled).toBe(false);
      await page.reload();
      await expect(page.getByTestId("automation-workspace-slot-AUTOMATION_SLOT")).toContainText(
        "Each workspace selects this credential",
      );
      await expect(
        page.getByRole("button", { name: "Remove personal choice", exact: true }),
      ).toHaveCount(0);
      await assertNoDocumentHorizontalOverflow(page, "automation workspace source");
      await page.screenshot({
        path: test.info().outputPath("automation-workspace-source.png"),
        fullPage: true,
      });
    });
  });
}
