import assert from "node:assert/strict";
import { test } from "node:test";

import { startCore } from "../src/core/core.ts";
import { ShellOutcomesBehavior } from "../src/behaviors/shell-outcomes.ts";
import {
  makeContext,
  makeDeferredEventSource,
  makeEventSource,
  startFakeBridge,
} from "./helpers/bridge.mjs";

function claim() {
  return {
    shellId: "shell-1",
    nativeSessionId: "session-1",
    nativeGeneration: 1,
    workId: "shell-1",
    runId: "shell-1",
    sourceCallId: "call-1",
    title: "run tests",
    promptGeneration: 3,
    submissionId: "submission-1",
  };
}

test("core starts the subscription before hello and delivers a claimed fact", async () => {
  const bridge = await startFakeBridge({ claims: [claim()] });
  const events = makeEventSource();
  const context = makeContext({ bootstrapFile: bridge.bootstrapFile, eventSource: events.stream });
  const cleanup = await startCore(context, [new ShellOutcomesBehavior()]);
  try {
    assert.equal(bridge.state.hellos.length, 1);
    await until(() => bridge.state.configPolls.length > 0 && bridge.state.events.length === 0);
    events.push({
      type: "shell.created",
      data: {
        info: { id: "shell-1", metadata: { sessionID: "session-1" }, time: { started: 1000 } },
      },
    });
    events.push({ type: "shell.exited", data: { id: "shell-1", status: "exited", exit: 0 } });
    await until(() => bridge.state.events.length === 1);
    const observation = bridge.state.events[0];
    assert.equal(observation.behaviorId, "shell-outcomes");
    assert.equal(observation.nativeSessionId, "session-1");
    assert.equal(observation.nativeGeneration, 1);
    assert.equal(observation.payload.status, "exited");
    assert.equal(observation.payload.exitCode, 0);
  } finally {
    await cleanup();
    await bridge.close();
  }
});

test("cleanup stops the subscription and no later fact is delivered", async () => {
  const bridge = await startFakeBridge({ claims: [claim()] });
  const events = makeEventSource();
  const context = makeContext({ bootstrapFile: bridge.bootstrapFile, eventSource: events.stream });
  const cleanup = await startCore(context, [new ShellOutcomesBehavior()]);
  await until(() => bridge.state.configPolls.length > 0);
  await cleanup();
  events.push({
    type: "shell.created",
    data: {
      info: { id: "shell-1", metadata: { sessionID: "session-1" }, time: { started: 1000 } },
    },
  });
  events.push({ type: "shell.exited", data: { id: "shell-1", status: "exited", exit: 0 } });
  await new Promise((resolve) => setTimeout(resolve, 100));
  assert.equal(bridge.state.events.length, 0);
  await bridge.close();
});

test("no negotiated behaviors leave the plugin unavailable", async () => {
  const bridge = await startFakeBridge({ behaviorVersions: {} });
  const events = makeEventSource();
  const context = makeContext({ bootstrapFile: bridge.bootstrapFile, eventSource: events.stream });
  let started = false;
  const testBehavior = {
    id: "test-behavior",
    version: 1,
    eventTypes: ["test.event"],
    start() {
      started = true;
    },
    configure() {},
  };
  try {
    await assert.rejects(() => startCore(context, [testBehavior]), /no_negotiated_behaviors/);
    assert.equal(started, false);
    assert.equal(bridge.state.activations, 0);
  } finally {
    await bridge.close();
  }
});

test("a malformed bootstrap file fails before any request", async () => {
  const bridge = await startFakeBridge();
  const events = makeEventSource();
  const context = makeContext({ bootstrapFile: bridge.bootstrapFile, eventSource: events.stream });
  context.options = { bootstrapFile: bridge.bootstrapFile };
  const { chmod } = await import("node:fs/promises");
  await chmod(bridge.bootstrapFile, 0o644);
  await assert.rejects(() => startCore(context, [new ShellOutcomesBehavior()]), /bootstrap/);
  await bridge.close();
});

test("a subscription setup failure rejects startup before hello", async () => {
  const bridge = await startFakeBridge();
  const context = makeContext({
    bootstrapFile: bridge.bootstrapFile,
    eventSource: () => {
      throw new Error("subscribe failed");
    },
  });
  try {
    await assert.rejects(
      () => startCore(context, [new ShellOutcomesBehavior()]),
      /subscribe failed/,
    );
    assert.equal(bridge.state.hellos.length, 0);
  } finally {
    await bridge.close();
  }
});

test("an immediately failed first read rejects startup before hello", async () => {
  const bridge = await startFakeBridge();
  const context = makeContext({
    bootstrapFile: bridge.bootstrapFile,
    eventSource: () => ({
      [Symbol.asyncIterator]() {
        return {
          next() {
            return Promise.reject(new Error("first read failed"));
          },
        };
      },
    }),
  });
  try {
    await assert.rejects(
      () => startCore(context, [new ShellOutcomesBehavior()]),
      /first read failed/,
    );
    assert.equal(bridge.state.hellos.length, 0);
  } finally {
    await bridge.close();
  }
});

test("an immediately closed subscription rejects startup before hello", async () => {
  const bridge = await startFakeBridge();
  const context = makeContext({
    bootstrapFile: bridge.bootstrapFile,
    eventSource: () => ({
      [Symbol.asyncIterator]() {
        return {
          next() {
            return Promise.resolve({ value: undefined, done: true });
          },
        };
      },
    }),
  });
  try {
    await assert.rejects(
      () => startCore(context, [new ShellOutcomesBehavior()]),
      /closed during startup/,
    );
    assert.equal(bridge.state.hellos.length, 0);
  } finally {
    await bridge.close();
  }
});

test("a first-read rejection during hello cancels activation and config startup", async () => {
  let releaseHello;
  const holdHello = new Promise((resolve) => {
    releaseHello = resolve;
  });
  const bridge = await startFakeBridge({ holdHello });
  const events = makeDeferredEventSource();
  const context = makeContext({ bootstrapFile: bridge.bootstrapFile, eventSource: events.stream });
  const startup = startCore(context, [new ShellOutcomesBehavior()]);
  try {
    await until(() => bridge.state.hellos.length === 1);
    events.reject(new Error("subscription failed during hello"));
    await assert.rejects(startup, /subscription failed during hello/);
    assert.equal(bridge.state.activations, 0);
    assert.equal(bridge.state.configPolls.length, 0);
  } finally {
    releaseHello();
    await bridge.close();
  }
});

test("a first-read closure during hello cancels activation and config startup", async () => {
  let releaseHello;
  const holdHello = new Promise((resolve) => {
    releaseHello = resolve;
  });
  const bridge = await startFakeBridge({ holdHello });
  const events = makeDeferredEventSource();
  const context = makeContext({ bootstrapFile: bridge.bootstrapFile, eventSource: events.stream });
  const startup = startCore(context, [new ShellOutcomesBehavior()]);
  try {
    await until(() => bridge.state.hellos.length === 1);
    events.close();
    await assert.rejects(startup, /native subscription closed/);
    assert.equal(bridge.state.activations, 0);
    assert.equal(bridge.state.configPolls.length, 0);
  } finally {
    releaseHello();
    await bridge.close();
  }
});

test("activation failure disposes behaviors that already started", async () => {
  const bridge = await startFakeBridge({ failActivate: true });
  const events = makeEventSource();
  const context = makeContext({ bootstrapFile: bridge.bootstrapFile, eventSource: events.stream });
  let disposed = false;
  const behavior = {
    id: "shell-outcomes",
    version: 1,
    eventTypes: ["shell.exited"],
    start() {},
    configure() {},
    observationKey() {
      return "test:key";
    },
    dispose() {
      disposed = true;
    },
  };
  try {
    await assert.rejects(() => startCore(context, [behavior]), /host returned HTTP 503/);
    assert.equal(bridge.state.activations, 1);
    assert.equal(bridge.state.configPolls.length, 0);
    assert.equal(disposed, true);
  } finally {
    await bridge.close();
  }
});

test("hello reports the selected launch version", async () => {
  const bridge = await startFakeBridge({ claims: [claim()] });
  const events = makeEventSource();
  const context = makeContext({
    bootstrapFile: bridge.bootstrapFile,
    eventSource: events.stream,
    version: "2.4.2",
  });
  const cleanup = await startCore(context, [new ShellOutcomesBehavior()]);
  try {
    assert.equal(bridge.state.hellos[0].runtime.version, "2.4.2");
    assert.equal(bridge.state.activations, 1);
  } finally {
    await cleanup();
    await bridge.close();
  }
});

test("a behavior version mismatch leaves the behavior inactive", async () => {
  const bridge = await startFakeBridge({ behaviorVersions: { "shell-outcomes": 2 } });
  const events = makeEventSource();
  const context = makeContext({ bootstrapFile: bridge.bootstrapFile, eventSource: events.stream });
  try {
    await assert.rejects(
      () => startCore(context, [new ShellOutcomesBehavior()]),
      /no_negotiated_behaviors/,
    );
    const requested = bridge.state.hellos[0].behaviors.find(
      (behavior) => behavior.id === "shell-outcomes",
    );
    assert.equal(requested.version, 1);
    assert.equal(bridge.state.activations, 0);
    assert.equal(bridge.state.events.length, 0);
  } finally {
    await bridge.close();
  }
});

test("a behavior is offered only after it prepares, and is disposed when unused", async () => {
  const bridge = await startFakeBridge({ behaviorVersions: { "shell-outcomes": 2 } });
  const events = makeEventSource();
  const context = makeContext({ bootstrapFile: bridge.bootstrapFile, eventSource: events.stream });
  let disposed = 0;
  const unready = Object.assign(new ShellOutcomesBehavior(), { prepare: async () => false });
  const declined = Object.assign(new ShellOutcomesBehavior(), {
    prepare: async () => true,
    dispose: () => (disposed += 1),
  });
  try {
    await assert.rejects(() => startCore(context, [unready]), /no_negotiated_behaviors/);
    assert.equal(bridge.state.hellos.length, 0);
    await assert.rejects(() => startCore(context, [declined]), /no_negotiated_behaviors/);
    assert.equal(disposed, 1);
  } finally {
    await bridge.close();
  }
});

async function until(predicate, timeoutMs = 3000) {
  const deadline = Date.now() + timeoutMs;
  while (Date.now() < deadline) {
    if (predicate()) return;
    await new Promise((resolve) => setTimeout(resolve, 10));
  }
  throw new Error("condition was not met before the timeout");
}

test("a compiled non-shell behavior negotiates and delivers without core shell branches", async () => {
  const bridge = await startFakeBridge({
    behaviorVersions: { "shell-outcomes": 1, "test-behavior": 7 },
    behaviorConfigs: { "test-behavior": { resource: "r1" } },
  });
  const events = makeEventSource();
  const context = makeContext({ bootstrapFile: bridge.bootstrapFile, eventSource: events.stream });
  class SecondBehavior {
    id = "test-behavior";
    version = 7;
    eventTypes = ["test.event"];
    context;
    config;
    start(context) {
      this.context = context;
    }
    configure(config) {
      this.config = config;
    }
    observationKey(payload) {
      return `test:${payload.resource}`;
    }
    handleEvent(event) {
      if (event.type !== "test.event") return;
      if (event.data.resource !== this.config.data.resource) return;
      this.context.emit(
        { kind: "test.completed", resource: event.data.resource },
        event.data.nativeSessionId,
        event.data.nativeGeneration,
      );
    }
    dispose() {}
  }
  const cleanup = await startCore(context, [new ShellOutcomesBehavior(), new SecondBehavior()]);
  try {
    await until(() => bridge.state.configPolls.length > 0);
    events.push({
      type: "test.event",
      data: { resource: "r1", nativeSessionId: "native-1", nativeGeneration: 2 },
    });
    await until(() => bridge.state.events.length === 1);
    const observation = bridge.state.events[0];
    assert.equal(observation.behaviorId, "test-behavior");
    assert.equal(observation.nativeSessionId, "native-1");
    assert.equal(observation.nativeGeneration, 2);
    assert.deepEqual(observation.payload, { kind: "test.completed", resource: "r1" });
  } finally {
    await cleanup();
    await bridge.close();
  }
});

test("terminal delivery rejection withdraws the shell coverage lease", async () => {
  const bridge = await startFakeBridge({
    claims: [{ ...claim(), waitVersion: 1 }],
    eventResponse: (events) => ({
      accepted: [],
      rejected: events.map(({ eventId }) => ({ eventId, code: "admission_revoked" })),
    }),
  });
  const events = makeEventSource();
  let subscriptionSignal;
  const context = makeContext({
    bootstrapFile: bridge.bootstrapFile,
    eventSource: (signal) => {
      subscriptionSignal = signal;
      return events.stream(signal);
    },
  });
  const runtime = { session: { hook: async () => ({ dispose: async () => {} }) } };
  const cleanup = await startCore(context, [new ShellOutcomesBehavior(runtime)]);
  try {
    await until(() => bridge.state.configPolls.length > 0);
    events.push({
      type: "shell.created",
      data: {
        info: { id: "shell-1", metadata: { sessionID: "session-1" }, time: { started: 1000 } },
      },
    });
    events.push({ type: "shell.exited", data: { id: "shell-1", status: "exited", exit: 0 } });
    await until(() => subscriptionSignal?.aborted);
    assert.equal(bridge.state.events[0].payload.wait, "exited");
  } finally {
    await cleanup();
    await bridge.close();
  }
});
