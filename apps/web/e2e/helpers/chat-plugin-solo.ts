import crypto from "node:crypto";
import fs from "node:fs";
import path from "node:path";
import {
  expect,
  type BrowserContext,
  type Locator,
  type Page,
  type TestInfo,
} from "@playwright/test";
import type { BackendContext } from "../fixtures/backend";
import type { ChatCardState } from "../../lib/plugins/chat-card-types";
import { login, setupAdmin } from "./auth";
import { dwell } from "./causal-waits";

export type SoloCredentials = { email: string; password: string; displayName: string };
export type SoloChat = {
  workspaceId: string;
  profileId: string;
  taskId: string;
  sessionId: string;
  draftId: string;
  source: string;
  draftRevision: number;
};

const SETTLED = new Set(["IDLE", "WAITING_FOR_INPUT", "COMPLETED", "FAILED", "CANCELLED"]);

const FAKE_COMPILER_VERSION = "7.1.2";
const FAKE_COMPILER_MARKER = "# kandev-e2e-fake-compiler";
const COMPILER_FIXTURES = path.resolve(__dirname, "../fixtures/chat-plugin-compiler");

function platformArch(): string {
  if (process.arch === "x64") return "x64";
  if (process.arch === "arm64") return "arm64";
  return process.arch;
}

function npmPlatform(): string {
  const os = process.platform === "win32" ? "win32" : process.platform;
  return `${os}-${platformArch()}`;
}

function compilerRoot(backend: BackendContext): string {
  return path.join(backend.tmpDir, ".kandev", "plugins", ".compiler");
}

function fakeCompilerScript(): string {
  const starter = fs.readFileSync(path.join(COMPILER_FIXTURES, "starter-view.js"), "utf8");
  const board = fs.readFileSync(path.join(COMPILER_FIXTURES, "tasks-board-view.js"), "utf8");
  const tasksStarter = fs.readFileSync(
    path.join(COMPILER_FIXTURES, "tasks-starter-view.js"),
    "utf8",
  );
  const pageText = fs.readFileSync(path.join(COMPILER_FIXTURES, "page-text-view.js"), "utf8");
  const crash = fs.readFileSync(path.join(COMPILER_FIXTURES, "render-crash-view.js"), "utf8");
  const cardKitBoard = fs.readFileSync(
    path.join(COMPILER_FIXTURES, "card-kit-board-view.js"),
    "utf8",
  );
  const cardKitTodo = fs.readFileSync(
    path.join(COMPILER_FIXTURES, "card-kit-todo-view.js"),
    "utf8",
  );
  const cardKitNotes = fs.readFileSync(
    path.join(COMPILER_FIXTURES, "card-kit-notes-view.js"),
    "utf8",
  );
  const cardKitStandup = fs.readFileSync(
    path.join(COMPILER_FIXTURES, "card-kit-standup-view.js"),
    "utf8",
  );
  const cardKitSummary = fs.readFileSync(
    path.join(COMPILER_FIXTURES, "card-kit-summary-view.js"),
    "utf8",
  );
  const write = (fixture: string) =>
    [
      "    /bin/mkdir -p out",
      '    while IFS= read -r jsline || [ -n "$jsline" ]; do',
      "      printf '%s\\n' \"$jsline\"",
      "    done > out/view.js <<'__KANDEV_E2E_JS__'",
      fixture.replace(/\n$/, ""),
      "__KANDEV_E2E_JS__",
    ].join("\n");
  return [
    "#!/bin/sh",
    FAKE_COMPILER_MARKER,
    'src=""',
    'while IFS= read -r line || [ -n "$line" ]; do',
    '  src="$src',
    '$line"',
    "done < view.tsx",
    'case "$src" in',
    "  *'variant=\"loud\"'*)",
    "    printf '%s\\n' 'view.tsx(8,20): error TS2322: Type loud is not assignable to type BadgeVariant.' >&2",
    "    exit 1",
    "    ;;",
    "  *boom.call*)",
    write(crash),
    "    exit 0",
    "    ;;",
    "  *E2E_PAGE_TEXT*)",
    write(pageText),
    "    exit 0",
    "    ;;",
    "  *todo.items*)",
    write(cardKitTodo),
    "    exit 0",
    "    ;;",
    "  *notes.text*)",
    write(cardKitNotes),
    "    exit 0",
    "    ;;",
    "  *standup.whatDid*)",
    write(cardKitStandup),
    "    exit 0",
    "    ;;",
    "  *'New task'*)",
    write(cardKitBoard),
    "    exit 0",
    "    ;;",
    "  *'Total tasks'*)",
    write(cardKitSummary),
    "    exit 0",
    "    ;;",
    "  *'<Columns>'*)",
    write(board),
    "    exit 0",
    "    ;;",
    "  *'<TaskList>'*)",
    write(tasksStarter),
    "    exit 0",
    "    ;;",
    "esac",
    write(starter),
    "exit 0",
    "",
  ].join("\n");
}

/** Seeds the compiler location with a deterministic fake so checks never use the network. */
export function installFakeCompiler(backend: BackendContext): void {
  if (process.env.KANDEV_E2E_REAL_TSC === "1") return;
  const platform = npmPlatform();
  const libDir = path.join(
    compilerRoot(backend),
    `typescript-${FAKE_COMPILER_VERSION}-${platform}`,
    "lib",
  );
  fs.mkdirSync(libDir, { recursive: true, mode: 0o700 });
  const binary = path.join(libDir, process.platform === "win32" ? "tsc.exe" : "tsc");
  fs.writeFileSync(binary, fakeCompilerScript(), { mode: 0o700 });
  fs.chmodSync(binary, 0o700);
}

/** Proves the seeded fake compiler was reused and nothing was downloaded. */
export function assertSeededFakeCompilerOnly(backend: BackendContext): void {
  if (process.env.KANDEV_E2E_REAL_TSC === "1") return;
  const root = compilerRoot(backend);
  const expected = `typescript-${FAKE_COMPILER_VERSION}-${npmPlatform()}`;
  expect(fs.readdirSync(root)).toEqual([expected]);
  const binary = path.join(root, expected, "lib", process.platform === "win32" ? "tsc.exe" : "tsc");
  expect(fs.lstatSync(binary).isFile()).toBe(true);
  expect(fs.lstatSync(binary).mode & 0o777).toBe(0o700);
  expect(fs.readFileSync(binary, "utf8")).toContain(FAKE_COMPILER_MARKER);
}

export async function setupSoloAdmin(
  context: BrowserContext,
  backend: BackendContext,
  credentials: SoloCredentials,
): Promise<void> {
  await setupAdmin(context, backend.baseUrl, credentials);
  await login(context, backend.baseUrl, credentials);
}

export async function createSoloWorkspace(
  context: BrowserContext,
  backend: BackendContext,
  name: string,
): Promise<{ workspaceId: string; profileId: string }> {
  const created = await context.request.post(`${backend.baseUrl}/api/v1/workspaces`, {
    data: { name },
  });
  expect(created.ok(), await created.text()).toBeTruthy();
  const workspace = (await created.json()) as { id: string; updated_at?: string };
  let updatedAt = workspace.updated_at;
  if (!updatedAt) {
    const list = await context.request.get(`${backend.baseUrl}/api/v1/workspaces`);
    const body = (await list.json()) as { workspaces: Array<{ id: string; updated_at: string }> };
    updatedAt = body.workspaces.find((item) => item.id === workspace.id)?.updated_at;
  }
  const patched = await context.request.patch(
    `${backend.baseUrl}/api/v1/workspaces/${workspace.id}`,
    {
      data: {
        expected_updated_at: updatedAt,
        app_preferences: { enabled: { kanban: false } },
      },
    },
  );
  expect(patched.ok(), await patched.text()).toBeTruthy();
  const agents = await context.request.get(`${backend.baseUrl}/api/v1/agents`);
  const body = (await agents.json()) as {
    agents: Array<{
      name: string;
      profiles: Array<{ id: string; enabled: boolean }>;
    }>;
  };
  const mock = body.agents.find((agent) => agent.name === "mock-agent");
  const profile = mock?.profiles.find((candidate) => candidate.enabled);
  expect(profile?.id, "mock agent profile must be enabled").toBeTruthy();
  return { workspaceId: workspace.id, profileId: profile!.id };
}

export async function listSessionMessages(
  context: BrowserContext,
  backend: BackendContext,
  sessionId: string,
): Promise<Array<Record<string, unknown>>> {
  const response = await context.request.get(
    `${backend.baseUrl}/api/v1/task-sessions/${sessionId}/messages?limit=100&sort=asc`,
  );
  expect(response.ok(), await response.text()).toBeTruthy();
  return ((await response.json()) as { messages?: Array<Record<string, unknown>> }).messages ?? [];
}

async function sessionSettled(
  context: BrowserContext,
  backend: BackendContext,
  sessionId: string,
): Promise<boolean> {
  const response = await context.request.get(
    `${backend.baseUrl}/api/v1/task-sessions/${sessionId}`,
  );
  if (!response.ok()) return false;
  const body = (await response.json()) as { session?: { state?: string } };
  return Boolean(body.session?.state && SETTLED.has(body.session.state));
}

function parseToolResult(call: Record<string, unknown>): unknown {
  const metadata = call.metadata as Record<string, unknown> | undefined;
  const normalized = metadata?.normalized as Record<string, unknown> | undefined;
  const generic = normalized?.generic as Record<string, unknown> | undefined;
  const output = generic?.output as Record<string, unknown> | undefined;
  const raw = output?.result;
  if (typeof raw === "string") {
    try {
      return JSON.parse(raw) as unknown;
    } catch {
      return raw;
    }
  }
  return raw;
}

async function waitForToolResult(
  context: BrowserContext,
  backend: BackendContext,
  sessionId: string,
  title: string,
  fromIndex: number,
): Promise<unknown> {
  let parsed: unknown;
  await expect
    .poll(
      async () => {
        const fresh = (await listSessionMessages(context, backend, sessionId)).slice(fromIndex);
        const call = fresh.find((message) => {
          const metadata = message.metadata as Record<string, unknown> | undefined;
          return (
            message.type === "tool_call" &&
            metadata?.title === title &&
            metadata?.status === "complete"
          );
        });
        if (!call || !(await sessionSettled(context, backend, sessionId))) return false;
        parsed = parseToolResult(call);
        return true;
      },
      { timeout: 60_000, message: `waiting for ${title} tool result` },
    )
    .toBe(true);
  return parsed;
}

export async function createSoloChat(
  context: BrowserContext,
  backend: BackendContext,
  workspaceId: string,
  profileId: string,
  options: {
    recipe?: "status" | "tasks" | "board" | "todo" | "notes" | "summary";
    title?: string;
  } = {},
): Promise<SoloChat> {
  installFakeCompiler(backend);
  const created = await context.request.post(
    `${backend.baseUrl}/api/v1/workspaces/${workspaceId}/quick-chat`,
    {
      data: {
        creation_id: crypto.randomUUID(),
        agent_profile_id: profileId,
        title: "Solo chat",
        prompt: `e2e:mcp:kandev:create_home_card_kandev(${JSON.stringify({
          requestId: `e2e-create-${crypto.randomUUID()}`,
          title: options.title ?? "My agent",
          recipe: options.recipe ?? "status",
        })})`,
      },
    },
  );
  expect(created.ok(), await created.text()).toBeTruthy();
  const chat = (await created.json()) as { task_id: string; session_id: string };
  const createResult = (await waitForToolResult(
    context,
    backend,
    chat.session_id,
    "create_home_card_kandev",
    0,
  )) as { id: string; source: string; revision: number };
  return {
    workspaceId,
    profileId,
    taskId: chat.task_id,
    sessionId: chat.session_id,
    draftId: createResult.id,
    source: createResult.source,
    draftRevision: createResult.revision,
  };
}

async function wsSend(page: Page, action: string, payload: unknown): Promise<void> {
  await page.evaluate(
    ({ action, payload }) =>
      new Promise<void>((resolve, reject) => {
        const ws = new WebSocket(`ws://${location.host}/ws`);
        const id = `solo-${Date.now()}-${Math.random()}`;
        const timer = setTimeout(() => {
          ws.close();
          reject(new Error("ws timeout"));
        }, 30_000);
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
          const msg = JSON.parse(String(event.data)) as {
            id?: string;
            type?: string;
            payload?: { message?: string };
            action?: string;
          };
          if (msg.id !== id) return;
          clearTimeout(timer);
          ws.close();
          if (msg.type === "error") reject(new Error(msg.payload?.message ?? msg.action ?? action));
          else resolve();
        });
        ws.addEventListener("error", () => reject(new Error("ws error")));
      }),
    { action, payload },
  );
}

export async function sendAgentCommand(
  page: Page,
  backend: BackendContext,
  chat: SoloChat,
  toolName: string,
  args: Record<string, unknown>,
): Promise<unknown> {
  const context = page.context();
  const before = (await listSessionMessages(context, backend, chat.sessionId)).length;
  await wsSend(page, "message.add", {
    task_id: chat.taskId,
    session_id: chat.sessionId,
    content: `e2e:mcp:kandev:${toolName}(${JSON.stringify(args)})`,
  });
  return waitForToolResult(context, backend, chat.sessionId, toolName, before);
}

export async function getCardState(
  context: BrowserContext,
  backend: BackendContext,
  workspaceId: string,
): Promise<ChatCardState> {
  const response = await context.request.get(
    `${backend.baseUrl}/api/plugins/chat-card/v1/state?workspace_id=${encodeURIComponent(workspaceId)}`,
  );
  expect(response.ok(), await response.text()).toBeTruthy();
  return ((await response.json()) as { value: ChatCardState }).value;
}

function cardEntry(state: ChatCardState, id: string) {
  return state.cards?.find((card) => card.id === id) ?? state;
}

export async function cardPost(
  context: BrowserContext,
  backend: BackendContext,
  path: string,
  data: unknown,
): Promise<{ ok: boolean; status: number; body: string }> {
  const app = await context.request.get(
    `${backend.baseUrl}/api/v1/app-state?path=%2Fsettings%2Fagents`,
  );
  const token = ((await app.json()) as { interimSettingsInterlockToken?: string })
    .interimSettingsInterlockToken;
  const response = await context.request.post(
    `${backend.baseUrl}/api/plugins/chat-card/v1/${path}`,
    {
      data,
      headers: {
        "Content-Type": "application/json",
        ...(token ? { "X-Kandev-Interim-Settings-Interlock": token } : {}),
      },
    },
  );
  return { ok: response.ok(), status: response.status(), body: await response.text() };
}

export async function waitForCard(
  context: BrowserContext,
  backend: BackendContext,
  workspaceId: string,
  predicate: (state: ChatCardState) => boolean,
  message: string,
): Promise<ChatCardState> {
  let latest: ChatCardState | undefined;
  await expect
    .poll(
      async () => {
        latest = await getCardState(context, backend, workspaceId);
        return predicate(latest);
      },
      { timeout: 30_000, message },
    )
    .toBe(true);
  return latest!;
}

export async function openSoloHome(
  context: BrowserContext,
  backend: BackendContext,
  workspaceId: string,
): Promise<Page> {
  const page = await context.newPage();
  await page.goto(`${backend.frontendUrl}/?workspaceId=${workspaceId}`);
  await expect(page.getByTestId("workspace-home")).toBeVisible({ timeout: 30_000 });
  const recent = page.getByTestId("workspace-home-recent-chat").first();
  await expect(recent).toBeVisible({ timeout: 30_000 });
  await recent.click();
  await expect(page.getByRole("dialog")).toBeVisible({ timeout: 15_000 });
  await dwell(
    page,
    300,
    "unverified",
    "let the quick chat dialog settle before closing it with Escape",
  );
  await page.keyboard.press("Escape");
  await expect(page.getByRole("dialog")).toHaveCount(0, { timeout: 15_000 });
  await page.mouse.move(2, 2);
  return page;
}

export async function selectSoloWorkspace(
  page: Page,
  backend: BackendContext,
  workspaceId: string,
  phone = false,
  expectedStartPageId?: string,
): Promise<void> {
  if (phone) {
    await page.getByTestId("app-nav-trigger").click();
    const menu = page.getByRole("dialog", { name: "Menu" });
    await menu.getByTestId("mobile-workspace-trigger").click();
    await page.getByTestId(`mobile-workspace-item-${workspaceId}`).click();
    await expect(menu).toBeHidden();
  } else {
    const trigger = page.getByTestId("sidebar-workspace-trigger");
    if ((await trigger.getAttribute("aria-expanded")) !== "true") await trigger.click();
    const menu = page.getByRole("menu");
    await expect(menu).toBeVisible();
    await page.getByTestId(`sidebar-workspace-item-${workspaceId}`).click();
    await expect(menu).toBeHidden();
  }
  if (expectedStartPageId) {
    await expect(page).toHaveURL(
      new RegExp(`/pages/${encodeURIComponent(expectedStartPageId)}\\?workspaceStart=1$`),
      { timeout: 30_000 },
    );
  } else {
    await expect(page.getByTestId("workspace-home")).toBeVisible({ timeout: 30_000 });
  }
  await expect
    .poll(() => readActiveWorkspaceCookie(page, backend), { timeout: 15_000 })
    .toBe(workspaceId);
}

export async function readActiveWorkspaceCookie(
  page: Page,
  backend: BackendContext,
): Promise<string | null> {
  return page.evaluate((port) => {
    const name = port ? `kandev-active-workspace_${port}` : "kandev-active-workspace";
    const cookie = document.cookie
      .split(";")
      .map((part) => part.trim())
      .find((part) => part.startsWith(`${name}=`));
    return cookie ? decodeURIComponent(cookie.slice(name.length + 1)) : null;
  }, String(backend.port));
}

export async function checkSource(
  page: Page,
  backend: BackendContext,
  chat: SoloChat,
  title: string,
  source: string,
): Promise<{ ok: boolean; revision: number; digest?: string; diagnostics?: unknown[] }> {
  const result = (await sendAgentCommand(page, backend, chat, "check_home_card_kandev", {
    requestId: `e2e-check-${crypto.randomUUID()}`,
    id: chat.draftId,
    baseDraft: chat.draftRevision,
    title,
    source,
    draftOnly: true,
  })) as { ok: boolean; revision: number; digest?: string; diagnostics?: unknown[] };
  chat.draftRevision = result.revision;
  return result;
}

export async function applyDraft(
  page: Page,
  backend: BackendContext,
  chat: SoloChat,
  title: string,
  source: string,
): Promise<{ digest: string; revision: number; checkRevision: number }> {
  const context = page.context();
  const current = await getCardState(context, backend, chat.workspaceId);
  const currentCard = cardEntry(current, chat.draftId);
  const checked = await checkSource(page, backend, chat, title, source);
  expect(checked.ok, JSON.stringify(checked.diagnostics)).toBe(true);
  expect(checked.digest).toBeTruthy();
  const applied = (await sendAgentCommand(page, backend, chat, "apply_home_card_kandev", {
    requestId: `e2e-apply-${crypto.randomUUID()}`,
    id: chat.draftId,
    draft: checked.revision,
    digest: checked.digest,
    baseSelection: current.cards?.some((card) => card.id === chat.draftId)
      ? currentCard.revision
      : 0,
  })) as ChatCardState;
  expect(
    cardEntry(applied, chat.draftId).pending,
    "apply must create a pending change for the browser",
  ).toBeTruthy();
  const next = await waitForCard(
    context,
    backend,
    chat.workspaceId,
    (state) => {
      const entry = cardEntry(state, chat.draftId);
      return Boolean(
        entry.card &&
        entry.card.title === title &&
        entry.card.digest === checked.digest &&
        !entry.pending &&
        entry.last?.status === "applied",
      );
    },
    `card did not become live with title ${title}`,
  );
  return {
    digest: checked.digest!,
    revision: cardEntry(next, chat.draftId).revision,
    checkRevision: checked.revision,
  };
}

export async function applyDraftForApproval(
  page: Page,
  backend: BackendContext,
  chat: SoloChat,
  title: string,
  source: string,
): Promise<{ digest: string; revision: number; checkRevision: number; operation: string }> {
  const context = page.context();
  const current = await getCardState(context, backend, chat.workspaceId);
  const currentCard = cardEntry(current, chat.draftId);
  const checked = await checkSource(page, backend, chat, title, source);
  expect(checked.ok, JSON.stringify(checked.diagnostics)).toBe(true);
  expect(checked.digest).toBeTruthy();
  const applied = (await sendAgentCommand(page, backend, chat, "apply_home_card_kandev", {
    requestId: `e2e-apply-${crypto.randomUUID()}`,
    id: chat.draftId,
    draft: checked.revision,
    digest: checked.digest,
    baseSelection: current.cards?.some((card) => card.id === chat.draftId)
      ? currentCard.revision
      : 0,
  })) as ChatCardState;
  expect(
    cardEntry(applied, chat.draftId).pending,
    "apply must create a pending change for the browser",
  ).toBeTruthy();
  const next = await waitForCard(
    context,
    backend,
    chat.workspaceId,
    (state) =>
      Boolean(
        cardEntry(state, chat.draftId).pending?.needsApproval &&
        cardEntry(state, chat.draftId).pending?.target.title === title &&
        cardEntry(state, chat.draftId).pending?.target.digest === checked.digest,
      ),
    `card did not ask for approval with title ${title}`,
  );
  const pending = cardEntry(next, chat.draftId).pending!;
  return {
    digest: checked.digest!,
    revision: next.revision,
    checkRevision: checked.revision,
    operation: pending.operation,
  };
}

/** Saves light and dark Home captures to the configured screenshot directory. */
export async function captureHomeCardScreenshots(
  page: Page,
  name: string,
  testInfo: TestInfo,
  prepare?: () => Promise<void>,
): Promise<void> {
  const directory = process.env.KANDEV_E2E_SCREENSHOT_DIR || testInfo.outputPath();
  fs.mkdirSync(directory, { recursive: true });
  const reloadWithTheme = async (theme: "light" | "dark") => {
    await page.evaluate((nextTheme) => localStorage.setItem("theme", nextTheme), theme);
    await page.reload();
    await expect(page.getByTestId("workspace-home")).toBeVisible({ timeout: 30_000 });
    await prepare?.();
  };
  for (const theme of ["light", "dark"] as const) {
    await reloadWithTheme(theme);
    await page.screenshot({
      path: path.join(directory, `${name}-${theme}.png`),
      animations: "disabled",
    });
  }
  await reloadWithTheme("light");
}

export type SoloTask = { id: string; title: string; stepId: string };
export type SoloTasks = {
  workflowId: string;
  steps: Array<{ id: string; name: string; position: number }>;
  tasks: SoloTask[];
};

export async function seedSoloTasks(
  context: BrowserContext,
  backend: BackendContext,
  workspaceId: string,
  titles: string[],
): Promise<SoloTasks> {
  const workflowResponse = await context.request.post(`${backend.baseUrl}/api/v1/workflows`, {
    data: { workspace_id: workspaceId, name: "Solo tasks", workflow_template_id: "simple" },
  });
  expect(workflowResponse.ok(), await workflowResponse.text()).toBeTruthy();
  const workflow = (await workflowResponse.json()) as { id: string };
  const stepsResponse = await context.request.get(
    `${backend.baseUrl}/api/v1/workflows/${workflow.id}/workflow/steps`,
  );
  expect(stepsResponse.ok(), await stepsResponse.text()).toBeTruthy();
  const body = (await stepsResponse.json()) as {
    steps: Array<{ id: string; name: string; position: number }>;
  };
  const steps = [...body.steps].sort((left, right) => left.position - right.position);
  const openSteps = steps.filter((step) => step.name !== "Done").slice(0, 3);
  const tasks: SoloTask[] = [];
  for (const [index, title] of titles.entries()) {
    const step = openSteps[index % openSteps.length]!;
    const response = await context.request.post(`${backend.baseUrl}/api/v1/tasks`, {
      data: {
        workspace_id: workspaceId,
        title,
        workflow_id: workflow.id,
        workflow_step_id: step.id,
      },
    });
    expect(response.ok(), await response.text()).toBeTruthy();
    const task = (await response.json()) as { id: string };
    tasks.push({ id: task.id, title, stepId: step.id });
  }
  return { workflowId: workflow.id, steps, tasks };
}

export async function updateSoloTaskTitle(
  context: BrowserContext,
  backend: BackendContext,
  taskId: string,
  title: string,
): Promise<void> {
  const response = await context.request.patch(`${backend.baseUrl}/api/v1/tasks/${taskId}`, {
    data: { title },
  });
  expect(response.ok(), await response.text()).toBeTruthy();
}

export const TASKS_BOARD_SOURCE = `export default function Board() {
  return (
    <TasksFrame>
      {({ steps, openTask }) => (
        <Columns>
          {steps.map((step) => (
            <Column key={step.name} title={step.name} count={step.tasks.length}>
              {step.tasks.map((task) => <TaskRow key={task.id} task={task} onOpen={openTask} />)}
            </Column>
          ))}
        </Columns>
      )}
    </TasksFrame>
  );
}
`;

export const PAGE_TEXT_SOURCE = `// E2E_PAGE_TEXT
export default function Note({ openChat }: ViewProps) {
  return (
    <StatusFrame>
      {() => <Input aria-label="Card note" data-testid="card-page-note" />}
    </StatusFrame>
  );
}
`;

export async function brokenCheck(
  page: Page,
  backend: BackendContext,
  chat: SoloChat,
  title: string,
  source: string,
): Promise<{ ok: boolean; diagnostics?: unknown[] }> {
  return checkSource(page, backend, chat, title, source);
}

export const RENDER_CRASH_SOURCE = `export default function MyAgent({ openChat }: ViewProps) {
  const boom = null as unknown as { call: () => string };
  return (
    <StatusFrame>
      {(status) => (
        <>
          <Row>
            <span>{status.agentLabel}</span>
            <Badge variant="secondary">{status.stateLabel}</Badge>
          </Row>
          <Row>
            <span>{boom.call()}</span>
          </Row>
          <Row>
            <Button variant="outline" onClick={openChat}>Open chat</Button>
          </Row>
        </>
      )}
    </StatusFrame>
  );
}
`;

export async function sendChatMessage(dialog: Locator, page: Page, text: string): Promise<void> {
  const editor = dialog.locator(".tiptap.ProseMirror");
  await expect(async () => {
    await expect(editor).toHaveAttribute("contenteditable", "true", { timeout: 1_000 });
    await editor.click({ timeout: 1_000 });
    await editor.fill(text, { timeout: 1_000 });
    await expect
      .poll(
        () =>
          editor.evaluate((element) => (element as HTMLElement).innerText.replace(/\n{2,}/g, "\n")),
        { timeout: 1_000 },
      )
      .toBe(text);
  }).toPass({ timeout: 30_000, intervals: [250, 500, 1_000] });
  await expect(dialog.getByTestId("submit-message-button")).toBeEnabled({ timeout: 15_000 });
  await dialog.getByTestId("submit-message-button").click();
  await expect(editor).toHaveText("", { timeout: 15_000 });
}

export function expectLocatedTypeDiagnostic(diagnostics: unknown[] | undefined): void {
  expect(diagnostics?.[0]).toMatchObject({
    code: "TS2322",
    file: "view.tsx",
    phase: "type",
  });
  const first = diagnostics?.[0] as { line?: number; column?: number } | undefined;
  expect(first?.line ?? 0).toBeGreaterThan(0);
  expect(first?.column ?? 0).toBeGreaterThan(0);
}

/** Picks an item from the card header menu. */
export async function chooseCardAction(
  page: Page,
  panel: Locator,
  name: "Undo" | "Remove" | "Open as page" | "Open page" | "Remove page",
) {
  await panel.getByRole("button", { name: "Card actions" }).click();
  await page.getByRole("menuitem", { name }).click();
}

/** Opens the card menu, checks whether it offers Undo, and closes it. */
export async function expectCardMenu(page: Page, panel: Locator, undo: boolean) {
  await panel.getByRole("button", { name: "Card actions" }).click();
  await expect(page.getByRole("menuitem", { name: "Remove" })).toBeVisible();
  if (undo) await expect(page.getByRole("menuitem", { name: "Undo" })).toBeVisible();
  else await expect(page.getByRole("menuitem", { name: "Undo" })).toHaveCount(0);
  await page.keyboard.press("Escape");
  await expect(page.getByRole("menu")).toHaveCount(0);
}

/** Creates a new draft, checks it and applies it as an additional Home card. */
export async function addHomeCard(
  page: Page,
  backend: BackendContext,
  chat: SoloChat,
  title: string,
  sourceOverride?: string,
): Promise<string> {
  const created = (await sendAgentCommand(page, backend, chat, "create_home_card_kandev", {
    requestId: `e2e-create-${crypto.randomUUID()}`,
    title,
    recipe: "status",
    draftOnly: true,
  })) as { id: string; source: string; revision: number };
  const checked = (await sendAgentCommand(page, backend, chat, "check_home_card_kandev", {
    requestId: `e2e-check-${crypto.randomUUID()}`,
    id: created.id,
    baseDraft: created.revision,
    title,
    source: sourceOverride ?? created.source,
    draftOnly: true,
  })) as { ok: boolean; revision: number; digest: string };
  expect(checked.ok).toBe(true);
  const applied = (await sendAgentCommand(page, backend, chat, "apply_home_card_kandev", {
    requestId: `e2e-apply-${crypto.randomUUID()}`,
    id: created.id,
    draft: checked.revision,
    digest: checked.digest,
    baseSelection: 0,
  })) as { pending?: unknown };
  expect(applied.pending).toBeTruthy();
  await waitForCard(
    page.context(),
    backend,
    chat.workspaceId,
    (state) =>
      !state.pending &&
      Boolean(
        state.cards?.some(
          (card) => card.title === title && card.card?.title === title && !card.removed,
        ),
      ),
    `${title} must be a live Home card`,
  );
  return created.id;
}
