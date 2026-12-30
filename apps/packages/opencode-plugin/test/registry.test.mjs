import assert from "node:assert/strict";
import { test } from "node:test";

import {
  productionBehaviors,
  behaviorRefs,
  supportsContextWindow,
  supportsScheduledTurns,
} from "../src/behaviors/registry.ts";
import {
  CONTEXT_WINDOW_BEHAVIOR,
  CONTEXT_WINDOW_VERSION,
  SCHEDULED_TURNS_BEHAVIOR,
  SCHEDULED_TURNS_VERSION,
  SHELL_OUTCOMES_BEHAVIOR,
  SHELL_OUTCOMES_VERSION,
} from "../src/protocol.ts";

test("production registry exposes the approved shell, scheduled and context behaviors", () => {
  const behaviors = productionBehaviors("2.5.1");
  assert.deepEqual(behaviorRefs(behaviors), [
    { id: SHELL_OUTCOMES_BEHAVIOR, version: SHELL_OUTCOMES_VERSION },
    { id: SCHEDULED_TURNS_BEHAVIOR, version: SCHEDULED_TURNS_VERSION },
    { id: CONTEXT_WINDOW_BEHAVIOR, version: CONTEXT_WINDOW_VERSION },
  ]);
});

test("older eligible runtimes keep only shell outcomes", () => {
  assert.equal(supportsScheduledTurns("2.2.0"), false);
  assert.equal(supportsScheduledTurns("2.4.2"), false);
  assert.equal(supportsScheduledTurns("2.5.0"), false);
  assert.equal(supportsScheduledTurns("2.5.1"), true);
  assert.equal(supportsScheduledTurns("2.10.0"), true);
  assert.equal(supportsScheduledTurns("3.0.0"), false);
  assert.equal(supportsScheduledTurns("2.5.1-beta.1"), false);
  assert.equal(supportsContextWindow("2.2.0"), false);
  assert.equal(supportsContextWindow("2.4.2"), false);
  assert.equal(supportsContextWindow("2.5.0"), false);
  assert.equal(supportsContextWindow("2.5.1"), true);
  assert.equal(supportsContextWindow("2.10.0"), true);
  assert.equal(supportsContextWindow("3.0.0"), false);
  assert.equal(supportsContextWindow("2.5.1-beta.1"), false);
  assert.deepEqual(behaviorRefs(productionBehaviors("2.4.2")), [
    { id: SHELL_OUTCOMES_BEHAVIOR, version: SHELL_OUTCOMES_VERSION },
  ]);
});

test("a second compiled behavior needs no core rewrite", () => {
  const testBehavior = {
    id: "test-behavior",
    version: 7,
    eventTypes: ["test.event"],
    start() {},
    configure() {},
    observationKey() {
      return "test-key";
    },
  };
  const refs = behaviorRefs([...productionBehaviors("2.5.1"), testBehavior]);
  assert.deepEqual(refs, [
    { id: SHELL_OUTCOMES_BEHAVIOR, version: 1 },
    { id: SCHEDULED_TURNS_BEHAVIOR, version: 1 },
    { id: CONTEXT_WINDOW_BEHAVIOR, version: 1 },
    { id: "test-behavior", version: 7 },
  ]);
});

test("each production behavior declares required lifecycle methods", () => {
  for (const behavior of productionBehaviors("2.5.1")) {
    assert.equal(typeof behavior.id, "string");
    assert.ok(behavior.version > 0);
    assert.ok(Array.isArray(behavior.eventTypes));
    assert.equal(typeof behavior.start, "function");
    assert.equal(typeof behavior.configure, "function");
  }
});

test("later stable OpenCode releases negotiate command waits when the idle hook registers", async () => {
  const runtime = {
    session: { hook: async () => ({ dispose: async () => {} }) },
  };
  for (const [version, supported] of [
    ["2.6.6", false],
    ["2.6.7", true],
    ["2.7.0", true],
  ]) {
    const shell = productionBehaviors(version, { runtime }).find(
      (behavior) => behavior.id === SHELL_OUTCOMES_BEHAVIOR,
    );
    await shell.prepare(() => {});
    assert.equal(shell.commandWait, supported, version);
    shell.dispose();
  }
});
