import assert from "node:assert/strict";
import { test } from "node:test";

import { ShellOutcomesBehavior } from "../src/behaviors/shell-outcomes.ts";
import { MAX_UNCLAIMED_FACTS } from "../src/protocol.ts";

function claim(overrides = {}) {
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
    ...overrides,
  };
}

function harness() {
  const emitted = [];
  const logs = [];
  const behavior = new ShellOutcomesBehavior();
  behavior.start({
    signal: new AbortController().signal,
    emit: (payload, nativeSessionId, nativeGeneration) => {
      emitted.push({ payload, nativeSessionId, nativeGeneration });
    },
    log: (event, fields) => logs.push({ event, fields }),
  });
  return { behavior, emitted, logs };
}

function created(shellId = "shell-1", sessionID = "session-1") {
  return {
    type: "shell.created",
    data: {
      info: {
        id: shellId,
        status: "running",
        metadata: { sessionID },
        time: { started: 1000 },
      },
    },
  };
}

function exited(shellId, status = "exited", exit) {
  return {
    type: "shell.exited",
    data: { id: shellId, status, ...(exit === undefined ? {} : { exit }) },
  };
}

test("a claimed successful shell emits one completed fact", () => {
  const { behavior, emitted } = harness();
  behavior.configure({ version: 1, data: { claims: [claim()] } });
  behavior.handleEvent(created());
  behavior.handleEvent(exited("shell-1", "exited", 0));
  assert.equal(emitted.length, 1);
  assert.deepEqual(emitted[0].payload, {
    kind: "shell.terminal",
    shellId: "shell-1",
    status: "exited",
    exitCode: 0,
    startedAt: 1000,
    completedAt: emitted[0].payload.completedAt,
  });
  assert.equal(emitted[0].nativeSessionId, "session-1");
  assert.equal(emitted[0].nativeGeneration, 1);
});

test("a nonzero exit and timeout/killed status keep their native facts", () => {
  const { behavior, emitted } = harness();
  behavior.configure({
    version: 1,
    data: {
      claims: [
        claim({ shellId: "nonzero" }),
        claim({ shellId: "timeout" }),
        claim({ shellId: "killed" }),
      ],
    },
  });
  behavior.handleEvent(created("nonzero"));
  behavior.handleEvent(created("timeout"));
  behavior.handleEvent(created("killed"));
  behavior.handleEvent(exited("nonzero", "exited", 3));
  behavior.handleEvent(exited("timeout", "timeout", undefined));
  behavior.handleEvent(exited("killed", "killed", 137));
  assert.deepEqual(
    emitted.map((item) => [item.payload.shellId, item.payload.status, item.payload.exitCode]),
    [
      ["nonzero", "exited", 3],
      ["timeout", "timeout", undefined],
      ["killed", "killed", 137],
    ],
  );
});

// @covers AC-DW-COMMAND-001.3
test("a shell can outlive the ten-minute foreground budget before its claim", (t) => {
  t.mock.timers.enable({ apis: ["Date", "setInterval"], now: 1000 });
  const { behavior, emitted } = harness();
  t.after(() => behavior.dispose());
  behavior.handleEvent(created());
  t.mock.timers.tick(600_000);
  behavior.configure({ version: 1, data: { claims: [claim()] } });
  behavior.handleEvent(exited("shell-1", "exited", 3));
  assert.equal(emitted.length, 1);
  assert.equal(emitted[0].payload.exitCode, 3);
});

test("an early terminal fact is retained until its claim arrives", () => {
  const { behavior, emitted } = harness();
  behavior.handleEvent(created());
  behavior.handleEvent(exited("shell-1", "exited", 0));
  behavior.handleEvent({ type: "shell.deleted", data: { id: "shell-1" } });
  assert.equal(emitted.length, 0);
  behavior.configure({ version: 1, data: { claims: [claim()] } });
  assert.equal(emitted.length, 1);
  behavior.configure({ version: 1, data: { claims: [claim()] } });
  assert.equal(emitted.length, 1, "repeated config must not duplicate the observation");
});

test("an unclaimed foreground shell never emits background work", () => {
  const { behavior, emitted } = harness();
  behavior.handleEvent(created("foreground"));
  behavior.handleEvent(exited("foreground", "exited", 0));
  assert.equal(emitted.length, 0);
});

test("a deleted shell without an exit event remains unknown", () => {
  const { behavior, emitted } = harness();
  behavior.configure({ version: 1, data: { claims: [claim()] } });
  behavior.handleEvent(created());
  behavior.handleEvent({ type: "shell.deleted", data: { id: "shell-1" } });
  assert.equal(emitted.length, 0);
});

test("a claim for a different native session has no effect", () => {
  const { behavior, emitted, logs } = harness();
  behavior.handleEvent(created("shell-1", "session-other"));
  behavior.configure({ version: 1, data: { claims: [claim()] } });
  behavior.handleEvent(exited("shell-1", "exited", 0));
  assert.equal(emitted.length, 0);
  assert.equal(
    logs.some((entry) => entry.event === "claim_session_mismatch"),
    true,
  );
});

test("duplicate exits cannot change a retained outcome or extend its deadline", (t) => {
  t.mock.timers.enable({ apis: ["Date", "setInterval"], now: 1000 });
  const { behavior, emitted } = harness();
  t.after(() => behavior.dispose());
  for (const id of ["claimed", "expired"]) {
    behavior.handleEvent(created(id));
    behavior.handleEvent(exited(id, "exited", 3));
  }
  t.mock.timers.tick(45_000);
  behavior.handleEvent(exited("claimed", "exited", 0));
  behavior.handleEvent(exited("expired", "exited", 3));
  behavior.configure({ version: 1, data: { claims: [claim({ shellId: "claimed" })] } });
  t.mock.timers.tick(30_000);
  behavior.configure({ version: 1, data: { claims: [claim({ shellId: "expired" })] } });
  assert.deepEqual(
    emitted.map((e) => e.payload.exitCode),
    [3],
  );
});

test("reusing a deleted shell ID cannot attach an earlier exit to its replacement", () => {
  const { behavior, emitted } = harness();
  behavior.handleEvent(created());
  behavior.handleEvent(exited("shell-1", "exited", 3));
  behavior.handleEvent({ type: "shell.deleted", data: { id: "shell-1" } });
  const replacement = created();
  replacement.data.info.time.started = 5000;
  behavior.handleEvent(replacement);
  behavior.configure({ version: 1, data: { claims: [claim()] } });
  behavior.handleEvent(exited("shell-1", "exited", 0));
  assert.equal(emitted.length, 0);
});

test("evicting a live shell under pressure cannot invent an outcome or leak its ID", () => {
  const { behavior, emitted, logs } = harness();
  behavior.handleEvent(created("sensitive-id"));
  for (let i = 0; i < MAX_UNCLAIMED_FACTS; i++) behavior.handleEvent(created("other-" + i));
  behavior.configure({ version: 1, data: { claims: [claim({ shellId: "sensitive-id" })] } });
  behavior.handleEvent(exited("sensitive-id", "exited", 0));
  assert.equal(emitted.length, 0);
  assert.deepEqual(logs, [{ event: "unclaimed_fact_gap", fields: undefined }]);
});

test("a claim refresh cannot transfer a shell to another generation", () => {
  for (const exitFirst of [true, false]) {
    const { behavior, emitted } = harness();
    behavior.handleEvent(created());
    behavior.configure({ version: 1, data: { claims: [claim()] } });
    if (exitFirst) behavior.handleEvent(exited("shell-1", "exited", 0));
    behavior.configure({ version: 1, data: { claims: [] } });
    behavior.configure({ version: 1, data: { claims: [claim({ nativeGeneration: 2 })] } });
    if (!exitFirst) behavior.handleEvent(exited("shell-1", "exited", 0));
    assert.deepEqual(
      emitted.map((e) => e.nativeGeneration),
      exitFirst ? [1] : [],
    );
  }
});

test("only exact root delivery consumes a notice, cancellation is final", async (t) => {
  t.mock.timers.enable({ apis: ["Date"], now: 1000 });
  for (const result of ["cancelled", "delivered"]) {
    const events = [];
    let snapshot;
    const behavior = new ShellOutcomesBehavior({
      session: {
        hook: async (_, fn) => {
          snapshot = fn;
          return { dispose: async () => {} };
        },
      },
    });
    await behavior.prepare(() => {});
    behavior.start({ emit: (p) => events.push(p.wait), log: () => {} });
    behavior.configure({
      version: 1,
      data: { claims: [claim({ waitVersion: 1, candidate: true })] },
    });
    const sessionID = "session-1",
      shellID = "shell-1";
    behavior.handleEvent(created());
    snapshot({ sessionID, background: [{ kind: "shell", sessionID, shellID }] });
    for (let i = 0; i < MAX_UNCLAIMED_FACTS; i++) {
      const id = "other-" + i;
      behavior.handleEvent(created(id));
      behavior.handleEvent(exited(id, "exited", 0));
    }
    t.mock.timers.tick(30000);
    behavior.configure({
      version: 1,
      data: { claims: [claim({ waitVersion: 1, candidate: true })] },
    });
    assert.deepEqual(events.splice(1), ["confirmed"]);
    behavior.handleEvent(exited(shellID, "exited", 0));
    const notice = {
      sessionID,
      inboxID: "i",
      item: { type: "synthetic", payload: { metadata: { shellID, jobID: "j" } } },
    };
    const send = (kind, data) => behavior.handleEvent({ type: "session.inbox." + kind, data });
    send("enqueued", notice);
    send("delivered", { ...notice, sessionID: "child" });
    send("delivered", { ...notice, inboxID: "other" });
    assert.deepEqual(events, ["live", "exited"]);
    send(result, notice);
    send("delivered", notice);
    assert.deepEqual(events, ["live", "exited", result === "delivered" ? "consumed" : "cancelled"]);
    behavior.dispose();
  }
});
