import assert from "node:assert/strict";
import { test } from "node:test";

import { startCore } from "../src/core/core.ts";
import { Outbox } from "../src/core/outbox.ts";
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

function manualTiming() {
  const state = { now: 0, pending: [], sleeps: [] };
  return {
    state,
    now: () => state.now,
    sleep(ms, signal) {
      return new Promise((resolve) => {
        const entry = {
          ms,
          done: false,
          release() {
            if (entry.done) return;
            entry.done = true;
            signal.removeEventListener("abort", onAbort);
            state.now += ms;
            resolve();
          },
        };
        const onAbort = () => entry.release();
        state.pending.push(entry);
        state.sleeps.push(ms);
        signal.addEventListener("abort", onAbort, { once: true });
      });
    },
    releaseNext() {
      const entry = state.pending.find((item) => !item.done);
      if (!entry) throw new Error("no pending sleep");
      entry.release();
      return entry.ms;
    },
  };
}

function smallObservation(id) {
  return {
    eventId: id,
    behaviorId: "shell-outcomes",
    behaviorVersion: 1,
    sequence: 1,
    nativeSessionId: "session-1",
    nativeGeneration: 1,
    payload: { kind: "shell.terminal", shellId: id, status: "exited", exitCode: 0 },
  };
}

function backoffClock() {
  const state = { now: 0, pending: [] };
  return {
    now: () => state.now,
    pending: state.pending,
    sleep(ms, signal) {
      return new Promise((resolve) => {
        const entry = {
          ms,
          done: false,
          release() {
            if (entry.done) return;
            entry.done = true;
            signal.removeEventListener("abort", onAbort);
            state.now += ms;
            resolve();
          },
        };
        const onAbort = () => entry.release();
        state.pending.push(entry);
        signal.addEventListener("abort", onAbort, { once: true });
      });
    },
    releaseNext() {
      const entry = state.pending.shift();
      if (!entry) throw new Error("no pending backoff");
      entry.release();
      return entry.ms;
    },
  };
}

test("hello and client requests carry instance identity and start from lastSequence", async () => {
  const bridge = await startFakeBridge({
    claims: [claim()],
    helloResponse: () => ({ lastSequence: 7 }),
  });
  const events = makeEventSource();
  const context = makeContext({
    bootstrapFile: bridge.bootstrapFile,
    eventSource: events.stream,
    directory: "/workspace/identity",
  });
  const cleanup = await startCore(context, [new ShellOutcomesBehavior()]);
  try {
    const hello = bridge.state.hellos[0];
    assert.equal(typeof hello.instanceId, "string");
    assert.ok(hello.instanceId.length > 0);
    assert.equal(hello.processId, process.pid);
    assert.equal(hello.directory, "/workspace/identity");
    await until(() => bridge.state.configRequests.length > 0);
    assert.equal(bridge.state.configRequests[0].instanceId, hello.instanceId);
    assert.equal(bridge.state.activateQueries[0].instanceId, hello.instanceId);
    events.push({
      type: "shell.created",
      data: {
        info: { id: "shell-1", metadata: { sessionID: "session-1" }, time: { started: 1000 } },
      },
    });
    events.push({ type: "shell.exited", data: { id: "shell-1", status: "exited", exit: 0 } });
    await until(() => bridge.state.events.length === 1);
    assert.equal(bridge.state.events[0].sequence, 8);
    assert.equal(bridge.state.eventBodies[0].instanceId, hello.instanceId);
    await cleanup();
    assert.equal(bridge.state.releases.length, 1);
    assert.equal(bridge.state.releases[0].instanceId, bridge.state.hellos[0].instanceId);
    await cleanup();
    assert.equal(bridge.state.releases.length, 1);
  } finally {
    await cleanup();
    await bridge.close();
  }
});

test("cleanup ignores release errors", async () => {
  const bridge = await startFakeBridge({ releaseError: "lease_closed" });
  const events = makeEventSource();
  const context = makeContext({
    bootstrapFile: bridge.bootstrapFile,
    eventSource: events.stream,
  });
  const cleanup = await startCore(context, [new ShellOutcomesBehavior()]);
  try {
    await cleanup();
    assert.equal(bridge.state.releases.length, 1);
  } finally {
    await cleanup();
    await bridge.close();
  }
});

test("setup returns during already_active retry and delivers a fact created while waiting", async () => {
  const bridge = await startFakeBridge({
    claims: [claim()],
    helloResponse: (index) => (index === 0 ? { error: "already_active" } : undefined),
  });
  const events = makeEventSource();
  const timing = manualTiming();
  const context = makeContext({
    bootstrapFile: bridge.bootstrapFile,
    eventSource: events.stream,
  });
  const cleanup = await startCore(context, [new ShellOutcomesBehavior()], timing);
  try {
    assert.equal(bridge.state.hellos.length, 1);
    assert.equal(bridge.state.activations, 0);
    assert.equal(timing.state.pending.length, 1);
    events.push({
      type: "shell.created",
      data: {
        info: { id: "shell-1", metadata: { sessionID: "session-1" }, time: { started: 1000 } },
      },
    });
    events.push({ type: "shell.exited", data: { id: "shell-1", status: "exited", exit: 0 } });
    await new Promise((resolve) => setTimeout(resolve, 20));
    timing.releaseNext();
    await until(
      () =>
        bridge.state.hellos.length >= 2 &&
        bridge.state.activations === 1 &&
        bridge.state.events.length === 1,
    );
    assert.equal(bridge.state.hellos[1].instanceId, bridge.state.hellos[0].instanceId);
    assert.equal(bridge.state.hellos[1].processId, process.pid);
    assert.equal(bridge.state.hellos[1].directory, "/workspace/test");
    assert.equal(bridge.state.events.length, 1);
    assert.equal(bridge.state.events[0].payload.exitCode, 0);
  } finally {
    await cleanup();
    await bridge.close();
  }
});

test("already_active retry stops at the 60 second budget", async () => {
  let now = 0;
  const sleeps = [];
  const timing = {
    now: () => now,
    sleep(ms, signal) {
      if (signal.aborted) return Promise.resolve();
      sleeps.push(ms);
      now += ms;
      return Promise.resolve();
    },
  };
  const bridge = await startFakeBridge({
    helloResponse: () => ({ error: "already_active" }),
  });
  const events = makeEventSource();
  const context = makeContext({
    bootstrapFile: bridge.bootstrapFile,
    eventSource: events.stream,
  });
  const cleanup = await startCore(context, [new ShellOutcomesBehavior()], timing);
  try {
    await until(() => sleeps.reduce((total, ms) => total + ms, 0) >= 60_000, 5000);
    await until(() => bridge.state.hellos.length > 1, 2000);
    await new Promise((resolve) => setTimeout(resolve, 100));
    const attempts = bridge.state.hellos.length;
    assert.ok(attempts > 1);
    assert.ok(sleeps.every((ms) => ms > 0 && ms <= 5000));
    assert.equal(
      sleeps.reduce((total, ms) => total + ms, 0),
      60_000,
    );
    await new Promise((resolve) => setTimeout(resolve, 100));
    assert.equal(bridge.state.hellos.length, attempts);
  } finally {
    await cleanup();
    await bridge.close();
  }
});

test("cleanup stops a pending already_active retry without release", async () => {
  const bridge = await startFakeBridge({
    behaviorVersions: { "test-behavior": 1 },
    helloResponse: () => ({ error: "already_active" }),
  });
  const timing = manualTiming();
  let disposed = 0;
  let started = 0;
  const behavior = {
    id: "test-behavior",
    version: 1,
    eventTypes: ["test.event"],
    async prepare() {
      return true;
    },
    start() {
      started += 1;
    },
    configure() {},
    observationKey() {
      return "";
    },
    dispose() {
      disposed += 1;
    },
  };
  const events = makeEventSource();
  const context = makeContext({
    bootstrapFile: bridge.bootstrapFile,
    eventSource: events.stream,
  });
  const cleanup = await startCore(context, [behavior], timing);
  try {
    assert.equal(bridge.state.hellos.length, 1);
    await cleanup();
    assert.equal(bridge.state.releases.length, 0);
    assert.equal(disposed, 1);
    assert.equal(started, 0);
    await new Promise((resolve) => setTimeout(resolve, 50));
    assert.equal(bridge.state.hellos.length, 1);
    await cleanup();
    assert.equal(disposed, 1);
  } finally {
    await cleanup();
    await bridge.close();
  }
});

for (const code of ["instance_mismatch", "lease_mismatch"]) {
  test(`first hello rejection ${code} stops without retry`, async () => {
    const bridge = await startFakeBridge({
      behaviorVersions: { "test-behavior": 1 },
      helloResponse: () => ({ error: code }),
    });
    let disposed = 0;
    const behavior = {
      id: "test-behavior",
      version: 1,
      eventTypes: ["test.event"],
      async prepare() {
        return true;
      },
      start() {},
      configure() {},
      observationKey() {
        return "";
      },
      dispose() {
        disposed += 1;
      },
    };
    const events = makeEventSource();
    const context = makeContext({
      bootstrapFile: bridge.bootstrapFile,
      eventSource: events.stream,
    });
    try {
      await assert.rejects(
        () => startCore(context, [behavior]),
        (error) => error instanceof Error && error.code === code,
      );
      assert.equal(bridge.state.hellos.length, 1);
      assert.equal(bridge.state.activations, 0);
      assert.equal(bridge.state.configPolls.length, 0);
      assert.equal(bridge.state.releases.length, 0);
      assert.equal(disposed, 1);
    } finally {
      await bridge.close();
    }
  });
}

test("instance_superseded config reconnects same instance and keeps behaviors running", async () => {
  let failConfig = false;
  const bridge = await startFakeBridge({
    behaviorVersions: { "test-behavior": 1 },
    behaviorConfigs: { "test-behavior": { ready: true } },
    helloResponse: (index) => ({ lastSequence: index === 0 ? 5 : 2 }),
    configResponse: () => {
      if (!failConfig) return undefined;
      failConfig = false;
      return { error: "instance_superseded" };
    },
  });
  let starts = 0;
  let disposes = 0;
  let configures = 0;
  let behaviorContext;
  const behavior = {
    id: "test-behavior",
    version: 1,
    eventTypes: ["test.event"],
    async prepare() {
      return true;
    },
    start(context) {
      starts += 1;
      behaviorContext = context;
    },
    configure() {
      configures += 1;
    },
    handleEvent(event) {
      if (event.type !== "test.event") return;
      behaviorContext?.emit(
        { kind: "test.completed", value: event.data.value },
        event.data.nativeSessionId,
        event.data.nativeGeneration,
      );
    },
    observationKey(payload) {
      return `test:${payload.value}`;
    },
    dispose() {
      disposes += 1;
    },
  };
  const events = makeEventSource();
  const timing = manualTiming();
  const context = makeContext({
    bootstrapFile: bridge.bootstrapFile,
    eventSource: events.stream,
  });
  const cleanup = await startCore(context, [behavior], timing);
  try {
    await until(
      () =>
        bridge.state.hellos.length === 1 &&
        bridge.state.activations === 1 &&
        bridge.state.configPolls.length >= 2 &&
        timing.state.pending.length > 0,
    );
    assert.equal(starts, 1);
    failConfig = true;
    timing.releaseNext();
    await until(
      () =>
        bridge.state.hellos.length === 2 &&
        bridge.state.activations === 2 &&
        bridge.state.configPolls.filter((revision) => revision === 0).length >= 2,
    );
    assert.equal(bridge.state.hellos[1].instanceId, bridge.state.hellos[0].instanceId);
    assert.equal(starts, 1);
    assert.equal(disposes, 0);
    assert.ok(configures >= 1);
    events.push({
      type: "test.event",
      data: { value: "after", nativeSessionId: "session-1", nativeGeneration: 1 },
    });
    await until(() => bridge.state.events.length === 1);
    assert.equal(bridge.state.events[0].sequence, 6);
    assert.equal(bridge.state.events[0].payload.value, "after");
    assert.equal(starts, 1);
  } finally {
    failConfig = false;
    try {
      await cleanup();
    } finally {
      await bridge.close();
    }
  }
});

test("a rejected instance_superseded reconnect stops without retry or later events", async () => {
  const bridge = await startFakeBridge({
    behaviorVersions: { "test-behavior": 1 },
    behaviorConfigs: { "test-behavior": {} },
    helloResponse: (index) => (index === 1 ? { error: "already_active" } : undefined),
    configResponse: () => ({ error: "instance_superseded" }),
  });
  let starts = 0;
  let disposes = 0;
  const behavior = {
    id: "test-behavior",
    version: 1,
    eventTypes: ["test.event"],
    async prepare() {
      return true;
    },
    start() {
      starts += 1;
    },
    configure() {},
    observationKey() {
      return "";
    },
    dispose() {
      disposes += 1;
    },
  };
  const events = makeEventSource();
  let subscriptionSignal;
  const context = makeContext({
    bootstrapFile: bridge.bootstrapFile,
    eventSource: (signal) => {
      subscriptionSignal = signal;
      return events.stream(signal);
    },
  });
  const cleanup = await startCore(context, [behavior], manualTiming());
  try {
    await until(() => bridge.state.hellos.length === 2 && subscriptionSignal?.aborted);
    await new Promise((resolve) => setTimeout(resolve, 100));
    assert.equal(bridge.state.hellos.length, 2);
    assert.equal(bridge.state.activations, 1);
    assert.equal(starts, 1);
    assert.equal(disposes, 1);
    await cleanup();
    assert.equal(bridge.state.releases.length, 0);
  } finally {
    await cleanup();
    await bridge.close();
  }
});

test("instance_superseded reconnect retries a dropped hello before polling config", async () => {
  let failConfig = true;
  const bridge = await startFakeBridge({
    behaviorVersions: { "test-behavior": 1 },
    behaviorConfigs: { "test-behavior": {} },
    configResponse: () => {
      if (!failConfig) return undefined;
      failConfig = false;
      return { error: "instance_superseded" };
    },
    dropHello: (index) => index === 1,
  });
  let starts = 0;
  const behavior = {
    id: "test-behavior",
    version: 1,
    eventTypes: ["test.event"],
    async prepare() {
      return true;
    },
    start() {
      starts += 1;
    },
    configure() {},
    observationKey() {
      return "";
    },
    dispose() {},
  };
  const events = makeEventSource();
  const timing = manualTiming();
  const context = makeContext({
    bootstrapFile: bridge.bootstrapFile,
    eventSource: events.stream,
  });
  const cleanup = await startCore(context, [behavior], timing);
  try {
    await until(() => bridge.state.hellos.length === 2 && timing.state.pending.length > 0);
    assert.equal(bridge.state.configPolls.length, 1);
    assert.equal(bridge.state.activations, 1);
    assert.equal(timing.state.sleeps.at(-1), 250);
    timing.releaseNext();
    await until(
      () =>
        bridge.state.hellos.length === 3 &&
        bridge.state.activations === 2 &&
        bridge.state.configPolls.filter((revision) => revision === 0).length >= 2,
    );
    assert.equal(starts, 1);
    assert.equal(bridge.state.hellos[2].instanceId, bridge.state.hellos[0].instanceId);
  } finally {
    await cleanup();
    await bridge.close();
  }
});

for (const [path, alreadyActive, hellos] of [
  ["first startup", [1], 2],
  ["startup after already_active", [0, 2], 3],
]) {
  test(`a lost activate reply during ${path} keeps the activated instance`, async () => {
    const bridge = await startFakeBridge({
      behaviorVersions: { "test-behavior": 1 },
      behaviorConfigs: { "test-behavior": {} },
      dropActivate: (index) => index === 0,
      helloResponse: (index) =>
        alreadyActive.includes(index) ? { error: "already_active" } : undefined,
    });
    let disposes = 0;
    const behavior = {
      id: "test-behavior",
      version: 1,
      eventTypes: ["test.event"],
      async prepare() {
        return true;
      },
      start() {},
      configure() {},
      observationKey() {
        return "";
      },
      dispose() {
        disposes += 1;
      },
    };
    const timing = manualTiming();
    const context = makeContext({
      bootstrapFile: bridge.bootstrapFile,
      eventSource: makeEventSource().stream,
    });
    const cleanup = await startCore(context, [behavior], timing);
    try {
      if (alreadyActive.includes(0)) {
        await until(() => timing.state.pending.length > 0);
        timing.releaseNext();
      }
      await until(() => bridge.state.configPolls.length > 0);
      assert.equal(bridge.state.hellos.length, hellos);
      assert.equal(bridge.state.activations, 1);
      assert.equal(disposes, 0);
    } finally {
      await cleanup();
      await bridge.close();
    }
  });
}

test("a reconnect whose activate reply is lost keeps the activated instance", async () => {
  let failConfig = true;
  const bridge = await startFakeBridge({
    behaviorVersions: { "test-behavior": 1 },
    behaviorConfigs: { "test-behavior": {} },
    configResponse: () => {
      if (!failConfig) return undefined;
      failConfig = false;
      return { error: "instance_superseded" };
    },
    // The host commits the activation, so it rejects the next hello.
    dropActivate: (index) => index === 1,
    helloResponse: (index) => (index === 2 ? { error: "already_active" } : undefined),
  });
  let disposes = 0;
  const behavior = {
    id: "test-behavior",
    version: 1,
    eventTypes: ["test.event"],
    async prepare() {
      return true;
    },
    start() {},
    configure() {},
    observationKey() {
      return "";
    },
    dispose() {
      disposes += 1;
    },
  };
  const timing = manualTiming();
  const context = makeContext({
    bootstrapFile: bridge.bootstrapFile,
    eventSource: makeEventSource().stream,
  });
  const cleanup = await startCore(context, [behavior], timing);
  try {
    await until(() => bridge.state.activations === 2 && timing.state.pending.length > 0);
    timing.releaseNext();
    await until(() => bridge.state.configPolls.filter((revision) => revision === 0).length >= 2);
    assert.equal(bridge.state.hellos.length, 3);
    assert.equal(disposes, 0);
  } finally {
    await cleanup();
    await bridge.close();
  }
});

test("instance_superseded reconnect retries a dropped activate before polling config", async () => {
  let failConfig = true;
  const bridge = await startFakeBridge({
    behaviorVersions: { "test-behavior": 1 },
    behaviorConfigs: { "test-behavior": {} },
    configResponse: () => {
      if (!failConfig) return undefined;
      failConfig = false;
      return { error: "instance_superseded" };
    },
    dropActivate: (index) => index === 1,
  });
  let starts = 0;
  const behavior = {
    id: "test-behavior",
    version: 1,
    eventTypes: ["test.event"],
    async prepare() {
      return true;
    },
    start() {
      starts += 1;
    },
    configure() {},
    observationKey() {
      return "";
    },
    dispose() {},
  };
  const events = makeEventSource();
  const timing = manualTiming();
  const context = makeContext({
    bootstrapFile: bridge.bootstrapFile,
    eventSource: events.stream,
  });
  const cleanup = await startCore(context, [behavior], timing);
  try {
    await until(
      () =>
        bridge.state.hellos.length === 2 &&
        bridge.state.activations === 2 &&
        timing.state.pending.length > 0,
    );
    assert.equal(bridge.state.configPolls.length, 1);
    assert.equal(timing.state.sleeps.at(-1), 250);
    timing.releaseNext();
    await until(
      () =>
        bridge.state.hellos.length === 3 &&
        bridge.state.activations === 3 &&
        bridge.state.configPolls.filter((revision) => revision === 0).length >= 2,
    );
    assert.equal(starts, 1);
    assert.equal(bridge.state.hellos[2].instanceId, bridge.state.hellos[0].instanceId);
  } finally {
    await cleanup();
    await bridge.close();
  }
});

test("config loop and reconnect hello use only negotiated behaviors", async () => {
  let failConfig = true;
  const bridge = await startFakeBridge({
    behaviorVersions: { "shell-outcomes": 1 },
    bootstrapBehaviors: [
      { id: "shell-outcomes", version: 1 },
      { id: "not-offered", version: 1 },
    ],
    configResponse: () => {
      if (!failConfig) return undefined;
      failConfig = false;
      return { error: "instance_superseded" };
    },
  });
  let configured = 0;
  let disposed = 0;
  const unoffered = {
    id: "not-offered",
    version: 1,
    eventTypes: ["test.event"],
    async prepare() {
      return true;
    },
    start() {},
    configure() {
      configured += 1;
    },
    observationKey() {
      return "";
    },
    dispose() {
      disposed += 1;
    },
  };
  const events = makeEventSource();
  const context = makeContext({
    bootstrapFile: bridge.bootstrapFile,
    eventSource: events.stream,
  });
  const cleanup = await startCore(context, [new ShellOutcomesBehavior(), unoffered]);
  try {
    await until(
      () =>
        bridge.state.hellos.length === 2 &&
        bridge.state.configPolls.filter((revision) => revision === 0).length >= 2,
    );
    await new Promise((resolve) => setTimeout(resolve, 30));
    assert.equal(configured, 0);
    assert.equal(disposed, 1);
    assert.equal(
      bridge.state.hellos[0].behaviors.some((behavior) => behavior.id === "not-offered"),
      true,
    );
    assert.deepEqual(
      bridge.state.hellos[1].behaviors.map((behavior) => behavior.id),
      ["shell-outcomes"],
    );
  } finally {
    await cleanup();
    await bridge.close();
  }
});

test("outbox retries an instance_superseded rejection through the existing backoff", async () => {
  const clock = backoffClock();
  const gaps = [];
  const accepted = [];
  let sends = 0;
  const outbox = new Outbox({
    signal: new AbortController().signal,
    now: clock.now,
    sleep: clock.sleep,
    random: () => 0,
    log: () => undefined,
    onGap: (observation, reason) => gaps.push({ id: observation.eventId, reason }),
    send: async (events) => {
      sends += 1;
      if (sends === 1) {
        return {
          accepted: [],
          rejected: events.map((event) => ({
            eventId: event.eventId,
            code: "instance_superseded",
          })),
        };
      }
      accepted.push(...events.map((event) => event.eventId));
      return { accepted: events.map((event) => event.eventId), rejected: [] };
    },
  });
  try {
    outbox.enqueue(smallObservation("retry-me"));
    await until(() => sends === 1);
    await new Promise((resolve) => setTimeout(resolve, 20));
    assert.equal(gaps.length, 0);
    assert.equal(clock.pending.length, 1);
    clock.releaseNext();
    await until(() => accepted.length === 1);
    assert.equal(sends, 2);
  } finally {
    await outbox.close();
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
