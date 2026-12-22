import assert from "node:assert/strict";
import { test } from "node:test";

import { ScheduledTurnsBehavior } from "../src/behaviors/scheduled-turns.ts";
import { startCore } from "../src/core/core.ts";
import { MAX_SCHEDULED_ERROR_BYTES, MAX_SCHEDULED_VALUE_BYTES } from "../src/protocol.ts";
import { makeContext, makeEventSource, startFakeBridge } from "./helpers/bridge.mjs";

const SESSION = "ses_root";
const GENERATION = 3;
const BINDING = { nativeSessionId: SESSION, nativeGeneration: GENERATION };

function harness(binding = BINDING, options = {}) {
  const emitted = [];
  const logs = [];
  const pendingAuto = [];
  let eventId = 0;
  let observationSequence = 0;
  const autoAccept = options.autoAccept ?? true;
  const behavior = new ScheduledTurnsBehavior(options.paused);
  const observationFor = (item) => ({
    eventId: `obs_${++observationSequence}`,
    behaviorId: "scheduled-turns",
    behaviorVersion: 1,
    sequence: observationSequence,
    nativeSessionId: item.nativeSessionId,
    nativeGeneration: item.nativeGeneration,
    payload: item.payload,
  });
  const accept = (item) => {
    behavior.handleDeliveryAccepted?.(observationFor(item));
  };
  const reject = (item, reason = "rejected:invalid_observation") => {
    behavior.handleDeliveryGap?.(observationFor(item), reason);
  };
  const drainAuto = () => {
    while (pendingAuto.length > 0) {
      const item = pendingAuto.shift();
      if (item) accept(item);
    }
  };
  behavior.start({
    signal: new AbortController().signal,
    emit: (payload, nativeSessionId, nativeGeneration) => {
      const item = { payload, nativeSessionId, nativeGeneration };
      emitted.push(item);
      if (autoAccept) pendingAuto.push(item);
    },
    log: (event, fields) => logs.push({ event, fields }),
  });
  if (binding) behavior.configure({ version: 1, data: binding });
  return {
    behavior,
    emitted,
    logs,
    accept,
    reject,
    push(type, data, id = `evt_${++eventId}`) {
      behavior.handleEvent({ id, type, data: { sessionID: SESSION, ...data } });
      if (autoAccept) drainAuto();
    },
  };
}

function automationEnqueue(h, id = "aut_1", run = 1, inboxID = "msg_aut_1_1") {
  h.push("session.inbox.enqueued", {
    inboxID,
    item: {
      type: "user",
      delivery: "steer",
      payload: {
        text: "Scheduled prompt",
        metadata: { automation: { id, name: "Scheduled", run, dueAt: 1, late: false } },
      },
    },
  });
}

function startAutomation(h, id = "aut_1", run = 1, inboxID = "msg_aut_1_1") {
  automationEnqueue(h, id, run, inboxID);
  h.push("session.execution.started", {});
  h.push("session.inbox.delivered", { inboxID });
}

test("an attributed root execution emits ordered text, tool and terminal observations", () => {
  const h = harness();
  startAutomation(h);
  h.push("session.text.started", { assistantMessageID: "msg_assistant", ordinal: 0 });
  h.push("session.text.delta", {
    assistantMessageID: "msg_assistant",
    ordinal: 0,
    delta: "Checking ",
  });
  h.push("session.text.delta", {
    assistantMessageID: "msg_assistant",
    ordinal: 0,
    delta: "CI.",
  });
  h.push("session.text.ended", {
    assistantMessageID: "msg_assistant",
    ordinal: 0,
    text: "Checking CI.",
  });
  h.push("session.tool.input.started", {
    assistantMessageID: "msg_assistant",
    id: "tool_1",
    name: "shell",
  });
  h.push("session.tool.called", {
    assistantMessageID: "msg_assistant",
    id: "tool_1",
    input: { command: "gh pr checks 7" },
    executed: false,
  });
  h.push("session.tool.success", {
    assistantMessageID: "msg_assistant",
    id: "tool_1",
    content: [{ type: "text", text: "queued\n" }],
    metadata: { exit: 0 },
  });
  h.push("session.execution.succeeded", {});

  const payloads = h.emitted.map((item) => item.payload);
  assert.equal(payloads[0].kind, "scheduled.turn.started");
  assert.equal(payloads[0].automationId, "aut_1");
  assert.equal(payloads[0].run, 1);
  assert.deepEqual(
    payloads
      .filter((payload) => payload.kind === "scheduled.text.delta")
      .map((payload) => [payload.offset, payload.delta]),
    [
      [0, "Checking "],
      [9, "CI."],
    ],
  );
  assert.equal(payloads[3].kind, "scheduled.tool.started");
  assert.equal(payloads[3].name, "shell");
  assert.equal(payloads[3].title, "gh pr checks 7");
  assert.equal(payloads[4].kind, "scheduled.tool.completed");
  assert.equal(payloads[4].output, "queued\n");
  assert.equal(payloads.at(-1).kind, "scheduled.turn.completed");
  assert.equal(payloads.at(-1).stopReason, "end_turn");
  for (const emission of h.emitted) {
    assert.equal(emission.nativeSessionId, SESSION);
    assert.equal(emission.nativeGeneration, GENERATION);
    assert.notEqual(h.behavior.observationKey(emission.payload, SESSION, GENERATION), "");
  }
});

test("foreign, child and ordinary client executions never open a scheduled turn", () => {
  const h = harness();
  h.behavior.handleEvent({
    type: "session.execution.started",
    data: { sessionID: "ses_child" },
  });
  h.push("session.inbox.enqueued", {
    inboxID: "msg_user",
    item: { type: "user", payload: { text: "user prompt" }, delivery: "steer" },
  });
  h.push("session.execution.started", {});
  h.push("session.inbox.delivered", { inboxID: "msg_user" });
  h.push("session.text.delta", {
    assistantMessageID: "msg_u",
    ordinal: 0,
    delta: "user answer",
  });
  h.push("session.execution.succeeded", {});
  assert.equal(h.emitted.length, 0);

  // Automation enqueued while an execution is already open and consumed by it.
  automationEnqueue(h, "aut_2", 1, "msg_aut_2_1");
  h.push("session.inbox.delivered", { inboxID: "msg_aut_2_1" });
  h.push("session.execution.succeeded", {});
  assert.equal(h.emitted.length, 0);
});

test("duplicate native events and mirrored tool terminals produce one logical part", () => {
  const h = harness();
  startAutomation(h);
  h.push(
    "session.text.delta",
    { assistantMessageID: "msg_a", ordinal: 0, delta: "One" },
    "evt_text",
  );
  h.push(
    "session.text.delta",
    { assistantMessageID: "msg_a", ordinal: 0, delta: "One" },
    "evt_text",
  );
  h.push("session.tool.input.started", { id: "tool_1", name: "read" });
  h.push("session.tool.called", { id: "tool_1", input: { path: "a" } });
  h.push("session.tool.success", { id: "tool_1", content: [{ type: "text", text: "ok" }] });
  h.push("session.tool.success", { id: "tool_1", content: [{ type: "text", text: "ok" }] });
  h.push("session.execution.succeeded", {});
  h.push("session.execution.succeeded", {});
  const kinds = h.emitted.map((item) => item.payload.kind);
  assert.equal(kinds.filter((kind) => kind === "scheduled.text.delta").length, 1);
  assert.equal(kinds.filter((kind) => kind === "scheduled.tool.completed").length, 1);
  assert.equal(kinds.filter((kind) => kind === "scheduled.turn.completed").length, 1);
});

test("recovered binding signals uncertainty without native events and ignores unverified executions", () => {
  const recovered = {
    ...BINDING,
    recoveredRuns: [{ automationId: "aut_1", run: 1, textOffsets: { "msg_a:0": 9 }, textBytes: 9 }],
  };
  const h = harness(recovered);
  assert.equal(h.emitted.length, 1);
  assert.deepEqual(h.emitted[0].payload, {
    kind: "scheduled.turn.uncertain",
    automationId: "aut_1",
    run: 1,
    reason: "scheduled turn ownership was lost before replay",
  });
  h.behavior.configure({ version: 1, data: recovered });
  assert.equal(h.emitted.length, 1, "unchanged recovered binding must not duplicate uncertainty");

  h.push("session.execution.succeeded", {});
  h.push("session.execution.failed", { error: "boom" });
  h.push("session.execution.interrupted", { reason: "user" });
  h.push("session.text.delta", {
    assistantMessageID: "msg_late",
    ordinal: 0,
    delta: "unverified",
  });
  assert.equal(
    h.emitted.length,
    1,
    "recovered binding must not assign unattributed native events to the open run",
  );
});

test("events are buffered before the root binding arrives and replayed once", () => {
  const h = harness(null);
  startAutomation(h);
  assert.equal(h.emitted.length, 0);
  h.behavior.configure({ version: 1 });
  h.behavior.configure({ version: 1 });
  assert.equal(h.emitted.length, 0, "repeated disabled config must keep the buffer");
  h.behavior.configure({ version: 1, data: BINDING });
  assert.equal(h.emitted.length, 1);
  assert.equal(h.emitted[0].payload.kind, "scheduled.turn.started");
  h.behavior.configure({ version: 1, data: BINDING });
  assert.equal(h.emitted.length, 1, "unchanged config must not duplicate state");
});

test("a replacement binding revokes the previous run and drops stale events", () => {
  const h = harness();
  startAutomation(h);
  const count = h.emitted.length;
  h.behavior.configure({
    version: 1,
    data: { nativeSessionId: SESSION, nativeGeneration: GENERATION + 1 },
  });
  h.push("session.text.delta", {
    assistantMessageID: "msg_a",
    ordinal: 0,
    delta: "late",
  });
  h.push("session.execution.succeeded", {});
  assert.equal(h.emitted.length, count);
  h.behavior.configure({ version: 1, data: BINDING });
  assert.equal(h.emitted.length, count);
});

test("large assistant text is split within bridge limits with stable offsets", () => {
  const h = harness();
  startAutomation(h);
  const text = "é".repeat(9000);
  h.push("session.text.delta", {
    assistantMessageID: "msg_big",
    ordinal: 0,
    delta: text,
  });
  h.push("session.text.ended", {
    assistantMessageID: "msg_big",
    ordinal: 0,
    text,
  });
  const deltas = h.emitted
    .map((item) => item.payload)
    .filter((payload) => payload.kind === "scheduled.text.delta");
  assert.ok(deltas.length > 1);
  assert.equal(deltas.map((payload) => payload.delta).join(""), text);
  let expectedOffset = 0;
  for (const delta of deltas) {
    assert.equal(delta.offset, expectedOffset);
    assert.ok(Buffer.byteLength(delta.delta, "utf8") <= 16 * 1024);
    expectedOffset += Buffer.byteLength(delta.delta, "utf8");
  }
});

test("local reconciliation gaps emit one uncertainty observation without a terminal", () => {
  const h = harness();
  startAutomation(h);
  h.push("session.text.delta", {
    assistantMessageID: "msg_a",
    ordinal: 0,
    delta: "partial",
  });
  h.push("session.text.ended", {
    assistantMessageID: "msg_a",
    ordinal: 0,
    text: "different text",
  });
  const uncertain = h.emitted.filter((item) => item.payload.kind === "scheduled.turn.uncertain");
  assert.equal(uncertain.length, 1);
  assert.equal(uncertain[0].payload.automationId, "aut_1");
  assert.equal(uncertain[0].payload.run, 1);
  assert.match(uncertain[0].payload.reason, /reconciliation/);
  assert.equal(
    h.emitted.some((item) => item.payload.kind.startsWith("scheduled.turn.completed")),
    false,
  );

  h.behavior.handleDeliveryGap(
    {
      eventId: "late",
      behaviorId: "scheduled-turns",
      behaviorVersion: 1,
      sequence: 9,
      nativeSessionId: SESSION,
      nativeGeneration: GENERATION,
      payload: {
        kind: "scheduled.text.delta",
        automationId: "aut_1",
        run: 1,
        assistantMessageId: "msg_a",
        ordinal: 0,
        offset: 7,
        delta: "missing",
      },
    },
    "rejected:invalid_observation",
  );
  assert.equal(
    h.emitted.filter((item) => item.payload.kind === "scheduled.turn.uncertain").length,
    1,
    "one active run reports uncertainty once",
  );
});

test("a completed native run keeps delivery state until pending parts settle", () => {
  const h = harness(BINDING, { autoAccept: false });
  startAutomation(h);
  h.push("session.text.delta", {
    assistantMessageID: "msg_final",
    ordinal: 0,
    delta: "final part",
  });
  h.push("session.execution.succeeded", {});
  assert.deepEqual(
    h.emitted.map((item) => item.payload.kind),
    ["scheduled.turn.started", "scheduled.text.delta"],
    "terminal waits while earlier observations remain outstanding",
  );

  const emittedBeforeRejection = h.emitted.length;
  h.reject(h.emitted[1], "rejected:invalid_observation");
  assert.deepEqual(
    h.emitted.slice(emittedBeforeRejection).map((item) => item.payload.kind),
    ["scheduled.turn.uncertain"],
    "a rejected part marks the completed native run uncertain",
  );
  assert.equal(
    h.emitted.some((item) => item.payload.kind === "scheduled.turn.completed"),
    false,
    "terminal must wait until the uncertainty observation settles",
  );

  h.accept(h.emitted[0]);
  assert.equal(
    h.emitted.some((item) => item.payload.kind === "scheduled.turn.completed"),
    false,
    "accepted start does not release the terminal before uncertainty",
  );
  h.accept(h.emitted[2]);
  assert.deepEqual(h.emitted.at(-1).payload, {
    kind: "scheduled.turn.completed",
    automationId: "aut_1",
    run: 1,
    stopReason: "end_turn",
  });
});

test("a deferred terminal keeps later native events ordered behind it", () => {
  const h = harness(BINDING, { autoAccept: false });
  startAutomation(h);
  h.push("session.text.delta", {
    assistantMessageID: "msg_first",
    ordinal: 0,
    delta: "first",
  });
  h.push("session.execution.succeeded", {});
  automationEnqueue(h, "aut_2", 1, "inbox_second");
  h.push("session.execution.started", {});
  h.push("session.inbox.delivered", { inboxID: "inbox_second" });
  assert.deepEqual(
    h.emitted.map((item) => item.payload.kind),
    ["scheduled.turn.started", "scheduled.text.delta"],
    "next scheduled events wait behind the deferred terminal",
  );
  h.accept(h.emitted[1]);
  h.accept(h.emitted[0]);
  assert.deepEqual(
    h.emitted.map((item) => item.payload.kind),
    [
      "scheduled.turn.started",
      "scheduled.text.delta",
      "scheduled.turn.completed",
      "scheduled.turn.started",
    ],
  );
  assert.equal(h.emitted.at(-1).payload.automationId, "aut_2");
});

test("a lost terminal reports uncertainty until its delivery settles", () => {
  const h = harness(BINDING, { autoAccept: false });
  startAutomation(h);
  h.accept(h.emitted[0]);
  h.push("session.execution.succeeded", {});
  assert.equal(h.emitted.at(-1).payload.kind, "scheduled.turn.completed");
  const terminal = h.emitted.at(-1);
  h.reject(terminal, "retry_exhausted");
  assert.equal(h.emitted.at(-1).payload.kind, "scheduled.turn.uncertain");
  assert.match(h.emitted.at(-1).payload.reason, /retry_exhausted/);
  h.accept(h.emitted.at(-1));
});

test("pending inbox attributions survive more than 128 queued items", () => {
  const h = harness();
  for (let index = 0; index < 140; index += 1) {
    automationEnqueue(h, "aut_many", index + 1, `msg_many_${index + 1}`);
  }
  h.push("session.execution.started", {});
  h.push("session.inbox.delivered", { inboxID: "msg_many_1" });
  assert.deepEqual(h.emitted.at(-1).payload, {
    kind: "scheduled.turn.started",
    automationId: "aut_many",
    run: 1,
    inboxId: "msg_many_1",
  });
});

test("a rejected final text part reaches the host before its terminal", async () => {
  const bridge = await startFakeBridge({
    behaviorVersions: { "scheduled-turns": 1 },
    behaviorConfigs: { "scheduled-turns": BINDING },
    eventResponse: (events) => {
      const rejected = events
        .filter((event) => event.payload.kind === "scheduled.text.delta")
        .map((event) => ({ eventId: event.eventId, code: "invalid_observation" }));
      const rejectedIds = new Set(rejected.map((item) => item.eventId));
      return {
        accepted: events
          .filter((event) => !rejectedIds.has(event.eventId))
          .map((event) => event.eventId),
        rejected,
      };
    },
  });
  const events = makeEventSource();
  const context = makeContext({
    bootstrapFile: bridge.bootstrapFile,
    version: "2.5.1",
    eventSource: events.stream,
  });
  const cleanup = await startCore(context, [new ScheduledTurnsBehavior()]);
  try {
    await until(() => bridge.state.configPolls.length > 0);
    await new Promise((resolve) => setTimeout(resolve, 50));
    events.push({
      id: "e1",
      type: "session.inbox.enqueued",
      data: {
        sessionID: SESSION,
        inboxID: "inbox_1",
        item: {
          type: "user",
          payload: { metadata: { automation: { id: "aut_core", name: "x", run: 1 } } },
        },
      },
    });
    events.push({ id: "e2", type: "session.execution.started", data: { sessionID: SESSION } });
    events.push({
      id: "e3",
      type: "session.inbox.delivered",
      data: { sessionID: SESSION, inboxID: "inbox_1" },
    });
    events.push({
      id: "e4",
      type: "session.text.delta",
      data: { sessionID: SESSION, assistantMessageID: "msg_final", ordinal: 0, delta: "final" },
    });
    events.push({
      id: "e5",
      type: "session.execution.succeeded",
      data: { sessionID: SESSION },
    });
    await until(() =>
      bridge.state.events.some((event) => event.payload.kind === "scheduled.turn.completed"),
    );
    assert.deepEqual(
      bridge.state.events.map((event) => event.payload.kind),
      [
        "scheduled.turn.started",
        "scheduled.text.delta",
        "scheduled.turn.uncertain",
        "scheduled.turn.completed",
      ],
    );
    const uncertaintyRequest = bridge.state.eventRequests.findIndex((request) =>
      request.some((event) => event.payload.kind === "scheduled.turn.uncertain"),
    );
    const terminalRequest = bridge.state.eventRequests.findIndex((request) =>
      request.some((event) => event.payload.kind === "scheduled.turn.completed"),
    );
    assert.ok(uncertaintyRequest >= 0 && terminalRequest > uncertaintyRequest);
    assert.equal(
      bridge.state.eventRequests[terminalRequest].some(
        (event) => event.payload.kind === "scheduled.turn.uncertain",
      ),
      false,
      "terminal must follow the accepted uncertainty in a later request",
    );
  } finally {
    await cleanup();
    await bridge.close();
  }
});

test("stable scheduled identities survive lease and native generation changes", async () => {
  async function collect(leaseId, generation) {
    const binding = { nativeSessionId: SESSION, nativeGeneration: generation };
    const bridge = await startFakeBridge({
      leaseId,
      behaviorVersions: { "scheduled-turns": 1 },
      behaviorConfigs: { "scheduled-turns": binding },
    });
    const events = makeEventSource();
    const context = makeContext({
      bootstrapFile: bridge.bootstrapFile,
      version: "2.5.1",
      eventSource: events.stream,
    });
    const cleanup = await startCore(context, [new ScheduledTurnsBehavior()]);
    try {
      await until(() => bridge.state.configPolls.length > 0);
      await new Promise((resolve) => setTimeout(resolve, 50));
      events.push({
        id: "native-1",
        type: "session.inbox.enqueued",
        data: {
          sessionID: SESSION,
          inboxID: "inbox_1",
          item: {
            type: "user",
            payload: { metadata: { automation: { id: "aut_stable", name: "x", run: 1 } } },
          },
        },
      });
      events.push({
        id: "native-2",
        type: "session.execution.started",
        data: { sessionID: SESSION },
      });
      events.push({
        id: "native-3",
        type: "session.inbox.delivered",
        data: { sessionID: SESSION, inboxID: "inbox_1" },
      });
      events.push({
        id: "native-4",
        type: "session.execution.succeeded",
        data: { sessionID: SESSION },
      });
      await until(() => bridge.state.events.length === 2);
      return bridge.state.events.map((event) => event.eventId);
    } finally {
      await cleanup();
      await bridge.close();
    }
  }
  const first = await collect("lease-first", 3);
  const second = await collect("lease-second", 9);
  assert.deepEqual(first, second);
  assert.equal(
    first.some((id) => id.includes("lease-")),
    false,
  );
});

test("failed and interrupted executions settle with their own terminal reason", () => {
  const failed = harness();
  startAutomation(failed, "aut_fail", 2, "inbox_fail");
  failed.push("session.execution.failed", { error: { type: "provider.error", message: "boom" } });
  assert.deepEqual(failed.emitted.at(-1).payload, {
    kind: "scheduled.turn.failed",
    automationId: "aut_fail",
    run: 2,
    stopReason: "error",
    error: "boom",
  });

  const interrupted = harness();
  startAutomation(interrupted, "aut_stop", 3, "inbox_stop");
  interrupted.push("session.execution.interrupted", { reason: "user" });
  assert.equal(interrupted.emitted.at(-1).payload.kind, "scheduled.turn.interrupted");
  assert.equal(interrupted.emitted.at(-1).payload.reason, "user");
});

test("execution failure errors and interruption reasons fit host UTF-8 limits", () => {
  const failed = harness();
  startAutomation(failed, "aut_fail", 4, "inbox_fail_bounded");
  failed.push("session.execution.failed", {
    error: { type: "provider.error", message: "é".repeat(3000) },
  });
  const failedTerminals = failed.emitted.filter(
    (item) => item.payload.kind === "scheduled.turn.failed",
  );
  assert.equal(failedTerminals.length, 1);
  const error = failedTerminals[0].payload.error;
  assert.ok(Buffer.byteLength(error, "utf8") <= MAX_SCHEDULED_ERROR_BYTES);
  assert.equal(Buffer.from(error, "utf8").toString("utf8"), error);
  assert.ok(error.startsWith("é"));

  const interrupted = harness();
  startAutomation(interrupted, "aut_stop", 5, "inbox_stop_bounded");
  interrupted.push("session.execution.interrupted", { reason: "😀".repeat(1000) });
  const interruptedTerminal = interrupted.emitted.at(-1).payload;
  assert.equal(interruptedTerminal.kind, "scheduled.turn.interrupted");
  assert.ok(Buffer.byteLength(interruptedTerminal.reason, "utf8") <= MAX_SCHEDULED_VALUE_BYTES);
  assert.equal(
    Buffer.from(interruptedTerminal.reason, "utf8").toString("utf8"),
    interruptedTerminal.reason,
  );
  assert.ok(interruptedTerminal.reason.startsWith("😀"));
});

test("core delivers scheduled observations only after the bound config revision", async () => {
  const bridge = await startFakeBridge({
    behaviorVersions: { "shell-outcomes": 1, "scheduled-turns": 1 },
    behaviorConfigs: { "shell-outcomes": { claims: [] }, "scheduled-turns": BINDING },
  });
  const events = makeEventSource();
  const context = makeContext({
    bootstrapFile: bridge.bootstrapFile,
    version: "2.5.1",
    eventSource: events.stream,
  });
  const cleanup = await startCore(context, [new ScheduledTurnsBehavior()]);
  try {
    await until(() => bridge.state.configPolls.length > 0);
    await new Promise((resolve) => setTimeout(resolve, 50));
    events.push({
      id: "e1",
      type: "session.inbox.enqueued",
      data: {
        sessionID: SESSION,
        inboxID: "inbox_1",
        item: {
          type: "user",
          payload: { metadata: { automation: { id: "aut_core", name: "x", run: 1 } } },
        },
      },
    });
    events.push({ id: "e2", type: "session.execution.started", data: { sessionID: SESSION } });
    events.push({
      id: "e3",
      type: "session.inbox.delivered",
      data: { sessionID: SESSION, inboxID: "inbox_1" },
    });
    events.push({
      id: "e4",
      type: "session.execution.succeeded",
      data: { sessionID: SESSION },
    });
    await until(() => bridge.state.events.length === 2);
    assert.deepEqual(
      bridge.state.events.map((event) => event.payload.kind),
      ["scheduled.turn.started", "scheduled.turn.completed"],
    );
  } finally {
    await cleanup();
    await bridge.close();
  }
});

async function until(predicate, timeoutMs = 2000) {
  const deadline = Date.now() + timeoutMs;
  while (Date.now() < deadline) {
    if (predicate()) return;
    await new Promise((resolve) => setTimeout(resolve, 5));
  }
  throw new Error("condition not reached before timeout");
}

test("paused schedule drops only a marked rejection and preserves unrelated failures", () => {
  const h = harness(BINDING, { paused: (id) => id === SESSION });
  startAutomation(h);
  h.push("session.execution.failed", {
    error: { type: "unknown", message: "kandev-wakeup-paused" },
  });
  assert.deepEqual(h.emitted, []);
  startAutomation(h, "aut_2", 2, "msg_2");
  h.push("session.execution.failed", { error: { type: "unknown", message: "real error" } });
  assert.deepEqual(
    h.emitted.map((e) => e.payload.kind),
    ["scheduled.turn.started", "scheduled.turn.failed"],
  );
});
