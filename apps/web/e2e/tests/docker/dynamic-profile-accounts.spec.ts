import { execFileSync } from "node:child_process";
import type { Page } from "@playwright/test";
import { expect, test, type DockerSeedData } from "../../fixtures/docker-test-base";
import { E2E_IMAGE_TAG } from "../../fixtures/docker-probe";
import type { ApiClient } from "../../helpers/api-client";
import { watchWs } from "../../helpers/causal-waits";
import { dockerFileContent } from "../../helpers/docker";
import { assertNoDocumentHorizontalOverflow } from "../../helpers/layout-assertions";
import { openTaskSession, waitForLatestSessionDone } from "../../helpers/session";
import { openQuickChatSetup, selectAgentIfNeeded } from "../chat/quick-chat-helpers";
import { KanbanPage } from "../../pages/kanban-page";
import { MobileKanbanPage } from "../../pages/mobile-kanban-page";

const DYNAMIC = "Two accounts";
const FIRST = "First fixture account";
const SECOND = "Second fixture account";
const EMPTY = "Docker without credentials";
const CONFLICT = "Docker bound to first account";

async function seedAccounts(api: ApiClient, seed: DockerSeedData) {
  const { agents } = await api.listAgents();
  const codex = agents.find((agent) => agent.name === "codex-acp")!;
  async function account(name: string, model: string) {
    const secret = await api.createSecret(name, "fixture-" + model);
    const profile = await api.createAgentProfile(codex.id, name, {
      model,
      env_vars: [{ key: "OPENAI_API_KEY", secret_id: secret.id }],
    });
    return { profile, secret };
  }
  const first = await account(FIRST, "mock-fast");
  const second = await account(SECOND, "mock-smart");
  const dynamic = await api.createDynamicAgentProfile(
    DYNAMIC,
    [first, second].map(({ profile }) => ({
      executionProfileId: profile.id,
      enabled: true,
      unclassifiedEnabled: false,
      consecutiveFailureThreshold: 0,
      transientOnExhausted: "skip" as const,
    })),
  );
  const { executors } = await api.listExecutors();
  const docker = executors.find((executor) => executor.type === "local_docker")!;
  for (const name of [EMPTY, CONFLICT]) {
    const config: Record<string, string> = { image_tag: E2E_IMAGE_TAG };
    if (name === CONFLICT)
      config.remote_auth_secrets = JSON.stringify({
        "agent:codex-acp:env:OPENAI_API_KEY": first.secret.id,
      });
    await api.createExecutorProfile(docker.id, {
      name,
      config,
      prepare_script: "",
      cleanup_script: "",
      env_vars: seed.gitConfigEnvVars,
    });
  }
  return dynamic.id;
}

async function checkChoices(page: Page, phone: boolean) {
  await page.setViewportSize(phone ? { width: 390, height: 844 } : { width: 1280, height: 800 });
  if (phone) {
    const board = new MobileKanbanPage(page);
    await board.goto();
    await board.mobileFab.click();
  } else {
    const board = new KanbanPage(page);
    await board.goto();
    await board.createTaskButton.first().click();
  }
  const dialog = page.getByTestId("create-task-dialog");
  if (!phone) {
    await dialog.getByTestId("task-title-input").fill("Docker account fallback");
    await dialog.getByTestId("task-description-input").fill("/e2e:simple-message");
  }
  const option = (name: string) => page.getByRole("listbox").getByRole("option", { name });
  for (const state of ["eligible", "conflict", "restored"]) {
    const conflict = state === "conflict";
    await dialog.getByTestId("executor-profile-selector").click();
    await option(conflict ? CONFLICT : EMPTY).click();
    const selector = dialog.getByTestId("agent-profile-selector");
    if (phone) await selector.click();
    else await selector.press("Enter");
    await expect(option(FIRST)).toBeVisible();
    for (const name of [SECOND, DYNAMIC]) {
      await expect(option(name)).toHaveCount(conflict ? 0 : 1);
    }
    await assertNoDocumentHorizontalOverflow(page);
    const capture = (phone ? "phone" : "desktop") + "-" + state;
    const path = test.info().outputPath(capture + ".png");
    await page.screenshot({ path, animations: "disabled" });
    await test.info().attach(capture, { path, contentType: "image/png" });
    await option(conflict ? FIRST : DYNAMIC).click();
  }
}

async function checkRelatedChoices(
  page: Page,
  taskId: string,
  sessionId: string,
  dynamicId: string,
) {
  const session = await openTaskSession(page, taskId);
  await session.openNewSessionDialog();
  const dialog = session.newSessionDialog();
  await dialog.getByTestId("agent-profile-selector").click();
  const choice = page.getByRole("listbox").getByRole("option", { name: DYNAMIC });
  await expect(choice).toBeEnabled();
  await choice.click();
  await dialog.getByRole("button", { name: "Cancel", exact: true }).click();
  await expect(dialog).toBeHidden();
  await session.sessionTabBySessionId(sessionId).click({ button: "right" });
  await session.handoffSubmenu().hover();
  await expect(session.handoffProfileItem(dynamicId)).toBeEnabled();
  const quick = await openQuickChatSetup(page);
  await selectAgentIfNeeded(quick, page, DYNAMIC);
  await quick.getByTestId("quick-chat-environment").click();
  await expect(page.getByRole("option", { name: CONFLICT })).toBeDisabled();
  await expect(page.getByRole("option", { name: EMPTY })).toBeEnabled();
}

// Compare synthetic account markers inside the container. Never return environment contents.
function usingAccount(id: string, model: string) {
  const check = String.raw`
    found=false
    for p in /proc/[0-9]*; do
      grep -qa '[m]ock-agent' "$p/cmdline" 2>/dev/null || continue
      tr '\0' '\n' < "$p/environ" | grep -qx "OPENAI_API_KEY=fixture-$1" || exit 0
      found=true
    done
    echo "$found"`;
  return (
    execFileSync("docker", ["exec", id, "sh", "-c", check, "check", model], {
      encoding: "utf8",
    }).trim() === "true"
  );
}

// @covers AC-AGENTS-REMOTE-AUTH-ADMISSION-002.1
// @covers AC-AGENTS-REMOTE-AUTH-ADMISSION-002.2
// @covers AC-AGENTS-REMOTE-AUTH-ADMISSION-002.3
test("selects compatible accounts and switches within the same container", async ({
  testPage: page,
  apiClient: api,
  backend,
  seedData,
}) => {
  test.setTimeout(240_000);
  const release = await backend.useEnv({
    KANDEV_FEATURES_OFFICE: "false",
    KANDEV_FEATURES_DYNAMIC_AGENT_ROUTING: "true",
    KANDEV_MOCK_PROVIDERS: "codex-acp",
  });
  try {
    const dynamicId = await seedAccounts(api, seedData);
    page.setDefaultTimeout(20_000);
    const ws = watchWs(page);
    await checkChoices(page, true);
    await checkChoices(page, false);
    const dialog = page.getByTestId("create-task-dialog");
    await expect(dialog.getByTestId("submit-start-agent")).toBeEnabled();
    const created = page.waitForResponse(
      (response) =>
        response.request().method() === "POST" && response.url().endsWith("/api/v1/tasks"),
    );
    await dialog.getByTestId("submit-start-agent").click();
    const { id } = (await (await created).json()) as { id: string };
    await waitForLatestSessionDone(api, id, 1, "first account ready");
    const container = (await api.getTaskEnvironment(id))!.container_id!;
    expect(usingAccount(container, "mock-fast")).toBe(true);
    execFileSync("docker", ["exec", container, "sh", "-c", "echo open > /workspace/OPEN"]);
    const session = await openTaskSession(page, id);
    const admitted = ws.waitForResponse("message.add");
    await session.sendMessageViaButton("/e2e:dynamic-fallback-delivery");
    await admitted;
    await expect.poll(() => usingAccount(container, "mock-smart"), { timeout: 90_000 }).toBe(true);
    await waitForLatestSessionDone(api, id, 1, "second account ready");
    expect((await api.getTaskEnvironment(id))?.container_id).toBe(container);
    expect(dockerFileContent(container, "/workspace/OPEN")).toBe("open\n");
    await page.reload();
    await expect(
      page.getByText("Dynamic fallback successor response.", { exact: true }),
    ).toHaveCount(1);
    const { sessions } = await api.listTaskSessions(id);
    await checkRelatedChoices(page, id, sessions[0].id, dynamicId);
  } finally {
    await release();
  }
});
