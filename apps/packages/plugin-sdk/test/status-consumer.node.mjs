import assert from "node:assert/strict";
import { execFile } from "node:child_process";
import { mkdtemp, rm, writeFile } from "node:fs/promises";
import { tmpdir } from "node:os";
import { join, relative, sep } from "node:path";
import test from "node:test";
import { fileURLToPath } from "node:url";
import { promisify } from "node:util";

const run = promisify(execFile);
const packageDir = fileURLToPath(new URL("..", import.meta.url));
const sourceFile = join(packageDir, "src", "index.ts");
const tsc = join(packageDir, "node_modules", "typescript", "bin", "tsc");

const CONSUMER_SOURCE = `import type {
  PluginDataPage,
  PluginDataResource,
  PluginDataResult,
  PluginDataSession,
  PluginDataSnapshot,
  PluginDataState,
  PluginDataStatus,
  PluginDataTask,
  PluginDataV1,
  PluginHostApi,
} from "@kdlbs/plugin-sdk";

declare const host: PluginHostApi;

function describeSnapshot(snapshot: PluginDataSnapshot<PluginDataStatus | null>): string {
  if (snapshot.kind === "loading") return "loading";
  if (snapshot.kind === "error") {
    const code: "denied" | "offline" | "unavailable" | "invalidCursor" = snapshot.code;
    return code;
  }
  const status = snapshot.value;
  if (!status) return "none";
  const state: PluginDataState = status.state;
  const label: string = status.agentLabel;
  return label + state;
}

function observe(resource: PluginDataResource<PluginDataStatus | null>) {
  const unsubscribe: () => void = resource.subscribe(() => {
    void describeSnapshot(resource.getSnapshot());
  });
  const snapshot: PluginDataSnapshot<PluginDataStatus | null> = resource.getSnapshot();
  const pending: Promise<void> = resource.refetch();
  void pending;
  unsubscribe();
  return snapshot;
}

const taskPage: PluginDataPage<PluginDataTask> = {
  items: [{ id: "task-1", title: "Task", workflowId: "workflow-1", stepId: "step-1", version: "v1" }],
  next: "cursor-1",
};
const next: string | undefined = taskPage.next;
const tasks: readonly PluginDataTask[] = taskPage.items;
const session: PluginDataSession = {
  id: "session-1",
  taskId: "task-1",
  agentLabel: "Agent",
  state: "WAITING_FOR_INPUT",
};
const sessionPage: PluginDataPage<PluginDataSession> = { items: [session] };
const result: PluginDataResult = "ok";
void tasks;
void next;
void sessionPage;
void result;

async function openSelectedChat(): Promise<PluginDataResult> {
  if (!host.dataV1) return "unavailable";
  const data: PluginDataV1 = host.dataV1;
  observe(data.selectedAgent());
  const taskResource: PluginDataResource<PluginDataPage<PluginDataTask>> = data.tasks(
    "workflow-1",
    taskPage.next,
  );
  void taskResource.getSnapshot();
  const sessionResource: PluginDataResource<PluginDataPage<PluginDataSession>> = data.sessions(
    "task-1",
  );
  void sessionResource.getSnapshot();
  const openedTask: PluginDataResult = await data.openTask("task-1", "session-1");
  void openedTask;
  return data.openChat();
}
void openSelectedChat;

// An older host without dataV1 is still a complete host value.
type LegacyHost = Omit<PluginHostApi, "dataV1">;
declare const legacyHost: LegacyHost;
const currentHost: PluginHostApi = legacyHost;
void currentHost;
`;

const INVALID_SOURCE = `import type { PluginDataSnapshot, PluginDataStatus } from "@kdlbs/plugin-sdk";
declare const snapshot: PluginDataSnapshot<PluginDataStatus | null>;
const value = snapshot.value;
void value;
`;

async function typecheck(source) {
  const dir = await mkdtemp(join(tmpdir(), "kandev-sdk-status-"));
  try {
    const sdkPath = relative(dir, sourceFile).split(sep).join("/");
    await writeFile(join(dir, "consumer.ts"), source);
    await writeFile(
      join(dir, "tsconfig.json"),
      JSON.stringify({
        compilerOptions: {
          target: "ES2022",
          module: "ESNext",
          moduleResolution: "Bundler",
          strict: true,
          noEmit: true,
          skipLibCheck: false,
          baseUrl: ".",
          paths: { "@kdlbs/plugin-sdk": [sdkPath] },
        },
        include: ["consumer.ts"],
      }),
    );
    try {
      await run(process.execPath, [tsc, "--project", join(dir, "tsconfig.json")], { cwd: dir });
      return { ok: true, output: "" };
    } catch (error) {
      return { ok: false, output: `${error.stdout ?? ""}${error.stderr ?? ""}` };
    }
  } finally {
    await rm(dir, { recursive: true, force: true });
  }
}

test("a status consumer of the published SDK types typechecks", async () => {
  const result = await typecheck(CONSUMER_SOURCE);
  assert.equal(result.ok, true, result.output);
});

test("a consumer that ignores snapshot narrowing does not typecheck", async () => {
  const result = await typecheck(INVALID_SOURCE);
  assert.equal(result.ok, false, "expected the invalid snapshot access to fail typechecking");
});
