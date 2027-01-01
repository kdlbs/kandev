import assert from "node:assert/strict";
import { test } from "node:test";

import {
  CONTEXT_MODEL_LOOKUP_RETRY_INITIAL_MS,
  CONTEXT_MODEL_LOOKUP_TIMEOUT_MS,
  ContextWindowBehavior,
} from "../src/behaviors/context-window.ts";
import {
  CONTEXT_WINDOW_BEHAVIOR,
  CONTEXT_WINDOW_BUDGET_MS,
  CONTEXT_WINDOW_VERSION,
  MAX_CONTEXT_BUFFER_EVENTS,
  MAX_CONTEXT_STEP_STARTS,
} from "../src/protocol.ts";

function fakeClock() {
  const state = { now: 0, nextId: 1, timers: [] };
  return {
    now: () => state.now,
    timers: state.timers,
    setTimeout(callback, ms) {
      const id = state.nextId++;
      state.timers.push({ id, due: state.now + Math.max(0, ms), callback, cancelled: false });
      return id;
    },
    clearTimeout(id) {
      const timer = state.timers.find((candidate) => candidate.id === id);
      if (timer) timer.cancelled = true;
    },
    pending() {
      return state.timers.filter((timer) => !timer.cancelled);
    },
    advance(ms) {
      const target = state.now + ms;
      for (;;) {
        const candidates = state.timers
          .filter((timer) => !timer.cancelled && timer.due <= target)
          .sort((left, right) => left.due - right.due || left.id - right.id);
        const next = candidates[0];
        if (!next) break;
        next.cancelled = true;
        state.now = Math.max(state.now, next.due);
        next.callback();
      }
      state.now = target;
      state.timers = state.timers.filter((timer) => !timer.cancelled);
    },
  };
}

async function flush() {
  await Promise.resolve();
  await Promise.resolve();
}

function started(stepId, { sessionId = "session-1", providerId = "openai", modelId = "gpt" } = {}) {
  return {
    type: "session.step.started",
    data: {
      sessionID: sessionId,
      assistantMessageID: stepId,
      model: { id: modelId, providerID: providerId },
    },
  };
}

function ended(
  stepId,
  { sessionId = "session-1", input = 10, output = 5, reasoning = 2, read = 100, write = 20 } = {},
) {
  return {
    type: "session.step.ended",
    data: {
      sessionID: sessionId,
      assistantMessageID: stepId,
      tokens: { input, output, reasoning, cache: { read, write } },
    },
  };
}

function binding(overrides = {}) {
  return { nativeSessionId: "session-1", nativeGeneration: 1, turnId: "1", ...overrides };
}

function harness(options = {}) {
  const clock = options.clock ?? fakeClock();
  const emitted = [];
  const logs = [];
  const lookups = [];
  const lookup =
    options.lookup ??
    (async (providerId, modelId) => {
      lookups.push([providerId, modelId]);
      return options.limit ?? 1000;
    });
  const autoAccept = options.autoAccept ?? true;
  const behavior = new ContextWindowBehavior({
    lookupModelLimit: lookup,
    now: clock.now,
    setTimeout: clock.setTimeout,
    clearTimeout: clock.clearTimeout,
    ...(options.budgetMs === undefined ? {} : { budgetMs: options.budgetMs }),
  });
  behavior.start({
    signal: new AbortController().signal,
    emit(payload, nativeSessionId, nativeGeneration) {
      emitted.push({
        payload,
        nativeSessionId,
        nativeGeneration,
        at: clock.now(),
      });
      if (autoAccept) {
        const index = emitted.length - 1;
        queueMicrotask(() =>
          behavior.handleDeliveryAccepted(observationFrom(emitted, behavior, index)),
        );
      }
    },
    log(event, fields) {
      logs.push([event, fields]);
    },
  });
  if (options.configure !== false) {
    behavior.configure({ version: CONTEXT_WINDOW_VERSION, data: options.binding ?? binding() });
  }
  const send = (event) => behavior.handleEvent(event);
  const step = (id, endOptions = {}, startOptions = {}) => {
    send(started(id, startOptions));
    send(ended(id, endOptions));
  };
  return { behavior, clock, emitted, logs, lookups, send, step };
}

function observationFrom(emitted, behavior, index = 0) {
  const item = emitted[index];
  return {
    eventId: `event-${index}`,
    behaviorId: behavior.id,
    behaviorVersion: behavior.version,
    sequence: index + 1,
    nativeSessionId: item.nativeSessionId,
    nativeGeneration: item.nativeGeneration,
    payload: item.payload,
  };
}

test("first completed step publishes total tokens and model limit immediately", async () => {
  const h = harness();
  h.step("msg-1");
  await flush();
  assert.equal(h.emitted.length, 1);
  assert.deepEqual(h.emitted[0].payload, {
    kind: "context.window",
    turnId: "1",
    stepId: "msg-1",
    stepOrdinal: 1,
    providerId: "openai",
    modelId: "gpt",
    size: 1000,
    used: 137,
  });
  assert.equal(h.emitted[0].nativeSessionId, "session-1");
  assert.equal(h.emitted[0].nativeGeneration, 1);
  assert.equal(h.emitted[0].at, 0);
  assert.deepEqual(Object.keys(h.emitted[0].payload).sort(), [
    "kind",
    "modelId",
    "providerId",
    "size",
    "stepId",
    "stepOrdinal",
    "turnId",
    "used",
  ]);
  assert.equal(h.lookups.length, 1);
});

test("invalid token evidence and limits publish nothing", async () => {
  const h = harness();
  h.send(ended("missing-start"));
  h.step("invalid-negative", { input: -1 });
  h.step("invalid-fraction", { output: 1.5 });
  h.step("invalid-missing-cache");
  h.send({
    type: "session.step.ended",
    data: {
      sessionID: "session-1",
      assistantMessageID: "invalid-missing-cache",
      tokens: { input: 1 },
    },
  });
  h.step("zero-total", { input: 0, output: 0, reasoning: 0, read: 0, write: 0 });
  await flush();
  assert.equal(h.emitted.length, 0);

  const overLimit = harness({ limit: 100 });
  overLimit.step("too-large");
  await flush();
  assert.equal(overLimit.emitted.length, 0);

  let call = 0;
  const recovery = harness({
    lookup: async () => {
      call += 1;
      if (call === 1) return 0;
      return 1000;
    },
  });
  recovery.step("first-invalid");
  await flush();
  assert.equal(recovery.emitted.length, 0);
  recovery.clock.advance(CONTEXT_MODEL_LOOKUP_RETRY_INITIAL_MS);
  recovery.step("second-valid");
  await flush();
  assert.equal(recovery.emitted.length, 1);
  assert.equal(recovery.emitted[0].payload.stepId, "second-valid");
});

test("model lookup failure skips one sample and recovers on the next step", async () => {
  let calls = 0;
  const h = harness({
    lookup: async () => {
      calls += 1;
      if (calls === 1) throw new Error("model catalogue unavailable");
      return 1000;
    },
  });
  h.step("failed-lookup");
  await flush();
  assert.equal(h.emitted.length, 0);
  assert.equal(h.behavior.inflight, undefined);
  h.clock.advance(CONTEXT_MODEL_LOOKUP_RETRY_INITIAL_MS);
  h.step("recovered-lookup");
  await flush();
  assert.equal(h.emitted.length, 1);
  assert.equal(h.emitted[0].payload.stepId, "recovered-lookup");
});

test("100 distinct readings 100 ms apart emit first immediately and latest at ten seconds", async () => {
  const h = harness();
  for (let index = 1; index <= 100; index += 1) {
    h.step(`step-${index}`, { input: index, output: 0, reasoning: 0, read: 0, write: 0 });
    await flush();
    assert.equal(h.clock.pending().length, index === 1 ? 0 : 1);
    if (index < 100) h.clock.advance(100);
  }
  assert.equal(h.emitted.length, 1);
  assert.equal(h.emitted[0].payload.used, 1);
  assert.equal(h.emitted[0].at, 0);
  assert.equal(h.clock.pending()[0].due, 10_000);
  h.clock.advance(10_000);
  assert.equal(h.emitted.length, 2);
  assert.equal(h.emitted[1].payload.used, 100);
  assert.equal(h.emitted[1].at, 10_000);
  assert.equal(h.lookups.length, 1, "model limit lookup is cached within the binding");
  assert.equal(h.clock.pending().length, 0);
});

test("identical readings for one minute produce one emission", async () => {
  const h = harness();
  for (let index = 0; index < 600; index += 1) {
    h.step(`same-${index}`);
    await flush();
    h.clock.advance(100);
  }
  h.clock.advance(60_000);
  assert.equal(h.emitted.length, 1);
  assert.equal(h.emitted[0].at, 0);
});

test("continuous distinct steps for sixty seconds stay within seven emissions", async () => {
  const h = harness();
  for (let index = 1; index <= 599; index += 1) {
    h.step(`continuous-${index}`, { input: index, output: 0, reasoning: 0, read: 0, write: 0 });
    await flush();
    h.clock.advance(100);
  }
  h.clock.advance(1_000);
  assert.equal(h.emitted.length, 7);
  assert.deepEqual(
    h.emitted.map((item) => item.at),
    [0, 10_000, 20_000, 30_000, 40_000, 50_000, 60_000],
  );
  assert.equal(h.clock.pending().length, 0, "no periodic timer remains without pending work");
});

test("stalled acceptance keeps one outstanding and one pending with no catch-up burst", async () => {
  const h = harness({ autoAccept: false });
  h.step("first", { input: 1, output: 0, reasoning: 0, read: 0, write: 0 });
  await flush();
  assert.equal(h.emitted.length, 1);
  const first = observationFrom(h.emitted, h.behavior, 0);
  for (let index = 2; index <= 15; index += 1) {
    h.clock.advance(1_000);
    h.step(`stalled-${index}`, { input: index, output: 0, reasoning: 0, read: 0, write: 0 });
    await flush();
  }
  assert.equal(h.emitted.length, 1, "no emission while acceptance is stalled");
  assert.equal(h.behavior.outstanding?.used, 1);
  assert.equal(h.behavior.candidate?.used, 15);
  h.behavior.handleDeliveryAccepted(first);
  assert.equal(h.emitted.length, 2);
  assert.equal(h.emitted[1].payload.used, 15);
  assert.equal(h.emitted[1].at, 14_000);
  assert.equal(h.clock.pending().length, 0);
  h.behavior.handleDeliveryAccepted(observationFrom(h.emitted, h.behavior, 1));

  h.clock.advance(1_000);
  h.step("after-drain", { input: 30, output: 0, reasoning: 0, read: 0, write: 0 });
  await flush();
  assert.equal(
    h.emitted.length,
    2,
    "next eligible deadline remains ten seconds after the last submission",
  );
  assert.equal(h.clock.pending().length, 1);
  assert.equal(h.clock.pending()[0].due, 24_000);
  h.clock.advance(9_000);
  assert.equal(h.emitted.length, 3);
  assert.equal(h.emitted[2].at, 24_000);
});

test("delivery gap releases the slot and a newer step recovers within the budget", async () => {
  const h = harness({ autoAccept: false });
  h.step("first", { input: 1, output: 0, reasoning: 0, read: 0, write: 0 });
  await flush();
  const first = observationFrom(h.emitted, h.behavior, 0);
  h.clock.advance(2_000);
  h.step("newer", { input: 20, output: 0, reasoning: 0, read: 0, write: 0 });
  await flush();
  assert.equal(h.emitted.length, 1);
  h.behavior.handleDeliveryGap(first, "rejected");
  assert.equal(h.behavior.outstanding, undefined);
  assert.equal(h.emitted.length, 1);
  h.clock.advance(8_000);
  assert.equal(h.emitted.length, 2);
  assert.equal(h.emitted[1].payload.used, 20);
  assert.equal(h.emitted[1].at, 10_000);
});

test("returning to the last accepted value clears pending work and its timer", async () => {
  const h = harness();
  h.step("first", { input: 1, output: 0, reasoning: 0, read: 0, write: 0 });
  await flush();
  const first = observationFrom(h.emitted, h.behavior, 0);
  h.behavior.handleDeliveryAccepted(first);
  h.clock.advance(2_000);
  h.step("changed", { input: 2, output: 0, reasoning: 0, read: 0, write: 0 });
  await flush();
  assert.equal(h.clock.pending().length, 1);
  h.clock.advance(2_000);
  h.step("back", { input: 1, output: 0, reasoning: 0, read: 0, write: 0 });
  await flush();
  assert.equal(h.behavior.candidate, undefined);
  assert.equal(h.clock.pending().length, 0);
  h.clock.advance(20_000);
  assert.equal(h.emitted.length, 1);
});

test("new arrivals do not postpone an existing deadline", async () => {
  const h = harness();
  h.step("first", { input: 1, output: 0, reasoning: 0, read: 0, write: 0 });
  await flush();
  h.clock.advance(3_000);
  h.step("second", { input: 2, output: 0, reasoning: 0, read: 0, write: 0 });
  await flush();
  assert.equal(h.clock.pending()[0].due, 10_000);
  h.clock.advance(3_000);
  h.step("third", { input: 3, output: 0, reasoning: 0, read: 0, write: 0 });
  await flush();
  assert.equal(h.clock.pending()[0].due, 10_000);
  h.clock.advance(4_000);
  assert.equal(h.emitted.length, 2);
  assert.equal(h.emitted[1].payload.used, 3);
  assert.equal(h.emitted[1].at, 10_000);
});

test("child sessions, foreign bindings, and ends without starts are ignored", async () => {
  const h = harness();
  h.step("child", { input: 9 }, { sessionId: "child-session" });
  h.step("other-gen", { input: 9 }, { sessionId: "session-1" });
  await flush();
  assert.equal(h.emitted.length, 1);
  assert.equal(h.emitted[0].payload.stepId, "other-gen");
  h.behavior.configure({
    version: CONTEXT_WINDOW_VERSION,
    data: binding({ nativeGeneration: 2, turnId: "2" }),
  });
  h.send(ended("old-step"));
  await flush();
  assert.equal(h.emitted.length, 1);
});

test("delayed lookup for an obsolete step cannot replace a newer step", async () => {
  let resolveOld;
  let resolveNew;
  const h = harness({
    lookup: (providerId, modelId) => {
      if (modelId === "old-model") {
        return new Promise((resolve) => {
          resolveOld = resolve;
        });
      }
      if (modelId === "new-model") {
        return new Promise((resolve) => {
          resolveNew = resolve;
        });
      }
      return Promise.resolve(1000);
    },
  });
  h.send(started("old-step", { providerId: "openai", modelId: "old-model" }));
  h.send(ended("old-step", { input: 10 }));
  h.clock.advance(100);
  h.send(started("new-step", { providerId: "openai", modelId: "new-model" }));
  h.send(ended("new-step", { input: 20 }));
  resolveNew(1000);
  await flush();
  assert.equal(h.emitted.length, 1);
  assert.equal(h.emitted[0].payload.stepId, "new-step");
  resolveOld(1000);
  await flush();
  assert.equal(h.emitted.length, 1);
  assert.equal(h.emitted[0].payload.stepId, "new-step");
});

test("later ended step wins when one shared lookup finishes after both", async () => {
  let resolveLookup;
  const h = harness({
    lookup: () =>
      new Promise((resolve) => {
        resolveLookup = resolve;
      }),
  });
  h.send(started("first-step"));
  h.send(ended("first-step", { input: 10 }));
  h.clock.advance(100);
  h.send(started("second-step"));
  h.send(ended("second-step", { input: 20, output: 0, reasoning: 0, read: 0, write: 0 }));
  resolveLookup(1000);
  await flush();
  assert.equal(h.emitted.length, 1);
  assert.equal(h.emitted[0].payload.stepId, "second-step");
  assert.equal(h.emitted[0].payload.used, 20);
});

test("model switch invalidates candidates and lookups without resetting the deadline", async () => {
  const lookups = [];
  const h = harness({
    lookup: async (providerId, modelId) => {
      lookups.push([providerId, modelId]);
      return modelId === "first-model" ? 1000 : 2000;
    },
  });
  h.step(
    "first",
    { input: 1, output: 0, reasoning: 0, read: 0, write: 0 },
    { modelId: "first-model" },
  );
  await flush();
  assert.equal(h.emitted.length, 1);
  h.behavior.handleDeliveryAccepted(observationFrom(h.emitted, h.behavior, 0));
  h.clock.advance(2_000);
  h.step(
    "old-pending",
    { input: 2, output: 0, reasoning: 0, read: 0, write: 0 },
    { modelId: "first-model" },
  );
  await flush();
  assert.equal(h.clock.pending().length, 1);
  h.clock.advance(2_000);
  h.send(started("new-model-step", { modelId: "second-model" }));
  assert.equal(h.behavior.candidate, undefined);
  assert.equal(h.clock.pending().length, 0);
  h.send(ended("new-model-step", { input: 3, output: 0, reasoning: 0, read: 0, write: 0 }));
  await flush();
  assert.equal(h.emitted.length, 1);
  assert.equal(h.clock.pending()[0].due, 10_000);
  h.clock.advance(6_000);
  assert.equal(h.emitted.length, 2);
  assert.equal(h.emitted[1].at, 10_000);
  assert.equal(h.emitted[1].payload.modelId, "second-model");
  assert.equal(h.emitted[1].payload.size, 2000);
  assert.deepEqual(lookups, [
    ["openai", "first-model"],
    ["openai", "second-model"],
  ]);
});

test("revoking the binding cancels timers, ignores late callbacks, and reopens on the next turn", async () => {
  const h = harness({ autoAccept: false });
  h.step("first", { input: 1, output: 0, reasoning: 0, read: 0, write: 0 });
  await flush();
  const first = observationFrom(h.emitted, h.behavior, 0);
  h.clock.advance(1_000);
  h.step("pending", { input: 2, output: 0, reasoning: 0, read: 0, write: 0 });
  await flush();
  assert.equal(h.clock.pending().length, 1);
  h.behavior.configure({ version: CONTEXT_WINDOW_VERSION, data: {} });
  assert.equal(h.clock.pending().length, 0);
  h.clock.advance(20_000);
  assert.equal(h.emitted.length, 1);
  h.behavior.handleDeliveryAccepted(first);
  h.behavior.handleDeliveryGap(first, "late");
  assert.equal(h.emitted.length, 1);

  h.behavior.configure({
    version: CONTEXT_WINDOW_VERSION,
    data: binding({ turnId: "2" }),
  });
  h.step("next-turn", { input: 5, output: 0, reasoning: 0, read: 0, write: 0 });
  await flush();
  assert.equal(h.emitted.length, 2);
  assert.equal(h.emitted[1].payload.turnId, "2");
  assert.equal(h.emitted[1].payload.stepOrdinal, 1);
  assert.equal(h.emitted[1].at, 21_000);
});

test("a lookup from an old generation cannot publish into the next turn", async () => {
  let resolveOld;
  const h = harness({
    autoAccept: false,
    lookup: (_providerId, modelId) =>
      modelId === "delayed"
        ? new Promise((resolve) => {
            resolveOld = resolve;
          })
        : Promise.resolve(1000),
  });
  h.send(started("old-step", { modelId: "delayed" }));
  h.send(ended("old-step", { input: 4 }));
  h.behavior.configure({ version: CONTEXT_WINDOW_VERSION, data: {} });
  h.behavior.configure({
    version: CONTEXT_WINDOW_VERSION,
    data: binding({ turnId: "2" }),
  });
  resolveOld(1000);
  await flush();
  assert.equal(h.emitted.length, 0);
  h.step("next-turn", { input: 5, output: 0, reasoning: 0, read: 0, write: 0 });
  await flush();
  assert.equal(h.emitted.length, 1);
  assert.equal(h.emitted[0].payload.turnId, "2");
  assert.equal(h.emitted[0].payload.stepOrdinal, 1);
});

test("startup buffering is bounded and replays only once an active binding arrives", async () => {
  const h = harness({ configure: false });
  const pairs = MAX_CONTEXT_BUFFER_EVENTS / 2 + 1;
  for (let index = 0; index < pairs; index += 1) {
    h.send(started(`buffered-${index}`));
    h.send(ended(`buffered-${index}`, { input: index + 1 }));
  }
  assert.equal(h.emitted.length, 0);
  h.behavior.configure({ version: CONTEXT_WINDOW_VERSION, data: binding() });
  await flush();
  assert.equal(h.emitted.length, 1);
  assert.equal(h.emitted[0].payload.stepId, `buffered-${pairs - 1}`);
  assert.equal(h.clock.pending().length, 0);
});

test("two sessions keep independent publication deadlines on one clock", async () => {
  const clock = fakeClock();
  const first = harness({
    clock,
    binding: binding({ nativeSessionId: "session-a", turnId: "1" }),
    lookup: async () => 1000,
  });
  const second = harness({
    clock,
    binding: binding({ nativeSessionId: "session-b", turnId: "1" }),
    lookup: async () => 1000,
  });
  const stepFor = (h, sessionId, id, used) => {
    h.send(started(id, { sessionId }));
    h.send(ended(id, { sessionId, input: used, output: 0, reasoning: 0, read: 0, write: 0 }));
  };

  stepFor(first, "session-a", "a-1", 1);
  await flush();
  assert.equal(first.emitted.length, 1);
  assert.equal(first.emitted[0].at, 0);

  clock.advance(3_000);
  stepFor(second, "session-b", "b-1", 10);
  await flush();
  assert.equal(second.emitted.length, 1);
  assert.equal(second.emitted[0].at, 3_000);

  clock.advance(1_000);
  stepFor(first, "session-a", "a-2", 2);
  await flush();
  clock.advance(3_000);
  stepFor(second, "session-b", "b-2", 20);
  await flush();

  clock.advance(3_000);
  assert.equal(first.emitted.length, 2, "session-a refreshes at its own ten-second deadline");
  assert.equal(first.emitted[1].at, 10_000);
  assert.equal(second.emitted.length, 1, "session-b deadline is independent");

  clock.advance(3_000);
  assert.equal(second.emitted.length, 2);
  assert.equal(second.emitted[1].at, 13_000);
});

test("a lower valid reading on a later step replaces the published value", async () => {
  const h = harness();
  h.step("high", { input: 500, output: 0, reasoning: 0, read: 0, write: 0 });
  await flush();
  assert.equal(h.emitted.length, 1);
  assert.equal(h.emitted[0].payload.used, 500);
  h.clock.advance(10_000);
  h.step("lower", { input: 100, output: 0, reasoning: 0, read: 0, write: 0 });
  await flush();
  assert.equal(h.emitted.length, 2);
  assert.equal(h.emitted[1].payload.used, 100);
  assert.equal(h.emitted[1].at, 10_000);
});

test("missing model limit skips the sample and recovers on a later step", async () => {
  let calls = 0;
  const h = harness({
    lookup: async () => {
      calls += 1;
      return calls === 1 ? undefined : 1000;
    },
  });
  h.step("missing-limit");
  await flush();
  assert.equal(h.emitted.length, 0);
  h.clock.advance(CONTEXT_MODEL_LOOKUP_RETRY_INITIAL_MS);
  h.step("known-limit");
  await flush();
  assert.equal(h.emitted.length, 1);
  assert.equal(h.emitted[0].payload.stepId, "known-limit");
  assert.equal(h.emitted[0].payload.size, 1000);
  assert.equal(h.lookups.length, 0, "custom lookup records no internal calls");
});

test("revoked binding drops events and the next turn never replays old steps", async () => {
  const h = harness();
  h.step("turn1");
  await flush();
  assert.equal(h.emitted.length, 1);
  h.behavior.configure({ version: CONTEXT_WINDOW_VERSION, data: {} });
  h.step("after-revocation", { input: 666 });
  await flush();
  assert.equal(h.emitted.length, 1);
  h.behavior.configure({
    version: CONTEXT_WINDOW_VERSION,
    data: binding({ turnId: "2" }),
  });
  await flush();
  assert.equal(h.emitted.length, 1);
  assert.equal(h.behavior.pendingStep, undefined);
  assert.equal(h.behavior.candidate, undefined);
  h.step("turn2-first", { input: 10, output: 0, reasoning: 0, read: 0, write: 0 });
  await flush();
  assert.equal(h.emitted.length, 2);
  assert.equal(h.emitted[1].payload.turnId, "2");
  assert.equal(h.emitted[1].payload.stepId, "turn2-first");
  assert.equal(h.emitted[1].payload.stepOrdinal, 1);
});

test("completed native step replays never receive a fresh ordinal", async () => {
  const h = harness();
  for (const [id, input] of [
    ["first", 100],
    ["second", 300],
    ["first", 100],
  ]) {
    h.step(id, { input });
    await flush();
    await flush();
    h.clock.advance(10_000);
  }
  assert.deepEqual(
    h.emitted.map((item) => [item.payload.stepId, item.payload.stepOrdinal, item.payload.used]),
    [
      ["first", 1, 227],
      ["second", 2, 427],
    ],
  );
});

test("seen native step identities stay bounded", async () => {
  const h = harness();
  const total = MAX_CONTEXT_STEP_STARTS + 10;
  for (let index = 0; index < total; index += 1) {
    h.step(`bounded-${index}`, { input: 1, output: 0, reasoning: 0, read: 0, write: 0 });
  }
  await flush();
  assert.equal(h.behavior.seenStepIds.size, MAX_CONTEXT_STEP_STARTS);
  assert.equal(h.behavior.nextStepOrdinal, total);
  const latest = `bounded-${total - 1}`;
  h.step(latest, { input: 2, output: 0, reasoning: 0, read: 0, write: 0 });
  await flush();
  assert.equal(h.behavior.nextStepOrdinal, total);
});

test("latest value equal to the previous accepted sample restores after the outstanding observation is accepted", async () => {
  const h = harness({ autoAccept: false });
  h.step("A");
  await flush();
  assert.equal(h.emitted[0].payload.used, 137);
  h.behavior.handleDeliveryAccepted(observationFrom(h.emitted, h.behavior, 0));
  h.clock.advance(10_000);
  h.step("B", { input: 500 });
  await flush();
  assert.equal(h.emitted.length, 2);
  assert.equal(h.emitted[1].payload.used, 627);
  h.step("A-again");
  await flush();
  h.behavior.handleDeliveryAccepted(observationFrom(h.emitted, h.behavior, 1));
  assert.equal(h.emitted.length, 2);
  h.clock.advance(20_000);
  assert.deepEqual(
    h.emitted.map((item) => [item.at, item.payload.used]),
    [
      [0, 137],
      [10_000, 627],
      [20_000, 137],
    ],
  );
});

test("latest value equal to the previous accepted sample is discarded after a delivery gap", async () => {
  const h = harness({ autoAccept: false });
  h.step("A");
  await flush();
  h.behavior.handleDeliveryAccepted(observationFrom(h.emitted, h.behavior, 0));
  h.clock.advance(10_000);
  h.step("B", { input: 500 });
  await flush();
  h.step("A-again");
  await flush();
  h.behavior.handleDeliveryGap(observationFrom(h.emitted, h.behavior, 1), "rejected");
  assert.equal(h.behavior.outstanding, undefined);
  assert.equal(h.behavior.candidate, undefined);
  assert.equal(h.clock.pending().length, 0);
  h.clock.advance(20_000);
  assert.deepEqual(
    h.emitted.map((item) => [item.at, item.payload.used]),
    [
      [0, 137],
      [10_000, 627],
    ],
  );
});

test("missing model limits back off instead of retrying on every step", async () => {
  let calls = 0;
  const h = harness({
    lookup: async () => {
      calls += 1;
      return undefined;
    },
  });
  for (let index = 0; index < 100; index += 1) {
    h.step(`missing-${index}`);
    await flush();
    h.clock.advance(100);
  }
  assert.ok(calls >= 1);
  assert.ok(calls <= 5, `lookup calls = ${calls}`);
  assert.ok(h.logs.length <= 5, `lookup logs = ${h.logs.length}`);
  assert.equal(h.emitted.length, 0);
  assert.equal(h.behavior.inflight, undefined);
});

test("hung model lookup times out, ignores late results, and recovers after backoff", async () => {
  let completeHung;
  let calls = 0;
  const h = harness({
    lookup: () => {
      calls += 1;
      if (calls === 1) {
        return new Promise((resolve) => {
          completeHung = resolve;
        });
      }
      return Promise.resolve(1000);
    },
  });
  h.step("hung");
  await flush();
  assert.equal(calls, 1);
  assert.equal(h.emitted.length, 0);
  assert.ok(h.behavior.inflight);
  h.clock.advance(CONTEXT_MODEL_LOOKUP_TIMEOUT_MS);
  assert.equal(h.behavior.inflight, undefined);
  assert.equal(h.clock.pending().length, 0);
  h.step("during-backoff");
  await flush();
  assert.equal(calls, 1, "steps during backoff do not invoke lookup");
  completeHung(1000);
  await flush();
  assert.equal(h.emitted.length, 0, "late result from timed-out lookup is ignored");
  h.clock.advance(CONTEXT_MODEL_LOOKUP_RETRY_INITIAL_MS);
  h.step("healthy", { input: 10, output: 0, reasoning: 0, read: 0, write: 0 });
  await flush();
  assert.equal(calls, 2);
  assert.equal(h.emitted.length, 1);
  assert.equal(h.emitted[0].payload.stepId, "healthy");
  assert.equal(h.emitted[0].payload.used, 10);
  assert.equal(h.behavior.inflight, undefined);
  assert.equal(h.clock.pending().length, 0);
});

test("disposing during a lookup clears timers and ignores late results", async () => {
  let complete;
  let calls = 0;
  const h = harness({
    lookup: () => {
      calls += 1;
      return new Promise((resolve) => {
        complete = resolve;
      });
    },
  });
  h.step("pending");
  await flush();
  assert.equal(calls, 1);
  assert.ok(h.clock.pending().length > 0);
  h.behavior.dispose();
  assert.equal(h.clock.pending().length, 0);
  complete(1000);
  await flush();
  assert.equal(h.emitted.length, 0);
  assert.equal(h.behavior.inflight, undefined);
  h.clock.advance(CONTEXT_MODEL_LOOKUP_TIMEOUT_MS * 2);
  assert.equal(calls, 1);
});

test("steps while a lookup is in flight retain only the latest pending work", async () => {
  let resolveLookup;
  let calls = 0;
  const h = harness({
    lookup: () => {
      calls += 1;
      return new Promise((resolve) => {
        resolveLookup = resolve;
      });
    },
  });
  for (let index = 0; index < 20; index += 1) {
    h.step(`pending-${index}`, { input: index + 1 });
    await flush();
    h.clock.advance(100);
  }
  assert.equal(calls, 1);
  assert.equal(h.emitted.length, 0);
  assert.equal(h.behavior.pendingStep.start.stepId, "pending-19");
  resolveLookup(1000);
  await flush();
  assert.equal(h.emitted.length, 1);
  assert.equal(h.emitted[0].payload.stepId, "pending-19");
  assert.equal(h.emitted[0].payload.stepOrdinal, 20);
});

test("synchronous lookup failures also back off before retrying", async () => {
  let calls = 0;
  const h = harness({
    lookup: () => {
      calls += 1;
      if (calls === 1) throw new Error("catalog unavailable");
      return 1000;
    },
  });
  h.step("sync-failure");
  await flush();
  assert.equal(h.emitted.length, 0);
  assert.equal(h.logs.length, 1);
  h.step("still-backoff");
  await flush();
  assert.equal(calls, 1);
  h.clock.advance(CONTEXT_MODEL_LOOKUP_RETRY_INITIAL_MS);
  h.step("sync-recovered", { input: 10, output: 0, reasoning: 0, read: 0, write: 0 });
  await flush();
  assert.equal(calls, 2);
  assert.equal(h.emitted.length, 1);
  assert.equal(h.emitted[0].payload.stepId, "sync-recovered");
});

test("ordered native identities cannot be replayed after bounded identity eviction", async () => {
  for (const count of [64, 65, 100]) {
    for (const crossTurn of [false, true]) {
      const h = harness();
      const sendStep = (index, input = 100 + index) => {
        const created = 1_700_000_000_000 + index * 100;
        h.send({ id: `event-${index}`, created, ...started(`msg-${index}`) });
        h.send({ id: `event-${index}-end`, created, ...ended(`msg-${index}`, { input }) });
      };
      for (let index = 0; index < count; index += 1) {
        sendStep(index);
        await flush();
        h.clock.advance(100);
      }
      h.clock.advance(10_000);
      await flush();
      const before = h.emitted.map((item) => item.payload.used);
      const lastTurn = h.emitted.at(-1).payload.turnId;
      if (crossTurn) {
        h.behavior.configure({ version: CONTEXT_WINDOW_VERSION, data: {} });
        h.behavior.configure({
          version: CONTEXT_WINDOW_VERSION,
          data: binding({ turnId: "2" }),
        });
      }
      sendStep(0);
      await flush();
      h.clock.advance(10_000);
      await flush();
      assert.deepEqual(
        h.emitted.map((item) => item.payload.used),
        before,
        `replayed step must be ignored at count=${count} crossTurn=${crossTurn}`,
      );
      assert.equal(h.emitted.at(-1).payload.turnId, lastTurn);

      sendStep(count, 1);
      await flush();
      h.clock.advance(10_000);
      await flush();
      const latest = h.emitted.at(-1).payload;
      assert.equal(latest.stepId, `msg-${count}`);
      assert.equal(latest.used, 128, "a genuine later lower reading must still publish");
      assert.equal(latest.turnId, crossTurn ? "2" : "1");
      assert.equal(latest.stepOrdinal, crossTurn ? 1 : count + 1);
    }
  }
});

test("events without native ordering metadata are rejected after ordering is established", async () => {
  const h = harness();
  h.send({ id: "ordered-1", created: 1000, ...started("ordered-first") });
  h.send({ id: "ordered-1-end", created: 1000, ...ended("ordered-first") });
  await flush();
  assert.equal(h.emitted.length, 1);
  h.send(started("ambiguous"));
  h.send(ended("ambiguous", { input: 500 }));
  await flush();
  h.clock.advance(10_000);
  await flush();
  assert.equal(h.emitted.length, 1);
});
