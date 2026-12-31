import { readFileSync } from "node:fs";
import assert from "node:assert/strict";
import { execFile, spawn } from "node:child_process";
import { createHash } from "node:crypto";
import { createServer } from "node:http";
import { mkdir, mkdtemp, readFile, writeFile, access, rm } from "node:fs/promises";
import { tmpdir } from "node:os";
import { join, resolve, dirname } from "node:path";
import { createInterface } from "node:readline";
import { once } from "node:events";
import { fileURLToPath } from "node:url";
import { test } from "node:test";
import { promisify } from "node:util";

const execFileAsync = promisify(execFile);
const packageRoot = resolve(dirname(fileURLToPath(import.meta.url)), "..");
const repoRoot = resolve(packageRoot, "../../..");
const artifactDir = join(repoRoot, "apps/backend/internal/agentctl/server/opencodeplugin/assets");
const CLI_PACKAGE = "@opencode/cli@2.2.0";
const CLI_VERSION = "2.2.0";

const optIn = process.env.KANDEV_OPENCODE_CONFORMANCE === "1";

test(
  "packaged OpenCode 2.2.0 loads the shipped plugin and delivers a shell outcome",
  { skip: !optIn },
  async (t) => {
    const cli = await resolveCLI(t);
    await assertPinnedCLI(cli);
    const manifest = JSON.parse(await readFile(join(artifactDir, "artifact.json"), "utf8"));
    const artifact = await readFile(join(artifactDir, "index.mjs"));
    assert.equal(sha256(artifact), manifest.sha256, "the shipped artifact matches its manifest");

    const { root, home, workspace, configPath, markerPath } = await prepareFixture(t);
    const bridge = await startBridge();
    t.after(() => bridge.close());
    const bootstrapPath = join(root, "bootstrap.json");
    await writeFile(
      bootstrapPath,
      JSON.stringify({
        protocolVersion: 1,
        endpoint: bridge.endpoint,
        credential: bridge.credential,
        leaseId: bridge.leaseId,
        artifactHash: manifest.sha256,
        behaviors: [{ id: "shell-outcomes", version: 1 }],
      }),
      { mode: 0o600 },
    );

    const env = isolatedEnv(home, root, configPath, {
      KANDEV_CONFORMANCE_USERNAME: "alice",
      OPENCODE_CONFIG_CONTENT: JSON.stringify({
        plugins: [{ package: artifactDir, options: { bootstrapFile: bootstrapPath } }],
      }),
    });

    const substituted = await debugConfig(
      cli,
      workspace,
      isolatedEnv(home, root, configPath, {
        KANDEV_CONFORMANCE_USERNAME: "alice",
      }),
    );
    assert.match(
      substituted,
      /"username": "alice"/,
      "environment substitution survives launch composition",
    );
    assert.match(substituted, /user-plugin/, "the file-configured user plugin survives");

    const child = spawn(cli, ["acp"], {
      cwd: workspace,
      env,
      stdio: ["pipe", "pipe", "pipe"],
      detached: process.platform !== "win32",
    });
    t.after(async () => {
      await stopChild(child, client);
      await rm(root, { recursive: true, force: true });
    });
    const stderr = [];
    child.stderr.on("data", (chunk) => stderr.push(chunk.toString()));
    const client = new ACPClient(child, t);
    const sessionID = await client.start(workspace);
    let claimed = false;
    const claimWatcher = setInterval(() => {
      if (claimed || client.launches.size !== 1) return;
      const [[sourceCallId, shellId]] = client.launches;
      claimed = true;
      bridge.setClaim({
        shellId,
        nativeSessionId: sessionID,
        nativeGeneration: 1,
        workId: shellId,
        runId: shellId,
        sourceCallId,
        title: "sleep 1; exit 3",
        promptGeneration: 1,
        submissionId: "submission-conformance",
      });
    }, 20);
    t.after(() => clearInterval(claimWatcher));
    const prompt = client.prompt(sessionID, "Run the packaged conformance command.");
    await waitUntil(() => bridge.state.hellos.length > 0, "plugin hello");
    const hello = bridge.state.hellos[0];
    assert.equal(hello.artifactHash, manifest.sha256);
    assert.equal(hello.runtime.version, CLI_VERSION);
    assert.deepEqual(hello.behaviors, [{ id: "shell-outcomes", version: 1 }]);
    await waitUntil(() => bridge.state.activations === 1, "plugin activation");
    assert.equal(bridge.state.claims.length, 0, "a foreground shell is never claimed");
    await waitUntil(() => bridge.state.claims.length === 1, "ACP launch claim");
    const claim = bridge.state.claims[0];
    await prompt;
    await waitUntil(() => bridge.state.events.length >= 1, "shell terminal observation");
    const observation = bridge.state.events[0];
    assert.equal(observation.behaviorId, "shell-outcomes");
    assert.equal(observation.payload.kind, "shell.terminal");
    assert.equal(observation.payload.shellId, claim.shellId);
    assert.equal(observation.payload.status, "exited");
    assert.equal(observation.payload.exitCode, 3);
    assert.equal(bridge.state.events.length, 1, "a retried claim must not duplicate the outcome");
    await waitForFile(markerPath);
    const marker = JSON.parse((await readFile(markerPath, "utf8")).trim());
    assert.deepEqual(marker, { strict: true }, "user plugin options retain their meaning");
    assert.equal(
      stderr.join("").includes("integration_unavailable"),
      false,
      "plugin setup succeeded",
    );
  },
);

async function prepareFixture(t, control = false) {
  const root = await mkdtemp(join(tmpdir(), "kandev-opencode-conformance-"));
  const home = join(root, "home");
  const workspace = join(root, "workspace");
  const configPath = join(home, ".config", "opencode", "opencode.json");
  const markerPath = join(root, "user-plugin-marker.json");
  const userPluginDir = join(root, "user-plugin");
  await mkdir(workspace, { recursive: true });
  await mkdir(join(home, ".config", "opencode"), { recursive: true });
  await mkdir(userPluginDir, { recursive: true });

  await writeFile(
    join(userPluginDir, "package.json"),
    JSON.stringify({
      name: "kandev-conformance-user-plugin",
      version: "1.0.0",
      type: "module",
      exports: { ".": "./index.mjs" },
    }),
  );
  await writeFile(
    join(userPluginDir, "index.mjs"),
    control
      ? await readFile(
          new URL(
            control === "command-wait"
              ? "./helpers/command-wait.mjs"
              : "./helpers/automatic-control.mjs",
            import.meta.url,
          ),
          "utf8",
        )
      : `
import { appendFileSync } from "node:fs";
export default {
  id: "kandev-conformance-user-plugin",
  setup(ctx) {
    appendFileSync(${JSON.stringify(markerPath)}, JSON.stringify({ strict: ctx.options.strict === true }) + "\\n");
    return () => {};
  },
};
`,
  );

  const model = await startModelStub(control);
  t.after(() => model.close());
  await writeFile(
    configPath,
    JSON.stringify(
      {
        $schema: "https://opencode.ai/config.json",
        model: "openai/gpt-4o-mini",
        autoupdate: false,
        ...(control ? { automations: true } : {}),
        username: "{env:KANDEV_CONFORMANCE_USERNAME}",
        permissions: [{ action: "shell", resource: "*", effect: "allow" }],
        providers: {
          openai: {
            package: "@opencode/ai/providers/openai/chat",
            settings: { baseURL: `${model.endpoint}/v1` },
            models: {
              "gpt-4o-mini": {
                name: "Conformance fixture",
                limit: { context: 200000, output: 32000 },
              },
            },
          },
        },
        plugins: [{ package: userPluginDir, options: control ? { root } : { strict: true } }],
      },
      null,
      2,
    ),
  );

  return { root, home, workspace, configPath, markerPath, model };
}

// The incident release and the managed pin. Run this on every pin change.
const managedVersion = JSON.parse(
  readFileSync(
    join(repoRoot, "apps/backend/internal/agent/agents/managed_npm_runtime_versions.json"),
    "utf8",
  ),
)["@opencode/cli"];
// @covers AC-DW-COMMAND-001.1, AC-DW-COMMAND-001.3
for (const shared of [false, true])
  test(
    "managed command wait evidence " + (shared ? "shared" : "automatic"),
    { skip: !optIn },
    async (t) => {
      const cli = await resolveCLI(t, managedVersion);
      const { root, home, workspace, configPath, model } = await prepareFixture(t, "command-wait");
      const bridge = await startBridge();
      t.after(() => bridge.close());
      const bootstrapFile = join(root, "bootstrap.json");
      const artifactHash = sha256(await readFile(join(artifactDir, "index.mjs")));
      await writeFile(
        bootstrapFile,
        JSON.stringify({
          protocolVersion: 1,
          endpoint: bridge.endpoint,
          credential: bridge.credential,
          leaseId: bridge.leaseId,
          artifactHash,
          behaviors: [{ id: "shell-outcomes", version: 1 }],
        }),
        { mode: 0o600 },
      );
      const child = spawn(cli, ["acp"], {
        cwd: workspace,
        env: isolatedEnv(home, root, configPath, {
          OPENCODE_CONFIG_CONTENT: JSON.stringify({
            plugins: [{ package: artifactDir, options: { bootstrapFile } }],
          }),
        }),
        stdio: ["pipe", "pipe", "ignore"],
        detached: process.platform !== "win32",
      });
      const client = new ACPClient(child, t);
      t.after(async () => {
        await stopChild(child, client);
        await rm(root, { recursive: true, force: true });
      });
      const session = await client.start(workspace, managedVersion, undefined, 2);
      t.diagnostic("ACP 2 offered, selected " + client.protocolVersion);
      const facts = async () =>
        (await readFile(join(root, "facts"), "utf8"))
          .trim()
          .split("\n")
          .map((line) => JSON.parse(line))
          .filter((f) => f.session === session || f.type === "shell.exited");
      const settled = (n) =>
        waitUntil(
          async () =>
            (await facts()).filter((f) => f.type === "session.execution.succeeded").length === n,
          "root execution settlement",
        );
      await client.prompt(session, "Run command wait fixture.");
      await settled(1);
      const launches = [...client.launches];
      assert.equal(launches.length, 2);

      const shells = launches.map(([, id]) => id);
      assert.equal(new Set(shells).size, 2);
      const initial = await facts();
      assert.deepEqual(new Set(initial.find((f) => f.type === "idle").live), new Set(shells));
      assert.deepEqual(
        new Set(initial.filter((f) => f.type === "shell.created").map((f) => f.shell)),
        new Set(shells),
      );
      bridge.setClaims(
        launches.map(([sourceCallId, shellId]) => ({
          sourceCallId,
          waitVersion: 1,
          shellId,
          nativeSessionId: session,
          nativeGeneration: 1,
          workId: shellId,
          runId: shellId,
          promptGeneration: 1,
        })),
      );
      await waitUntil(() => bridge.state.events.length === 2, "two live snapshots", 5000);
      assert.deepEqual(new Set(bridge.state.events.map((e) => e.payload.shellId)), new Set(shells));
      assert.ok(bridge.state.events.every((e) => e.payload.wait === "live"));
      await client.prompt(session, "Unrelated prompt");
      await settled(2);
      assert.ok(!(await facts()).some((f) => f.job));
      if (shared) {
        model.state.block = true;
        const manual = client.prompt(session, "Manual work in progress");
        await waitUntil(() => model.state.unblock, "manual execution");
        for (const n of [2, 1]) await writeFile(join(workspace, "release" + n), "");
        await waitUntil(
          async () => (await facts()).filter((f) => f.job).length === 2,
          "both enqueues",
        );
        model.state.unblock();
        await manual;
        await settled(3);
      }
      for (const [index, n] of [2, 1].entries()) {
        if (!shared) {
          await writeFile(join(workspace, "release" + n), "");
          await settled(3 + index);
        }
        const byPhase = (phase) =>
          bridge.state.events.map((e) => e.payload).filter((p) => p.wait === phase);
        await waitUntil(() => byPhase("consumed").length >= index + 1, "notice consumption");
        const shell = byPhase("exited")[index].shellId;
        assert.ok(shells.includes(shell));
        assert.equal(byPhase("exited")[index].exitCode, 0);
        assert.ok(byPhase("consumed").some((p) => p.shellId === shell));
        const events = await facts();
        assert.ok(events.some((f) => f.type === "shell.exited" && f.shell === shell));
        const notice = events.find(
          (f) => f.type === "session.inbox.enqueued" && f.shell === shell && f.job,
        );
        assert.ok(notice?.inbox);
        const delivery = events.find(
          (f) => f.type === "session.inbox.delivered" && f.inbox === notice.inbox,
        );
        assert.ok(delivery);
        assert.ok(notice.sequence < delivery.sequence);
        assert.equal(
          events.filter((f) => f.type === "session.inbox.delivered" && f.inbox === notice.inbox)
            .length,
          1,
        );
        let active = false;
        let starts = 0;
        for (const event of events) {
          if (event.type === "session.execution.started") {
            assert.equal(active, false);
            active = true;
            starts++;
          } else if (event.type.startsWith("session.execution.")) {
            assert.equal(active, true);
            active = false;
          } else if (event === delivery) {
            assert.ok(active);
            assert.equal(starts, shared ? 3 : 3 + index);
          }
        }
        assert.equal(active, false);
        assert.equal(events.findLast((f) => f.type === "idle").live.length, shared ? 0 : 1 - index);
        t.diagnostic(
          JSON.stringify({
            version: managedVersion,
            artifactHash,
            shared,
            starts,
            delivered: index + 1,
          }),
        );
      }
      assert.equal(new Set(bridge.state.events.map((e) => e.payload.shellId)).size, 2);
      assert.equal(bridge.state.events.filter((e) => e.payload.wait === "exited").length, 2);
      assert.equal(bridge.state.events.filter((e) => e.payload.wait === "consumed").length, 2);
      // A later manual execution includes historical shell metadata too.
      const boundary = (await facts()).length;
      await client.prompt(session, "Inspect history only.");
      await settled(shared ? 4 : 5);
      const history = await facts();
      const unrelated = history.slice(boundary);
      assert.deepEqual(
        new Set(unrelated.find((f) => f.type === "context").shells),
        new Set(shells),
      );
      const notices = new Set(history.filter((f) => f.job).map((f) => f.inbox));
      assert.equal(notices.size, 2);
      assert.ok(
        !unrelated.some((f) => f.type === "session.inbox.delivered" && notices.has(f.inbox)),
      );
      t.diagnostic(
        "Unrelated execution retained both historical shell results without consuming either notice.",
      );
    },
  );

for (const [label, version] of [
  ["packaged OpenCode 2.5.1", "2.5.1"],
  ["packaged managed OpenCode", managedVersion],
]) {
  test(`${label} interrupt and automatic admission boundaries`, { skip: !optIn }, async (t) => {
    const cli = await resolveCLI(t, version);
    const { root, home, workspace, configPath, model } = await prepareFixture(t, true);
    const bridge = await startBridge("automatic-control");
    t.after(() => bridge.close());
    const bootstrapFile = join(root, "control.json");
    await writeFile(
      bootstrapFile,
      JSON.stringify({
        protocolVersion: 1,
        endpoint: bridge.endpoint,
        credential: bridge.credential,
        leaseId: bridge.leaseId,
        artifactHash: sha256(await readFile(join(artifactDir, "index.mjs"))),
        behaviors: [{ id: "automatic-control", version: 1 }],
      }),
      { mode: 0o600 },
    );
    const launch = () =>
      spawn(cli, ["acp"], {
        cwd: workspace,
        env: isolatedEnv(home, root, configPath, {
          OPENCODE_CONFIG_CONTENT: JSON.stringify({
            plugins: [{ package: artifactDir, options: { bootstrapFile } }],
          }),
        }),
        stdio: ["pipe", "pipe", "ignore"],
        detached: process.platform !== "win32",
      });
    let child = launch();
    let client = new ACPClient(child, t);
    t.after(async () => {
      await stopChild(child, client);
      await rm(root, { recursive: true, force: true });
    });
    const id = await client.start(workspace, version);
    const mark = (name) => writeFile(join(root, name), "");
    const release = (n) => writeFile(join(workspace, "release" + n), "");
    const events = async () => (await readFile(join(root, "events"), "utf8")).split("\n");
    const count = (lines, name) => lines.filter((line) => line === name).length;
    const until = async (name, n = 1) =>
      waitUntil(async () => {
        const lines = await events();
        assert.ok(
          !lines.includes("control failed") && !lines.includes("subscription failed"),
          lines.join(", "),
        );
        return count(lines, name) >= n;
      }, name);
    await client.prompt(id, "Run three background commands.");
    await until("session.execution.succeeded");
    await release(1);
    await waitUntil(() => model.state.held, "automatic model request");
    await bridge.control(id, "interrupt", "interrupted");
    await until("session.execution.interrupted");
    await waitUntil(() => model.state.closed, "interrupt aborts the active request");
    await bridge.control(id, "interrupt", "idle");
    await bridge.control(id, "inspect", "available");
    const before = model.state.requests;

    // Probe native interruption alone before enabling the request hook.
    await release(2);
    await until("session.execution.succeeded", 2);
    assert.equal(model.state.requests, before + 1, "a second shell still wakes the model");
    await bridge.control(id, "paused", "paused");
    await release(3);
    await until("session.execution.failed");
    await mark("schedule");
    await until("scheduled");
    await until("session.execution.failed", 2);
    const observed = await events();
    assert.equal(count(observed, "shell.exited"), 3);
    assert.equal(count(observed, "session.execution.interrupted"), 1);
    assert.equal(count(observed, "session.execution.started"), 5);
    await waitUntil(
      () => bridge.state.events.filter((e) => e.payload.result === "model").length === 2,
      "guard observations",
    );
    assert.equal(count(observed, "tool started"), 3);
    assert.equal(
      model.state.requests,
      before + 1,
      "hook rejects both calls after execution starts",
    );
    t.diagnostic(
      "Native pause unavailable: shell and scheduled inputs became failed executions under the request hook.",
    );
    await bridge.control(id, "inspect", "none");
    const sibling = await client.request("session/new", { cwd: workspace, mcpServers: [] });
    assert.notEqual(sibling.sessionId, id);
    assert.equal(
      (await client.prompt(sibling.sessionId, "Sibling control")).stopReason,
      "end_turn",
    );
    await until("session.execution.succeeded", 3);
    await bridge.control(id, "enabled", "enabled");
    await client.prompt(id, "Continue.");
    await until("session.execution.succeeded", 4);
    model.state.race = true;
    const racing = client.prompt(id, "Race probe").catch((e) => e);
    await waitUntil(() => model.state.finishTool, "in-flight model response");
    await bridge.control(id, "paused", "paused");
    model.state.finishTool();
    await waitUntil(
      () => bridge.state.events.some((e) => e.payload.result === "tool"),
      "late tool rejection",
    );
    await racing;
    await assert.rejects(access(join(workspace, "unexpected-effect")), { code: "ENOENT" });
    await bridge.control(id, "enabled", "enabled");
    await client.prompt(id, "After race");
    assert.ok(!model.state.leaked, "guard errors never enter later model context");
    await bridge.control(id, "paused", "paused");
    await stopChild(child, client);
    bridge.reset();
    child = launch();
    client = new ACPClient(child, t);
    await client.start(workspace, version, id);
    const restored = model.state.requests;
    await client.prompt(id, "Paused recovery probe").catch(() => undefined);
    assert.equal(model.state.requests, restored, "no calls before guard configuration is replayed");
    await bridge.control(id, "enabled", "enabled");
    assert.equal((await client.prompt(id, "Continue after restart")).stopReason, "end_turn");
  });
}

function backgroundCalls(commandWait) {
  return (commandWait ? [1, 2] : [1, 2, 3]).map((n) => ({
    index: n - 1,
    id: "call-shell-" + n,
    type: "function",
    function: {
      name: "shell",
      arguments: JSON.stringify({
        command: `for i in $(seq 1 300); do test -e release${n} && exit 0; sleep 0.1; done; exit 1`,
        ...(commandWait && n === 1 ? { timeout: 300 } : { background: true }),
      }),
    },
  }));
}

class ACPClient {
  constructor(child, t) {
    this.child = child;
    this.t = t;
    this.nextID = 1;
    this.pending = new Map();
    this.sessionID = "";
    this.toolCallIDs = new Set();
    this.launches = new Map();
    this.readline = createInterface({ input: child.stdout });
    this.readline.on("line", (line) => this.handleLine(line));
  }

  async start(workspace, version = CLI_VERSION, restore, offer = 1) {
    const init = await this.request(
      "initialize",
      offer === 2
        ? {
            protocolVersion: 2,
            info: { name: "kandev-conformance", version: "1.0.0" },
            capabilities: { elicitation: { form: {} } },
          }
        : {
            protocolVersion: 1,
            clientCapabilities: {
              fs: { readTextFile: false, writeTextFile: false },
              terminal: false,
            },
            clientInfo: { name: "kandev-conformance", version: "1.0.0" },
          },
    );
    this.protocolVersion = init.protocolVersion;
    assert.equal(init.agentInfo?.version, version);
    if (restore) {
      await this.request("session/load", { cwd: workspace, mcpServers: [], sessionId: restore });
      return restore;
    }
    const session = await this.request("session/new", { cwd: workspace, mcpServers: [] });
    this.sessionID = session.sessionId;
    return this.sessionID;
  }

  async prompt(sessionID, text) {
    return this.request("session/prompt", {
      sessionId: sessionID,
      prompt: [{ type: "text", text }],
    });
  }

  handleLine(line) {
    let message;
    try {
      message = JSON.parse(line);
    } catch {
      return;
    }
    if (message.id !== undefined && (message.result !== undefined || message.error !== undefined)) {
      const pending = this.pending.get(message.id);
      if (pending) {
        this.pending.delete(message.id);
        message.error
          ? pending.reject(new Error(JSON.stringify(message.error)))
          : pending.resolve(message.result);
      }
      return;
    }
    if (message.id !== undefined && message.method) {
      if (message.method === "session/request_permission") {
        const option =
          message.params.options.find((item) => item.kind === "allow_once") ??
          message.params.options[0];
        this.send({
          jsonrpc: "2.0",
          id: message.id,
          result: { outcome: { outcome: "selected", optionId: option.optionId } },
        });
      } else {
        this.send({
          jsonrpc: "2.0",
          id: message.id,
          error: { code: -32601, message: "unsupported" },
        });
      }
      return;
    }
    if (message.method === "session/update") {
      const update = message.params?.update ?? {};
      if (message.params.sessionId !== this.sessionID) return;
      if (update.sessionUpdate === "tool_call") this.toolCallIDs.add(update.toolCallId);
      if (update.sessionUpdate === "tool_call_update" && update.toolCallId) {
        const meta = update.rawOutput?.metadata;
        if (
          update.status === "completed" &&
          meta?.status === "running" &&
          typeof meta.shellID === "string" &&
          meta.shellID.length > 0 &&
          (meta.shellId === undefined || meta.shellId === meta.shellID) &&
          this.toolCallIDs.has(update.toolCallId)
        ) {
          this.launches.set(update.toolCallId, meta.shellID);
        }
      }
    }
  }

  send(message) {
    this.child.stdin.write(`${JSON.stringify(message)}\n`);
  }

  request(method, params) {
    const id = this.nextID++;
    this.send({ jsonrpc: "2.0", id, method, params });
    return new Promise((resolvePromise, rejectPromise) => {
      const timer = setTimeout(
        () => rejectPromise(new Error(`ACP request timed out: ${method}`)),
        60_000,
      );
      this.pending.set(id, {
        resolve: (value) => {
          clearTimeout(timer);
          resolvePromise(value);
        },
        reject: (error) => {
          clearTimeout(timer);
          rejectPromise(error);
        },
      });
    });
  }
}

async function resolveCLI(t, version = CLI_VERSION) {
  if (version === managedVersion && process.env.KANDEV_OPENCODE_MANAGED_CLI)
    return process.env.KANDEV_OPENCODE_MANAGED_CLI;
  if (version === CLI_VERSION && process.env.KANDEV_OPENCODE_CONFORMANCE_CLI)
    return process.env.KANDEV_OPENCODE_CONFORMANCE_CLI;
  const root = await mkdtemp(join(tmpdir(), "kandev-opencode-cli-"));
  t.after(() => rm(root, { recursive: true, force: true }));
  await execFileAsync(
    "npm",
    ["install", "--prefix", root, "--no-audit", "--no-fund", "@opencode/cli@" + version],
    {
      timeout: 240_000,
      env: { ...process.env, npm_config_cache: join(root, ".npm-cache") },
    },
  );
  return join(root, "node_modules", ".bin", "opencode");
}

async function assertPinnedCLI(cli) {
  const { stdout, stderr } = await execFileAsync(cli, ["--version"], {
    timeout: 30_000,
    env: { ...process.env, NO_COLOR: "1" },
  });
  const combined = `${stdout}${stderr}`;
  assert.match(
    combined,
    /opencode v2\.2\.0/,
    `conformance requires ${CLI_PACKAGE}, got: ${combined}`,
  );
  assert.doesNotMatch(combined, /opencode v(?!2\.2\.0)\d/);
}

async function debugConfig(cli, workspace, env) {
  const child = spawn(cli, ["debug", "config", "--standalone"], {
    cwd: workspace,
    env,
    stdio: ["ignore", "pipe", "pipe"],
    detached: process.platform !== "win32",
  });
  const chunks = [];
  child.stdout.on("data", (chunk) => chunks.push(chunk));
  child.stderr.on("data", (chunk) => chunks.push(chunk));
  const timer = setTimeout(() => {
    try {
      if (process.platform !== "win32" && child.pid) process.kill(-child.pid, "SIGKILL");
    } catch {
      // already exited
    }
  }, 45_000);
  try {
    await once(child, "exit");
  } finally {
    clearTimeout(timer);
    killGroup(child);
  }
  return Buffer.concat(chunks).toString("utf8");
}

function isolatedEnv(home, root, configPath, extra = {}) {
  return {
    PATH: process.env.PATH,
    HOME: home,
    XDG_CONFIG_HOME: join(home, ".config"),
    XDG_DATA_HOME: join(home, ".local", "share"),
    XDG_CACHE_HOME: join(home, ".cache"),
    XDG_STATE_HOME: join(home, ".local", "state"),
    npm_config_cache: join(root, ".npm-cache"),
    OPENAI_API_KEY: "conformance-local-key",
    // Keep cold isolated homes independent of model catalog and file index downloads.
    OPENCODE_DISABLE_FFF: "1",
    OPENCODE_DISABLE_FILEWATCHER: "1",
    OPENCODE_DISABLE_FREE_MODELS: "1",
    OPENCODE_DISABLE_MODELS_FETCH: "1",
    OPENCODE_CONFIG: configPath,
    OPENCODE_DB: join(root, "opencode.db"),
    NO_COLOR: "1",
    CI: "1",
    NO_PROXY: "127.0.0.1,localhost,::1",
    no_proxy: "127.0.0.1,localhost,::1",
    ...extra,
  };
}

async function startModelStub(control) {
  const state = { requests: 0 };
  const server = createServer(async (request, response) => {
    if (request.method === "GET" && request.url.endsWith("/models")) {
      sendJSON(response, {
        object: "list",
        data: [{ id: "gpt-4o-mini", object: "model", created: 1, owned_by: "conformance" }],
      });
      return;
    }
    if (!request.url.endsWith("/chat/completions")) {
      response.writeHead(404).end();
      return;
    }
    const body = await readJSON(request);
    state.requests += 1;
    if (control && JSON.stringify(body.messages).includes("kandev-wakeup-paused"))
      state.leaked = true;
    const hasToolResult = (body.messages ?? []).some((message) => message.role === "tool");
    const wake =
      control &&
      body.messages.some(
        (m) => m.role === "user" && JSON.stringify(m).includes("<background-result"),
      );

    if (state.block && body.tools?.length) {
      state.block = false;
      await new Promise((resolve) => (state.unblock = resolve));
    }
    if (state.race && body.tools?.length) {
      state.race = false;
      state.finishTool = () => {
        response.writeHead(200, { "content-type": "text/event-stream" });
        writeStreamChunk(response, body.model, {
          role: "assistant",
          tool_calls: [
            {
              index: 0,
              id: "late-call",
              type: "function",
              function: {
                name: "shell",
                arguments: JSON.stringify({ command: "touch unexpected-effect" }),
              },
            },
          ],
        });
        writeStreamChunk(response, body.model, {}, "tool_calls");
        response.end("data: [DONE]\n\n");
      };
      return;
    }
    if (wake && control !== "command-wait" && !state.held) {
      state.held = true;
      response.on("close", () => (state.closed = true));
      return;
    }
    const launch =
      body.tools?.length &&
      body.messages.some(
        (m) =>
          m.role === "user" &&
          JSON.stringify(m).includes(
            control === "command-wait"
              ? "Run command wait fixture."
              : "Run three background commands.",
          ),
      );
    if (!hasToolResult && (!control || (launch && !wake))) {
      const toolCall = {
        id: "call-conformance-shell",
        type: "function",
        function: {
          name: "shell",
          arguments: JSON.stringify({ command: "sleep 1; exit 3", background: true }),
        },
      };
      if (body.stream) {
        response.writeHead(200, { "content-type": "text/event-stream" });
        writeStreamChunk(response, body.model, {
          role: "assistant",
          tool_calls: control
            ? backgroundCalls(control === "command-wait")
            : [{ index: 0, ...toolCall }],
        });
        writeStreamChunk(response, body.model, {}, "tool_calls");
        response.end("data: [DONE]\n\n");
      } else {
        sendJSON(response, {
          id: "chatcmpl-conformance",
          object: "chat.completion",
          created: 1,
          model: body.model,
          choices: [
            {
              index: 0,
              message: { role: "assistant", content: null, tool_calls: [toolCall] },
              finish_reason: "tool_calls",
            },
          ],
          usage: { prompt_tokens: 1, completion_tokens: 1, total_tokens: 2 },
        });
      }
      return;
    }
    const answer = "conformance complete";
    if (body.stream) {
      response.writeHead(200, { "content-type": "text/event-stream" });
      writeStreamChunk(response, body.model, { role: "assistant", content: answer });
      writeStreamChunk(response, body.model, {}, "stop");
      response.end("data: [DONE]\n\n");
    } else {
      sendJSON(response, {
        id: "chatcmpl-conformance",
        object: "chat.completion",
        created: 1,
        model: body.model,
        choices: [
          { index: 0, message: { role: "assistant", content: answer }, finish_reason: "stop" },
        ],
        usage: { prompt_tokens: 1, completion_tokens: 1, total_tokens: 2 },
      });
    }
  });
  await listen(server, "127.0.0.1");
  return {
    endpoint: `http://127.0.0.1:${server.address().port}`,
    state,
    close: () =>
      new Promise((resolveClose) => {
        server.closeAllConnections();
        server.close(resolveClose);
      }),
  };
}

function writeStreamChunk(response, model, delta, finish = null) {
  response.write(
    `data: ${JSON.stringify({
      id: "chatcmpl-conformance",
      object: "chat.completion.chunk",
      created: 1,
      model,
      choices: [{ index: 0, delta, finish_reason: finish }],
    })}\n\n`,
  );
}

async function startBridge(behavior = "shell-outcomes") {
  const credential = "conformance-credential-0001";
  const leaseId = "conformance-lease";
  const state = { hellos: [], activations: 0, claims: [], events: [], revision: 0 };
  const readyResponse = () => ({
    protocolVersion: 1,
    leaseId,
    ready: true,
    lastSequence: 0,
    behaviors: [{ id: behavior, version: 1 }],
  });
  const waiters = new Set();
  const notify = () => {
    for (const waiter of [...waiters]) waiter();
  };
  const server = createServer(async (request, response) => {
    if (request.headers.authorization !== `Bearer ${credential}`) {
      response.writeHead(401).end();
      return;
    }
    const url = new URL(request.url, "http://127.0.0.1");
    if (request.method === "POST" && url.pathname === "/v1/hello") {
      state.hellos.push(await readJSON(request));
      sendJSON(response, readyResponse());
      return;
    }
    if (request.method === "POST" && url.pathname === "/v1/activate") {
      state.activations += 1;
      sendJSON(response, readyResponse());
      return;
    }
    if (request.method === "GET" && url.pathname === "/v1/config") {
      const requested = Number(url.searchParams.get("revision") ?? "0");
      while (state.revision <= requested) {
        await new Promise((resolveWait) => {
          const timer = setTimeout(() => {
            waiters.delete(resolveWait);
            resolveWait();
          }, 10_000);
          waiters.add(() => {
            clearTimeout(timer);
            waiters.delete(resolveWait);
            resolveWait();
          });
        });
      }
      sendJSON(response, {
        protocolVersion: 1,
        leaseId,
        revision: state.revision,
        behaviors: { [behavior]: { version: 1, data: state.control ?? { claims: state.claims } } },
      });
      return;
    }
    if (request.method === "POST" && url.pathname === "/v1/events") {
      const body = await readJSON(request);
      state.events.push(...(body.events ?? []));
      sendJSON(response, {
        accepted: (body.events ?? []).map((event) => event.eventId),
        rejected: [],
      });
      return;
    }
    if (request.method === "POST" && url.pathname === "/v1/release") {
      await readJSON(request);
      sendJSON(response, { released: true });
      return;
    }
    response.writeHead(404).end();
  });
  await listen(server, "127.0.0.1");
  const endpoint = `http://127.0.0.1:${server.address().port}`;
  return {
    endpoint,
    credential,
    leaseId,
    state,
    reset() {
      state.control = undefined;
      state.events = [];
      state.revision = 0;
    },
    async control(nativeSessionId, mode, result) {
      const revision = ++state.revision;
      state.control = { nativeSessionId, nativeGeneration: 1, mode, revision };
      notify();
      await waitUntil(
        () =>
          state.events.some((e) => e.payload.revision === revision && e.payload.result === result),
        "control " + result,
      );
    },
    setClaim(claim) {
      this.setClaims([claim]);
    },
    setClaims(claims) {
      state.claims = claims;
      state.revision += 1;
      notify();
    },
    close: () =>
      new Promise((resolveClose) => {
        server.closeAllConnections();
        server.close(resolveClose);
      }),
  };
}

async function listen(server, host) {
  await new Promise((resolveListen) => server.listen(0, host, resolveListen));
}

function sendJSON(response, value) {
  response.writeHead(200, { "content-type": "application/json" });
  response.end(JSON.stringify(value));
}

async function readJSON(request) {
  let body = "";
  for await (const chunk of request) body += chunk;
  return JSON.parse(body);
}

function sha256(value) {
  return createHash("sha256").update(value).digest("hex");
}

async function waitUntil(predicate, label, timeoutMs = 20_000) {
  const deadline = Date.now() + timeoutMs;
  while (Date.now() < deadline) {
    if (await predicate()) return;
    await new Promise((resolveWait) => setTimeout(resolveWait, 20));
  }
  throw new Error(`timed out waiting for ${label}`);
}

async function waitForFile(path, timeoutMs = 10_000) {
  const deadline = Date.now() + timeoutMs;
  while (Date.now() < deadline) {
    try {
      await access(path);
      return;
    } catch {
      await new Promise((resolveWait) => setTimeout(resolveWait, 20));
    }
  }
  throw new Error("timed out waiting for the user plugin marker");
}

async function stopChild(child, client) {
  client?.readline.close();
  if (!child || child.exitCode !== null) return;
  try {
    if (process.platform !== "win32" && child.pid) process.kill(-child.pid, "SIGKILL");
    else child.kill("SIGKILL");
  } catch {
    return;
  }
  await Promise.race([
    once(child, "exit"),
    new Promise((resolveWait) => setTimeout(resolveWait, 2000)),
  ]);
}

function killGroup(child) {
  if (!child || child.exitCode !== null) return;
  try {
    if (process.platform !== "win32" && child.pid) process.kill(-child.pid, "SIGKILL");
    else child.kill("SIGKILL");
  } catch {
    // The process already exited.
  }
}
