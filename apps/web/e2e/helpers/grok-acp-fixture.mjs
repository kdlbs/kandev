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

if (binName === "cursor-agent") {
  handleCursorAgent();
} else if (args[0] === "version" && args[1] === "--json") {
  console.log(JSON.stringify({ currentVersion: "2.0.25", channel: "unified" }));
} else if (args[0] === "--version") {
  console.log("2.0.25");
} else if (args[0] === "update" && args[1] === "--check" && args[2] === "--json") {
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
} else if (args[0] === "login") {
  fs.writeFileSync(path.join(root, "login-args.json"), JSON.stringify(args));
  fs.writeFileSync(authFile, "fixture-login");
  console.log("Grok fixture sign-in complete");
} else if (args.includes("agent") && args.includes("stdio")) {
  runGrokACP();
} else {
  // Passthrough PTY launch: record argv and whether project .grok/config.toml exists.
  const configPath = path.join(process.cwd(), ".grok", "config.toml");
  const hasConfigToml = fs.existsSync(configPath);
  fs.appendFileSync(
    path.join(root, "terminal-launches.jsonl"),
    JSON.stringify({
      args,
      cwd: process.cwd(),
      hasConfigToml,
      hasLiteralSecret: hasConfigToml
        ? fs.readFileSync(configPath, "utf8").includes("synthetic-secret-do-not-copy")
        : false,
    }) + "\n",
  );
  console.log(`Grok terminal ready (${args.join(" ")})`);
  process.stdin.resume();
  process.stdin.on("end", () => process.exit(0));
}

function runGrokACP() {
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

  let modelId = "grok-4.7";
  let modeId = "default";
  let reasoningEffort = "high";
  let fast = "false";

  const findModel = (id) => MODELS.find((m) => m.id === id);

  const buildConfigOptions = () => {
    const active = findModel(modelId) ?? MODELS[0];
    const options = [
      {
        type: "select",
        id: "model",
        category: "model",
        name: "Model",
        currentValue: modelId,
        options: MODELS.map((m) => ({ value: m.id, name: m.name })),
      },
      {
        type: "select",
        id: "mode",
        category: "mode",
        name: "Mode",
        currentValue: modeId,
        options: MODES.map((m) => ({ value: m.id, name: m.name })),
      },
    ];
    if (active.efforts.length > 0) {
      options.push({
        type: "select",
        id: "reasoning_effort",
        category: "thought_level",
        name: "Reasoning Effort",
        currentValue: active.efforts.includes(reasoningEffort)
          ? reasoningEffort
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
        currentValue: fast,
        options: [
          { value: "false", name: "Off" },
          { value: "true", name: "On" },
        ],
      });
    }
    return options;
  };

  const buildLegacyModels = () => ({
    currentModelId: modelId,
    availableModels: MODELS.map((m) => ({
      modelId: m.id,
      name: m.name,
      ...(m.efforts.length > 0
        ? {
            _meta: {
              supportsReasoningEffort: true,
              reasoningEffort: m.efforts.includes(reasoningEffort)
                ? reasoningEffort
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
        modes: { currentModeId: modeId, availableModes: MODES },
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
    modelId = nextModel;
    if (info.efforts.length === 0) reasoningEffort = "";
    else if (
      typeof meta?.reasoningEffort === "string" &&
      info.efforts.includes(meta.reasoningEffort)
    )
      reasoningEffort = meta.reasoningEffort;
    else if (!info.efforts.includes(reasoningEffort)) reasoningEffort = info.defaultEffort;
    if (!info.supportsFast) fast = "false";
    return true;
  };

  const lines = readline.createInterface({ input: process.stdin });
  lines.on("line", (line) => {
    const { id, method, params = {} } = JSON.parse(line);
    if (id === undefined) return;
    if (method === "initialize") {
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
      return;
    }
    if (method === "session/new" || method === "session/load") {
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
        for (const item of items) {
          send({
            method: "session/update",
            params: {
              sessionId,
              update: {
                sessionUpdate: "agent_message_chunk",
                content: { type: "text", text: item.reply },
              },
            },
          });
        }
      }
      send({ id, result: buildSessionResult(sessionId) });
      return;
    }
    if (method === "session/set_config_option") {
      const protocolMode = readMode(protocolModeFile, "typed");
      if (protocolMode === "legacy") {
        send({ id, error: { code: -32601, message: "Method not found" } });
        return;
      }
      if (params.configId === "model" && !applyModel(params.value)) {
        send({ id, error: { code: -32602, message: "Unknown model" } });
        return;
      }
      if (params.configId === "mode") modeId = params.value;
      if (params.configId === "reasoning_effort") reasoningEffort = params.value;
      if (params.configId === "fast") fast = params.value;
      send({ id, result: { configOptions: buildConfigOptions() } });
      return;
    }
    if (method === "session/set_model") {
      if (!applyModel(params.modelId, params._meta)) {
        send({ id, error: { code: -32602, message: "Unknown model" } });
        return;
      }
      send({ id, result: {} });
      return;
    }
    if (method === "session/set_mode") {
      modeId = params.modeId;
      send({
        method: "session/update",
        params: {
          sessionId: params.sessionId,
          update: { sessionUpdate: "current_mode_update", currentModeId: modeId },
        },
      });
      send({ id, result: {} });
      return;
    }
    if (method === "session/prompt") {
      const text = params.prompt?.[0]?.text ?? "";
      const reply = `Grok fixture reply: ${modelId} (${modeId})`;
      fs.appendFileSync(
        path.join(root, "turns.jsonl"),
        JSON.stringify({
          args,
          model: modelId,
          mode: modeId,
          reasoningEffort,
          fast,
          text,
        }) + "\n",
      );
      saveHistory(params.sessionId, { text, reply });
      send({
        method: "session/update",
        params: {
          sessionId: params.sessionId,
          update: { sessionUpdate: "agent_message_chunk", content: { type: "text", text: reply } },
        },
      });
      send({ id, result: { stopReason: "end_turn" } });
      return;
    }
    send({ id, result: {} });
  });
}
