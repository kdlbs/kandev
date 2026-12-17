import fs from "node:fs";
import path from "node:path";
import readline from "node:readline";
import { randomUUID } from "node:crypto";

// Stand in for both the PATH check and the managed bridge. Never spawn a provider.
const root = path.dirname(path.dirname(process.argv[1]));
if (process.argv.includes("--version")) {
  console.log("0.18.4");
  process.exit(0);
}
const args = process.argv.slice(2);
if (!args.some((arg) => /^zcode-acp-server@\d+\.\d+\.\d+$/.test(arg))) process.exit(1);
const scenario = () => fs.readFileSync(path.join(root, "scenario"), "utf8");
const options = [
  { value: "account:zai-individual-coding-plan\\GLM-5.3-Flash", name: "GLM-5.3-Flash" },
  { value: "account:bigmodel-individual-coding-plan\\GLM-5.3", name: "BigModel › GLM-5.3" },
  { value: "account:zai-individual-coding-plan\\GLM-5.3", name: "Z.ai › GLM-5.3" },
  { value: "account:zai-individual-coding-plan\\GLM-5.4", name: "GLM-5.4" },
  { value: "fixture-local\\editor/sample-v1", name: "Local › editor/sample-v1" },
  { value: "fixture-local\\editor/sample-v2", name: "Local › editor/sample-v2" },
];
let model = options[0].value;
let sessionId;
let cwd;
let pending;
const send = (frame) => process.stdout.write(JSON.stringify({ jsonrpc: "2.0", ...frame }) + "\n");
const record = (event) =>
  fs.appendFileSync(
    path.join(root, "events.jsonl"),
    JSON.stringify({
      sessionId,
      model,
      ...event,
    }) + "\n",
  );
function configOptions() {
  return [
    {
      id: "model",
      category: "model",
      type: "select",
      name: "Model",
      currentValue: model,
      options: scenario() === "missing" ? options.filter((o) => o !== options[2]) : options,
    },
  ];
}
function reply(id, text) {
  send({
    method: "session/update",
    params: {
      sessionId,
      update: {
        sessionUpdate: "agent_message_chunk",
        content: { type: "text", text },
      },
    },
  });
  send({ id, result: { stopReason: "end_turn" } });
}
function prompt(id, params) {
  record({
    method: "prompt",
    cwd,
    mode: process.env.ZCODE_ACP_MODE,
    backend: process.env.ZCODE_ACP_BACKEND,
    args: args.slice(-3),
  });
  if (scenario() === "auth") {
    send({ id, error: { code: -32000, message: "Authentication required. Run zcode login." } });
  } else if (scenario() === "permission") {
    pending = id;
    send({
      id: "approval",
      method: "session/request_permission",
      params: {
        sessionId,
        toolCall: {
          toolCallId: "file-1",
          title: "Write review.txt",
          kind: "edit",
          status: "pending",
          rawInput: { path: "review.txt" },
        },
        options: [
          { optionId: "allow", name: "Allow", kind: "allow_once" },
          { optionId: "deny", name: "Deny", kind: "reject_once" },
        ],
      },
    });
  } else {
    reply(
      id,
      params.prompt.some((block) => block.text?.includes("Second question"))
        ? "Follow-up received"
        : "Task received",
    );
  }
}
function selectModel(id, params) {
  if (
    params.configId !== "model" ||
    !configOptions()[0].options.some((o) => o.value === params.value) ||
    scenario() === "rejected"
  ) {
    send({ id, error: { code: -32602, message: "ZCode rejected the selected model" } });
    return;
  }
  model = params.value;
  record({ method: "selected" });
  send({ id, result: { configOptions: configOptions() } });
}
readline.createInterface({ input: process.stdin }).on("line", (line) => {
  const { id, method, params = {}, result } = JSON.parse(line);
  if (id === undefined) return;
  if (id === "approval") {
    const choice = result?.outcome?.optionId;
    record({ method: "decision", choice });
    if (choice === "allow") fs.writeFileSync(path.join(cwd, "review.txt"), "test");
    reply(pending, choice === "deny" ? "File edit declined" : "File edit permitted");
  } else if (method === "initialize") {
    send({
      id,
      result: {
        protocolVersion: 1,
        agentInfo: {
          name: "zcode-acp-server",
          title: "ZCode",
          version: args.at(-4).split("@").pop(),
        },
        agentCapabilities: {
          loadSession: true,
          sessionCapabilities: { resume: {} },
          mcpCapabilities: { http: true, sse: false },
        },
      },
    });
  } else if (["session/new", "session/load", "session/resume"].includes(method)) {
    sessionId = params.sessionId ?? randomUUID();
    cwd = params.cwd;
    send({ id, result: { sessionId, configOptions: configOptions() } });
  } else if (method === "session/set_config_option") {
    selectModel(id, params);
  } else if (method === "session/prompt") {
    prompt(id, params);
  } else {
    send({ id, error: { code: -32601, message: "Method not found" } });
  }
});
