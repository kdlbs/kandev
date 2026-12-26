import fs from "node:fs";
import path from "node:path";
import readline from "node:readline";

// Deterministic unified Grok 2.x and legacy Cursor CLI fixture.
// Exercises Kandev's real discovery, native update check, login, ACP v1
// (typed configOptions and legacy models/modes), session reload, and PTY launch.
const binName = path.basename(process.argv[1]);
const root = path.dirname(path.dirname(process.argv[1]));
const args = process.argv.slice(2);
const authFile = path.join(root, "authenticated");
const updateModeFile = path.join(root, "update-check-mode");
const protocolModeFile = path.join(root, "protocol-mode");
const sessionsDir = path.join(root, "sessions");
const send = (frame) => process.stdout.write(JSON.stringify({ jsonrpc: "2.0", ...frame }) + "\n");

function readMode(file, fallback) {
  return fs.existsSync(file) ? fs.readFileSync(file, "utf8").trim() || fallback : fallback;
}

function handleCursorAgent() {
  if (args[0] === "--version") {
    console.log("2026.06.04-5fd875e");
    process.exit(0);
  }
  if (args[0] === "version") {
    console.error("unknown command: version");
    process.exit(1);
  }
  if (args[0] === "acp") {
    const lines = readline.createInterface({ input: process.stdin });
    lines.on("line", (line) => {
      const { id, method } = JSON.parse(line);
      if (id === undefined) return;
      if (method === "initialize") {
        send({
          id,
          result: {
            protocolVersion: 1,
            agentInfo: { name: "cursor-agent", version: "2026.06.04-5fd875e" },
            agentCapabilities: { loadSession: true, mcpCapabilities: { http: true, sse: true } },
          },
        });
        return;
      }
      send({ id, error: { code: -32000, message: "Authentication required for legacy Cursor." } });
    });
    return;
  }
  process.exit(1);
}

function checkForUpdate() {
  const mode = readMode(updateModeFile, "fail");
  if (mode === "fail") {
    console.error("network unavailable");
    process.exit(1);
  }
  const latestVersion = mode === "update_available" ? "2.0.30" : "2.0.25";
  console.log(
    JSON.stringify({
      currentVersion: "2.0.25",
      installedVersion: "2.0.25",
      latestVersion,
      updateAvailable: latestVersion !== "2.0.25",
    }),
  );
}

// Passthrough PTY launch: connect to the project MCP servers the way Grok does,
// then record argv and what was reachable.
async function runTerminal() {
  const configPath = path.join(process.cwd(), ".grok", "config.toml");
  const hasConfigToml = fs.existsSync(configPath);
  const config = hasConfigToml ? fs.readFileSync(configPath, "utf8") : "";
  const mcpServers = await Promise.all(parseHttpServers(config).map(discoverTools));
  fs.appendFileSync(
    path.join(root, "terminal-launches.jsonl"),
    JSON.stringify({
      args,
      cwd: process.cwd(),
      hasConfigToml,
      hasLiteralSecret: config.includes("synthetic-secret-do-not-copy"),
      mcpServers,
    }) + "\n",
  );
  console.log(`Grok terminal ready (${args.join(" ")})`);
  process.stdin.resume();
  process.stdin.on("end", () => process.exit(0));
}

// Reads the url and headers entries of the generated config. Values are JSON
// strings holding ${NAME} references into the process environment.
function parseHttpServers(config) {
  return config
    .split(/^\[mcp_servers\./m)
    .slice(1)
    .flatMap((section) => {
      const url = section.match(/^url = (".*")$/m);
      if (!url) return [];
      const table = section.match(/^headers = \{ (.*) \}$/m);
      const headers = [
        ...(table?.[1] ?? "").matchAll(/("(?:[^"\\]|\\.)*") = ("(?:[^"\\]|\\.)*")/g),
      ];
      return [
        {
          name: section.slice(0, section.indexOf("]")),
          url: expand(url[1]),
          headers: Object.fromEntries(
            headers.map(([, key, value]) => [JSON.parse(key), expand(value)]),
          ),
        },
      ];
    });
}

function expand(quoted) {
  return JSON.parse(quoted).replace(/\$\{(\w+)\}/g, (_, name) => process.env[name] ?? "");
}

async function discoverTools({ name, url, headers }) {
  try {
    const session = { ...headers };
    const call = async (method, params, id) => {
      const response = await fetch(url, {
        method: "POST",
        headers: {
          "content-type": "application/json",
          accept: "application/json, text/event-stream",
          ...session,
        },
        body: JSON.stringify({ jsonrpc: "2.0", id, method, params }),
        signal: AbortSignal.timeout(10_000),
      });
      if (!response.ok) throw new Error(`${method}: HTTP ${response.status}`);
      const sessionId = response.headers.get("mcp-session-id");
      if (sessionId) session["mcp-session-id"] = sessionId;
      if (id === undefined) return undefined;
      return readRpcResult(response, id);
    };
    await call(
      "initialize",
      {
        protocolVersion: "2025-03-26",
        capabilities: {},
        clientInfo: { name: "grok-fixture", version: "2.0.25" },
      },
      1,
    );
    await call("notifications/initialized", {});
    const listed = await call("tools/list", {}, 2);
    return { name, tools: listed.tools.map((tool) => tool.name) };
  } catch (error) {
    return { name, tools: [], error: String(error) };
  }
}

// A streamed reply can carry notifications ahead of the response.
async function readRpcResult(response, id) {
  const body = await response.text();
  const messages = body.startsWith("{")
    ? [JSON.parse(body)]
    : body
        .split("\n")
        .filter((line) => line.startsWith("data:"))
        .map((line) => JSON.parse(line.slice("data:".length)));
  const message = messages.find((item) => item.id === id);
  if (!message) throw new Error(`no response for request ${id}`);
  if (message.error) throw new Error(message.error.message);
  return message.result;
}

const MODELS = [
  {
    id: "grok-4.7",
    name: "Grok 4.7",
    efforts: ["low", "medium", "high"],
    defaultEffort: "high",
    supportsFast: true,
  },
  {
    id: "grok-4.5",
    name: "Grok 4.5",
    efforts: ["low", "medium", "high"],
    defaultEffort: "high",
    supportsFast: false,
  },
  {
    id: "composer-2.5",
    name: "Composer 2.5",
    efforts: [],
    defaultEffort: "",
    supportsFast: true,
  },
];
const MODES = [
  { id: "default", name: "Agent" },
  { id: "plan", name: "Plan" },
  { id: "ask", name: "Ask" },
];

const state = { modelId: "grok-4.7", modeId: "default", reasoningEffort: "high", fast: "false" };

const findModel = (id) => MODELS.find((m) => m.id === id);

const buildConfigOptions = () => {
  const active = findModel(state.modelId) ?? MODELS[0];
  const options = [
    {
      type: "select",
      id: "model",
      category: "model",
      name: "Model",
      currentValue: state.modelId,
      options: MODELS.map((m) => ({ value: m.id, name: m.name })),
    },
    {
      type: "select",
      id: "mode",
      category: "mode",
      name: "Mode",
      currentValue: state.modeId,
      options: MODES.map((m) => ({ value: m.id, name: m.name })),
    },
  ];
  if (active.efforts.length > 0) {
    options.push({
      type: "select",
      id: "reasoning_effort",
      category: "thought_level",
      name: "Reasoning Effort",
      currentValue: active.efforts.includes(state.reasoningEffort)
        ? state.reasoningEffort
        : active.defaultEffort,
      options: active.efforts.map((value) => ({
        value,
        name: value[0].toUpperCase() + value.slice(1),
      })),
    });
  }
  if (active.supportsFast) {
    options.push({
      type: "select",
      id: "fast",
      category: "fast",
      name: "Fast",
      currentValue: state.fast,
      options: [
        { value: "false", name: "Off" },
        { value: "true", name: "On" },
      ],
    });
  }
  return options;
};

const buildLegacyModels = () => ({
  currentModelId: state.modelId,
  availableModels: MODELS.map((m) => ({
    modelId: m.id,
    name: m.name,
    ...(m.efforts.length > 0
      ? {
          _meta: {
            supportsReasoningEffort: true,
            reasoningEffort: m.efforts.includes(state.reasoningEffort)
              ? state.reasoningEffort
              : m.defaultEffort,
            reasoningEfforts: m.efforts,
          },
        }
      : {}),
  })),
});

const buildSessionResult = (sessionId) => {
  const protocolMode = readMode(protocolModeFile, "typed");
  if (protocolMode === "legacy") {
    return {
      sessionId,
      models: buildLegacyModels(),
      modes: { currentModeId: state.modeId, availableModes: MODES },
    };
  }
  return { sessionId, configOptions: buildConfigOptions() };
};

const sessionFile = (sessionId) => path.join(sessionsDir, `${sessionId}.json`);
const saveHistory = (sessionId, entry) => {
  fs.mkdirSync(sessionsDir, { recursive: true });
  const file = sessionFile(sessionId);
  const items = fs.existsSync(file) ? JSON.parse(fs.readFileSync(file, "utf8")) : [];
  items.push(entry);
  fs.writeFileSync(file, JSON.stringify(items));
};

const applyModel = (nextModel, meta) => {
  const info = findModel(nextModel);
  if (!info) return false;
  state.modelId = nextModel;
  if (info.efforts.length === 0) state.reasoningEffort = "";
  else if (typeof meta?.reasoningEffort === "string" && info.efforts.includes(meta.reasoningEffort))
    state.reasoningEffort = meta.reasoningEffort;
  else if (!info.efforts.includes(state.reasoningEffort))
    state.reasoningEffort = info.defaultEffort;
  if (!info.supportsFast) state.fast = "false";
  return true;
};

function handleInitialize(id) {
  send({
    id,
    result: {
      protocolVersion: 1,
      // Mirror real unified Grok 2.x: empty agentInfo.version, populated _meta.agentVersion.
      agentInfo: { name: "grok", version: "" },
      _meta: { agentVersion: "2.0.25" },
      agentCapabilities: {
        loadSession: true,
        mcpCapabilities: { http: true, sse: true },
        promptCapabilities: { image: false, audio: false, embeddedContext: false },
      },
    },
  });
}

function sendAgentChunk(sessionId, text) {
  send({
    method: "session/update",
    params: {
      sessionId,
      update: { sessionUpdate: "agent_message_chunk", content: { type: "text", text } },
    },
  });
}

function handleSession(id, params, method) {
  if (!fs.existsSync(authFile)) {
    send({
      id,
      error: {
        code: -32000,
        message: "Authentication required: Run `grok login --device-auth` and try again.",
      },
    });
    return;
  }
  const sessionId = params.sessionId ?? "grok-fixture-session";
  if (method === "session/load" && fs.existsSync(sessionFile(sessionId))) {
    const items = JSON.parse(fs.readFileSync(sessionFile(sessionId), "utf8"));
    for (const item of items) sendAgentChunk(sessionId, item.reply);
  }
  send({ id, result: buildSessionResult(sessionId) });
}

function handleSetConfigOption(id, params) {
  if (readMode(protocolModeFile, "typed") === "legacy") {
    send({ id, error: { code: -32601, message: "Method not found" } });
    return;
  }
  if (params.configId === "model" && !applyModel(params.value)) {
    send({ id, error: { code: -32602, message: "Unknown model" } });
    return;
  }
  if (params.configId === "mode") state.modeId = params.value;
  if (params.configId === "reasoning_effort") state.reasoningEffort = params.value;
  if (params.configId === "fast") state.fast = params.value;
  send({ id, result: { configOptions: buildConfigOptions() } });
}

function handleSetModel(id, params) {
  if (!applyModel(params.modelId, params._meta)) {
    send({ id, error: { code: -32602, message: "Unknown model" } });
    return;
  }
  send({ id, result: {} });
}

function handleSetMode(id, params) {
  state.modeId = params.modeId;
  send({
    method: "session/update",
    params: {
      sessionId: params.sessionId,
      update: { sessionUpdate: "current_mode_update", currentModeId: state.modeId },
    },
  });
  send({ id, result: {} });
}

function handlePrompt(id, params) {
  const text = params.prompt?.[0]?.text ?? "";
  const reply = `Grok fixture reply: ${state.modelId} (${state.modeId})`;
  fs.appendFileSync(
    path.join(root, "turns.jsonl"),
    JSON.stringify({
      args,
      model: state.modelId,
      mode: state.modeId,
      reasoningEffort: state.reasoningEffort,
      fast: state.fast,
      text,
    }) + "\n",
  );
  saveHistory(params.sessionId, { text, reply });
  sendAgentChunk(params.sessionId, reply);
  send({ id, result: { stopReason: "end_turn" } });
}

function runGrokACP() {
  const handlers = {
    initialize: handleInitialize,
    "session/new": handleSession,
    "session/load": handleSession,
    "session/set_config_option": handleSetConfigOption,
    "session/set_model": handleSetModel,
    "session/set_mode": handleSetMode,
    "session/prompt": handlePrompt,
  };
  const lines = readline.createInterface({ input: process.stdin });
  lines.on("line", (line) => {
    const { id, method, params = {} } = JSON.parse(line);
    if (id === undefined) return;
    const handle = handlers[method];
    if (handle) handle(id, params, method);
    else send({ id, result: {} });
  });
}

if (binName === "cursor-agent") {
  handleCursorAgent();
} else if (args[0] === "version" && args[1] === "--json") {
  console.log(JSON.stringify({ currentVersion: "2.0.25", channel: "unified" }));
} else if (args[0] === "--version") {
  console.log("2.0.25");
} else if (args[0] === "update" && args[1] === "--check" && args[2] === "--json") {
  checkForUpdate();
} else if (args[0] === "login") {
  fs.writeFileSync(path.join(root, "login-args.json"), JSON.stringify(args));
  fs.writeFileSync(authFile, "fixture-login");
  console.log("Grok fixture sign-in complete");
} else if (args.includes("agent") && args.includes("stdio")) {
  runGrokACP();
} else {
  await runTerminal();
}
