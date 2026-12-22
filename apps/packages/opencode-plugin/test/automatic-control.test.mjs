import { test } from "node:test";
import assert from "node:assert/strict";
import { productionBehaviors } from "../src/behaviors/registry.ts";

test("guard blocks only its bound root and ignores stale resumes", async () => {
  const hooks = new Map();
  const hook = async (name, fn) => {
    hooks.set(name, fn);
    return { dispose: async () => hooks.delete(name) };
  };
  const observations = [];
  const runtime = {
    storage: { get: async () => undefined, set: async () => {}, remove: async () => {} },
    session: { hook, interrupt: async () => ({ interrupted: true }) },
    tool: { hook },
  };
  const guard = productionBehaviors("2.5.1", { runtime }).find((b) => b.id === "automatic-control");
  assert.ok(guard);
  await guard.start({
    signal: new AbortController().signal,
    emit: (p) => observations.push(p),
    log() {},
  });
  const apply = (revision, mode, nativeGeneration = 1) =>
    guard.configure({
      version: 1,
      data: { nativeSessionId: "root", nativeGeneration, revision, mode },
    });
  await apply(2, "paused");
  apply(1, "enabled");
  apply(3, "enabled", 0);
  assert.equal(observations[0].kind, "control.applied");
  for (const name of ["model.request", "execute.before"]) {
    const fn = hooks.get(name);
    await fn({ sessionID: "other" });
    await assert.rejects(() => fn({ sessionID: "root" }), /kandev-wakeup-paused/);
  }
  await apply(3, "enabled");
  await hooks.get("model.request")({ sessionID: "root" });
  guard.dispose();
  assert.equal(hooks.size, 0);
});

test("an active prompt schedule counts only in its target session", async () => {
  const jobs = [];
  const seen = [];
  const hook = async () => ({ dispose: async () => {} });
  const runtime = {
    experimental: { automation: { list: async () => jobs } },
    storage: { get: async () => undefined },
    session: { hook },
    tool: { hook },
  };
  const guard = productionBehaviors("2.6.3", { runtime }).find((b) => b.id === "automatic-control");
  await guard.start({
    signal: new AbortController().signal,
    emit: (p) => seen.push(p.result),
    log() {},
  });
  const inspect = () =>
    guard.configure({
      version: 1,
      data: {
        nativeSessionId: "root",
        nativeGeneration: 1,
        revision: seen.length + 1,
        mode: "inspect",
      },
    });
  const job = {
    sessionID: "root",
    status: "active",
    action: { type: "prompt", to: { session: "other" } },
    nextDueAt: Date.now() + 10000,
  };
  jobs.push(job);
  await inspect();
  job.action.to.session = "root";
  await inspect();
  job.status = "done";
  await inspect();
  assert.deepEqual(seen, ["none", "available", "none"]);
  guard.dispose();
});

test("the first interrupt binding preserves a persisted pause", async () => {
  const hooks = new Map();
  const hook = async (name, fn) => {
    hooks.set(name, fn);
    return { dispose: async () => hooks.delete(name) };
  };
  let paused = true;
  const guard = productionBehaviors("2.5.1", {
    runtime: {
      storage: {
        get: async (key) => key === "pause:root" && paused,
        remove: async () => {
          paused = false;
        },
      },
      session: { hook, interrupt: async () => ({ interrupted: false }) },
      tool: { hook },
    },
  }).find((b) => b.id === "automatic-control");
  await guard.start({ signal: new AbortController().signal, emit() {}, log() {} });
  const control = (mode, revision) =>
    guard.configure({
      version: 1,
      data: { nativeSessionId: "root", nativeGeneration: 1, revision, mode },
    });
  const interrupt = control("interrupt", 1);
  await assert.rejects(
    () => hooks.get("model.request")({ sessionID: "root" }),
    /kandev-wakeup-paused/,
  );
  await interrupt;
  await assert.rejects(
    () => hooks.get("execute.before")({ sessionID: "root" }),
    /kandev-wakeup-paused/,
  );
  await control("enabled", 2);
  await hooks.get("model.request")({ sessionID: "root" });
  guard.dispose();
});
