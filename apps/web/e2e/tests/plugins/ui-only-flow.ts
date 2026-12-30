import { execFileSync } from "node:child_process";
import { createHash } from "node:crypto";
import { readFileSync, mkdirSync, writeFileSync, rmSync } from "node:fs";
import path from "node:path";
import {
  expect,
  type Page,
  type TestInfo,
  type BrowserContext,
  type WebSocketRoute,
} from "@playwright/test";
import { type BackendContext } from "../../fixtures/backend";
import { test } from "../../fixtures/test-base";
import { login, setupAdmin } from "../../helpers/auth";

const legacy = "kandev-plugin-changes-by-concern";
const hashes = [
  "a3ba1ea4e459701041fbbc12df11e2c0672d6e6e3f7adffa21f307385db1633d",
  "1a5a157cfeecd71c348098d8cd8ab44082468d95fd7e143c149af7d8de4f2afe",
];
const root = process.env.KANDEV_UI_ONLY_FIXTURES;
const sha = (data: Buffer | string) => createHash("sha256").update(data).digest("hex");
function archive(
  info: TestInfo,
  version: string,
  { broken = false, id = "outline", longFilename = false } = {},
) {
  const name = id === "outline" ? version : id + "-" + version;
  const dir = info.outputPath(name);
  mkdirSync(path.join(dir, "ui"), { recursive: true });
  const files = {
    "manifest.yaml": `package_kind: ui-only
api_version: 2
id: ${id}
version: ${version}
display_name: Outline
min_kandev_version: 9.0.0
ui:
  bundle: /ui/index.js
`,
    "ui/index.js": `const state = document.documentElement.dataset;
const paused = state.suspendModule === "${id}";
const attempt = paused ? Number(state.moduleAttempts ?? 0) + 1 : 0;
if (paused) {
  state.moduleAttempts = String(attempt);
  await new Promise(resolve => document.addEventListener("release-module-" + attempt, resolve, {once:true}));
}
window.registerKandevPlugin("${id}", {
  initialize(registry) {
    ${broken ? 'throw new Error("broken fixture");' : ""}
    registry.registerNavItem({id:"${id}-nav",label:"${id} ${version}",path:"/${id}"});
    state["${id}"] = "${version}";
    if (paused) state.modulePublished = String(attempt);
  },
  destroy() { if (state["${id}"] === "${version}") delete state["${id}"]; }
}, import.meta.url);
if (paused) state.moduleSettled = String(attempt);`,
  };
  for (const [name, bytes] of Object.entries(files)) writeFileSync(path.join(dir, name), bytes);
  writeFileSync(
    path.join(dir, "checksums.txt"),
    Object.entries(files)
      .map(([name, data]) => sha(data) + "  " + name + "\n")
      .join(""),
  );
  const filename = longFilename ? `${name}-${"a".repeat(120)}` : name;
  const output = info.outputPath(filename + ".tar.gz");
  execFileSync(
    "tar",
    [
      "--format=ustar",
      "--blocking-factor=1",
      "--mtime=@0",
      "--owner=0",
      "--group=0",
      "-czf",
      output,
      ...Object.keys(files),
      "checksums.txt",
    ],
    { cwd: dir },
  );
  return output;
}
async function upload(page: Page, file: string) {
  await page.getByTestId("install-plugin-trigger").click();
  await page.getByTestId("install-plugin-tab-upload").click();
  await page.getByTestId("install-plugin-file-input").setInputFiles(file);
  const submit = page.getByTestId("install-plugin-upload-submit");
  await expect(submit).toBeEnabled();
  await expect(submit).toBeInViewport({ ratio: 1 });
  await submit.click();
  await expect(page.getByTestId("install-plugin-dialog")).toBeHidden({ timeout: 30000 });
}
function button(page: Page, name: string) {
  return page.getByRole("button", { name, exact: true });
}
async function review(page: Page, label = "Review version", id = "outline") {
  await page.getByTestId(`ui-only-${id}`).getByRole("button", { name: label, exact: true }).click();
  await button(page, "Trust and try").click();
}
async function open(page: Page, backend: BackendContext) {
  await page.addInitScript((port) => {
    window.__KANDEV_API_PORT = String(port);
    localStorage.setItem("kandev.onboarding.completed", "true");
  }, backend.port);
  await page.goto(backend.frontendUrl + "/settings/plugins");
}
async function capture(page: Page, info: TestInfo, name: string) {
  expect(await page.evaluate(() => document.documentElement.scrollWidth <= innerWidth)).toBe(true);
  await page.screenshot({ animations: "disabled", path: info.outputPath(name + ".png") });
}
async function binary(page: Page, backend: BackendContext, n: number) {
  const file = path.join(root!, legacy + "-0.1." + n + ".tar.gz");
  expect(sha(readFileSync(file))).toBe(hashes[n]);
  const res = await page.request.post(backend.baseUrl + "/api/plugins/install", {
    multipart: {
      package: {
        name: path.basename(file),
        mimeType: "application/gzip",
        buffer: readFileSync(file),
      },
    },
  });
  expect(res.status(), await res.text()).toBe(201);
  const { plugin } = await res.json();
  expect(plugin.status).toBe("active");
  return plugin.installation_id;
}
async function setupAccess(
  admin: BrowserContext,
  alice: BrowserContext,
  bob: BrowserContext,
  eve: BrowserContext,
  base: string,
) {
  const users = base + "/api/v1/users";
  for (const [name, context] of [
    ["Bob", bob],
    ["Eve", eve],
  ] as const) {
    const cred = { email: name.toLowerCase() + "@demo.dev", password: "memberpass123" };
    const created = await admin.request.post(users, {
      data: { ...cred, display_name: name, role: "member" },
    });
    expect(created.status()).toBe(201);
    await login(context, base, cred);
  }
  const directory = (await (await admin.request.get(users + "/directory")).json()).users as {
    id: string;
    display_name: string;
  }[];
  const memberID = (name: string) => directory.find((row) => row.display_name === name)!.id;
  const spaces = base + "/api/v1/workspaces";
  const create = async (name: string) => {
    const response = await admin.request.post(spaces, { data: { name } });
    expect(response.ok(), await response.text()).toBe(true);
    return spaces + "/" + (await response.json()).id;
  };
  const shared = await create("Shared outline");
  const privateSpace = await create("Only Alice");
  for (const [url, name] of [
    [shared, "Alice"],
    [shared, "Bob"],
    [privateSpace, "Alice"],
  ]) {
    const added = await admin.request.put(url + "/members/" + memberID(name), {
      data: { role: "viewer" },
    });
    expect(added.ok(), await added.text()).toBeTruthy();
  }
  const settings = base + "/api/v1/user/settings";
  for (const [context, chat_submit_key] of [
    [alice, "cmd_enter"],
    [bob, "enter"],
  ] as const) {
    const res = await context.request.patch(settings, { data: { chat_submit_key } });
    expect(res.ok(), await res.text()).toBeTruthy();
  }
  const denied = await eve.request.get(shared);
  expect(denied.status()).toBe(404);
  expect(await denied.text()).not.toContain("Shared outline");
  expect((await bob.request.get(privateSpace)).status()).toBe(404);
  return { shared, settings, aliceID: memberID("Alice") };
}
async function checkRevocation(
  first: Page,
  alice: BrowserContext,
  bob: BrowserContext,
  admin: BrowserContext,
  access: Awaited<ReturnType<typeof setupAccess>>,
) {
  const { shared, settings, aliceID } = access;
  const changed = await admin.request.patch(shared, { data: { name: "Reviewed outline" } });
  expect(changed.ok(), await changed.text()).toBeTruthy();
  for (const context of [alice, bob]) {
    const res = await context.request.get(shared);
    expect((await res.json()).name).toBe("Reviewed outline");
  }
  let arrived!: () => void, release!: () => void;
  const pending = new Promise<void>((resolve) => {
    arrived = resolve;
  });
  const gate = new Promise<void>((resolve) => {
    release = resolve;
  });
  await first.route(
    shared,
    async (route) => {
      arrived();
      await gate;
      await route.continue();
    },
    { times: 1 },
  );
  const delayed = first.evaluate(async (url) => {
    const response = await fetch(url, { credentials: "include" });
    return { status: response.status, body: await response.text() };
  }, shared);
  await pending;
  const removed = await admin.request.delete(shared + "/members/" + aliceID);
  release();
  expect(removed.ok(), await removed.text()).toBeTruthy();
  const result = await delayed;
  expect(result.status).toBe(404);
  expect(result.body).not.toContain("Reviewed outline");
  const denied = await alice.request.get(shared);
  expect(denied.status()).toBe(404);
  expect(await denied.text()).not.toContain("Reviewed outline");
  expect((await (await bob.request.get(shared)).json()).name).toBe("Reviewed outline");
  for (const [context, choice] of [
    [alice, "cmd_enter"],
    [bob, "enter"],
  ] as const) {
    const res = await context.request.get(settings);
    expect((await res.json()).settings.chat_submit_key).toBe(choice);
  }
}
async function releaseModule(page: Page, attempt: number) {
  await page.evaluate((n) => document.dispatchEvent(new Event("release-module-" + n)), attempt);
}

async function cancelAndRetryImport(page: Page, info: TestInfo) {
  const html = page.locator("html");
  const row = page.getByTestId("ui-only-outline");
  await page.evaluate(() => (document.documentElement.dataset.suspendModule = "outline"));
  await review(page);
  await expect(html).toHaveAttribute("data-module-attempts", "1");
  await capture(page, info, "loading");
  await row.getByRole("button", { name: "Cancel", exact: true }).click();
  await expect(row.getByRole("button", { name: "Review version" })).toBeVisible();
  await review(page);
  await expect(html).toHaveAttribute("data-module-attempts", "2");
  await releaseModule(page, 1);
  await expect(html).toHaveAttribute("data-module-settled", "1");
  await upload(page, archive(info, "1.0.0", { id: "aside" }));
  await review(page, "Review version", "aside");
  await expect(html).toHaveAttribute("data-aside", "1.0.0");
  await expect(html).not.toHaveAttribute("data-outline", "1.0.0");
  await page.evaluate(() => delete document.documentElement.dataset.suspendModule);
  await releaseModule(page, 2);
  await expect(html).toHaveAttribute("data-module-published", "2");
  await expect(row).toContainText("Loaded in this tab");
  await page.getByTestId("ui-only-aside").getByRole("button", { name: "Uninstall" }).click();
  await page.getByRole("dialog").getByRole("button", { name: "Uninstall" }).click();
  await expect(page.getByTestId("ui-only-aside")).toHaveCount(0);
}

async function competingPromotion(page: Page, other: Page, info: TestInfo) {
  const html = page.locator("html");
  await upload(page, archive(info, "3.0.0"));
  await page.evaluate(() => (document.documentElement.dataset.suspendModule = "outline"));
  await review(page);
  await expect(html).toHaveAttribute("data-module-attempts", "3");
  await page.evaluate(() => delete document.documentElement.dataset.suspendModule);
  let releaseAdmin!: () => void;
  const gate = new Promise<void>((resolve) => (releaseAdmin = resolve));
  let held = 0;
  const hold = async (route: import("@playwright/test").Route) => {
    held++;
    await gate;
    await route.continue().catch((error: unknown) => {
      if (!(error instanceof Error) || !error.message.includes("Route is already handled"))
        throw error;
    });
  };
  await page.route("**/ui-only/v1/admin", hold);
  try {
    await review(other);
    await expect(html).toHaveAttribute("data-outline", "3.0.0");
    expect(held).toBeGreaterThan(0);
    await releaseModule(page, 3);
    await expect(html).toHaveAttribute("data-module-settled", "3");
    await expect(html).toHaveAttribute("data-module-published", "2");
  } finally {
    releaseAdmin();
    await page.unroute("**/ui-only/v1/admin", hold);
  }
}

async function reconnectControl(page: Page) {
  let allow = true;
  let current: WebSocketRoute | undefined;
  await page.routeWebSocket(/\/ws(?:\?.*)?$/, (socket) => {
    if (!allow) {
      void socket.close({ code: 1012 });
      return;
    }
    current = socket;
    socket.connectToServer();
  });
  return {
    async disconnect() {
      allow = false;
      if (!current) throw new Error("Missing session socket");
      await current.close({ code: 1012 });
    },
    reconnect() {
      allow = true;
    },
  };
}

export function uiOnlyFlow(width: number, height: number) {
  test.describe("UI-only " + width, () => {
    test.skip(
      !root || !process.env.KANDEV_E2E_BIN,
      "Requires the injected UI-only test host and pinned legacy archives",
    );
    test.use({ viewport: { width, height }, hasTouch: width < 1000 });
    test("installed", async ({ page, backend, apiClient, seedData }, info) => {
      const task = await apiClient.createTask(seedData.workspaceId, "UI trial continuity", {
        workflow_id: seedData.workflowId,
        workflow_step_id: seedData.startStepId,
        repository_ids: [seedData.repositoryId],
        start_agent: false,
      });
      const { session_id } = await apiClient.seedTaskSession(task.id, {
        state: "WAITING_FOR_INPUT",
        agentProfileId: seedData.agentProfileId,
        repositoryId: seedData.repositoryId,
      });
      const sessions = async () =>
        (await apiClient.listTaskSessions(task.id)).sessions.map((s) => [
          s.id,
          s.task_id,
          s.agent_execution_id,
        ]);
      const initial = await sessions();
      expect(initial.some(([id]) => id === session_id)).toBe(true);
      test.setTimeout(180000);
      await open(page, backend);
      const iid = await binary(page, backend, 0);
      const file = archive(info, "1.0.0");
      await upload(page, file);
      const row = page.getByTestId("ui-only-outline");
      await expect(row).toContainText("Pending review");
      await button(page, "Review version").click();
      await expect(page.getByRole("dialog")).toContainText(sha(readFileSync(file)));
      await capture(page, info, "review");
      await page.keyboard.press("Escape");
      await expect(button(page, "Review version")).toBeFocused();
      await expect(page.locator("html")).not.toHaveAttribute("data-outline", "1.0.0");
      await cancelAndRetryImport(page, info);
      const other = await page.context().newPage();
      await open(other, backend);
      await expect(other.locator("html")).toHaveAttribute("data-outline", "1.0.0");
      await upload(page, archive(info, "2.0.0", { broken: true }));
      await review(page);
      await expect(row).toContainText("could not load");
      await expect(page.locator("html")).toHaveAttribute("data-outline", "1.0.0");
      await capture(page, info, "failure");
      await button(page, "Discard update").click();
      await expect(row).not.toContainText("Pending review");
      await competingPromotion(page, other, info);
      expect(await binary(page, backend, 1)).toBe(iid);
      expect(await sessions()).toEqual(initial);
      await backend.restart();
      await page.reload();
      await expect(row).toContainText("Loaded in this tab");
      await review(page, "Review rollback");
      await expect(row).toContainText("Active version 1.0.0");
      await capture(page, info, "restored");
      await row.getByRole("button", { name: "Disable", exact: true }).click();
      await expect(row).toContainText("Disabled version");
      await capture(page, info, "disabled");
      await review(page);
      await expect(row).toContainText("Loaded in this tab");
      const marker = path.join(backend.tmpDir, ".kandev/plugins/.ui-only/DISABLED");
      writeFileSync(marker, "");
      try {
        await backend.restart();
        await page.reload();
        await expect(page.getByText("Startup recovery is blocking browser plugins.")).toBeVisible();
        await expect(page.locator("html")).not.toHaveAttribute("data-outline", "1.0.0");
        await row.getByRole("button", { name: "Uninstall" }).click();
        await page.getByRole("dialog").getByRole("button", { name: "Uninstall" }).click();
        await expect(row).toHaveCount(0);
      } finally {
        rmSync(marker, { force: true });
      }
      const url = backend.baseUrl + "/api/plugins/" + legacy;
      for (const action of ["disable", "enable"])
        expect((await page.request.post(url + "/" + action)).ok()).toBeTruthy();
      expect((await page.request.delete(url)).ok()).toBeTruthy();
      await backend.restart();
      expect((await apiClient.getTask(task.id)).id).toBe(task.id);
      expect(await sessions()).toEqual(initial);
    });
    test("identities", async ({ browser, backend }, info) => {
      test.setTimeout(180000);
      await backend.restart({
        KANDEV_FEATURES_AUTH: "true",
        KANDEV_DATABASE_PATH: path.join(backend.tmpDir, "ui-auth-" + width + ".db"),
      });
      const admin = await browser.newContext({ viewport: { width, height } });
      const member = await browser.newContext({ viewport: { width, height } });
      const bob = await browser.newContext({
        viewport: width === 360 ? { width: 1440, height: 900 } : { width: 360, height: 800 },
      });
      const eve = await browser.newContext();
      const credentials = { email: "operator@demo.dev", password: "adminpass123" };
      const alice = { email: "alice@demo.dev", password: "memberpass123" };
      try {
        await setupAdmin(admin, backend.baseUrl, credentials);
        await login(admin, backend.baseUrl, credentials);
        const created = await admin.request.post(backend.baseUrl + "/api/v1/users", {
          data: { ...alice, display_name: "Alice", role: "member" },
        });
        expect(created.status()).toBe(201);
        await login(member, backend.baseUrl, alice);
        const access = await setupAccess(admin, member, bob, eve, backend.baseUrl);
        const page = await admin.newPage();
        await open(page, backend);
        await upload(page, archive(info, "1.0.0", { longFilename: true }));
        const api = backend.baseUrl + "/api/plugins";
        expect((await member.request.get(api + "/ui-only/v1/admin")).status()).toBe(403);
        expect(
          (await member.request.post(api + "/outline/ui-only/trial", { data: {} })).status(),
        ).toBe(403);
        await review(page);
        await expect(page.getByTestId("ui-only-outline")).toContainText("Loaded in this tab");
        const first = await member.newPage(),
          second = await member.newPage();
        await second.route("**/outline/ui-only/active/**", (route) => route.abort());
        const socket = await reconnectControl(first);
        await open(first, backend);
        await open(second, backend);
        await expect(first.locator("html")).toHaveAttribute("data-outline", "1.0.0");
        await expect(second.getByTestId("ui-only-outline")).toHaveCount(0);
        await expect(second.locator("html")).not.toHaveAttribute("data-outline", "1.0.0");
        await capture(second, info, "fallback");
        const bobPage = await bob.newPage();
        await open(bobPage, backend);
        await expect(bobPage.locator("html")).toHaveAttribute("data-outline", "1.0.0");
        await first.evaluate(() => (document.documentElement.dataset.reconnectMark = "same"));
        await socket.disconnect();
        await expect(first.locator("html")).not.toHaveAttribute("data-outline", "1.0.0");
        await upload(page, archive(info, "2.0.0"));
        await review(page);
        await expect(bobPage.locator("html")).toHaveAttribute("data-outline", "2.0.0");
        socket.reconnect();
        await expect(first.locator("html")).toHaveAttribute("data-outline", "2.0.0", {
          timeout: 45000,
        });
        await expect(first.locator("html")).toHaveAttribute("data-reconnect-mark", "same");
        await checkRevocation(first, member, bob, admin, access);
        await member.clearCookies();
        await login(member, backend.baseUrl, { email: "bob@demo.dev", password: "memberpass123" });
        await first.reload();
        await expect(first.locator("html")).toHaveAttribute("data-outline", "2.0.0");
        expect(
          (await (await member.request.get(access.settings)).json()).settings.chat_submit_key,
        ).toBe("enter");

        await page.getByTestId("ui-only-outline").getByRole("button", { name: "Disable" }).click();
        await expect(first.locator("html")).not.toHaveAttribute("data-outline", "2.0.0");
        await capture(first, info, "revoked");
        await page
          .getByTestId("ui-only-outline")
          .getByRole("button", { name: "Uninstall" })
          .click();
        await page.getByRole("dialog").getByRole("button", { name: "Uninstall" }).click();
        await expect(page.getByTestId("ui-only-outline")).toHaveCount(0);
      } finally {
        await bob.close();
        await eve.close();
        await admin.close();
        await member.close();
        await backend.restart();
      }
    });
  });
}
