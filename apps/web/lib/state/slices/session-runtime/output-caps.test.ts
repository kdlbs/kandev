import { describe, it, expect, beforeEach } from "vitest";
import { create } from "zustand";
import { immer } from "zustand/middleware/immer";
import { createSessionRuntimeSlice } from "./session-runtime-slice";
import type { SessionRuntimeSlice } from "./types";

const MAX_BYTES = 2 * 1024 * 1024;

function makeStore() {
  return create<SessionRuntimeSlice>()(immer<SessionRuntimeSlice>(createSessionRuntimeSlice));
}

describe("shell + terminal output caps", () => {
  let store: ReturnType<typeof makeStore>;

  beforeEach(() => {
    store = makeStore();
  });

  it("appendShellOutput keeps the tail bounded at the cap", () => {
    const chunk = "x".repeat(512 * 1024);
    for (let i = 0; i < 10; i += 1) {
      store.getState().appendShellOutput("session-1", chunk);
    }
    const output = store.getState().shell.outputs["session-1"];
    expect(output.length).toBe(MAX_BYTES);
  });

  it("appendShellOutput preserves the most recent bytes", () => {
    store.getState().appendShellOutput("session-1", "a".repeat(MAX_BYTES));
    store.getState().appendShellOutput("session-1", "TAIL");
    const output = store.getState().shell.outputs["session-1"];
    expect(output.endsWith("TAIL")).toBe(true);
    expect(output.length).toBe(MAX_BYTES);
  });

  it("appendProcessOutput tracks the start of the retained stream", () => {
    store.getState().appendProcessOutput("proc-1", "a".repeat(MAX_BYTES));
    store.getState().appendProcessOutput("proc-1", "TAIL");
    const process = store.getState().processes;
    expect(process.outputsByProcessId["proc-1"]).toHaveLength(MAX_BYTES);
    expect(process.outputsByProcessId["proc-1"].endsWith("TAIL")).toBe(true);
    expect(process.outputStartByProcessId["proc-1"]).toBe(4);
  });

  it("clearProcessOutput moves the start past the output that a panel has shown", () => {
    store.getState().appendProcessOutput("proc-1", "a".repeat(MAX_BYTES + 7));
    store.getState().clearProcessOutput("proc-1");
    expect(store.getState().processes.outputsByProcessId["proc-1"]).toBe("");
    expect(store.getState().processes.outputStartByProcessId["proc-1"]).toBe(MAX_BYTES + 8);
  });

  it("joins a loaded snapshot with live output once and in order", () => {
    const { appendProcessOutput, beginProcessOutputLoad, finishProcessOutputLoad } =
      store.getState();
    const at = (fraction: string) => `2027-01-01T00:00:00${fraction}Z`;
    appendProcessOutput("proc-1", "one ", at(""));
    beginProcessOutputLoad("proc-1");
    appendProcessOutput("proc-1", "two ", at(".49"));
    appendProcessOutput("proc-1", "three ", at(".5"));
    finishProcessOutputLoad("proc-1", {
      header: "$ ",
      chunks: [
        { data: "one ", timestamp: at("") },
        { data: "two ", timestamp: at(".49") },
      ],
    });
    appendProcessOutput("proc-1", "two ", at(".49"));
    appendProcessOutput("proc-1", "four", at(".500000001"));
    expect(store.getState().processes.outputsByProcessId["proc-1"]).toBe("$ one two three four");
  });

  it("keeps live output when a snapshot fails to load", () => {
    const { appendProcessOutput, beginProcessOutputLoad, finishProcessOutputLoad } =
      store.getState();
    beginProcessOutputLoad("proc-1");
    appendProcessOutput("proc-1", "live", "2027-01-01T00:00:00Z");
    finishProcessOutputLoad("proc-1", null);
    expect(store.getState().processes.outputsByProcessId["proc-1"]).toBe("live");
  });

  it("appendShellOutput leaves small buffers untouched", () => {
    store.getState().appendShellOutput("session-1", "hello ");
    store.getState().appendShellOutput("session-1", "world");
    expect(store.getState().shell.outputs["session-1"]).toBe("hello world");
  });

  it("setTerminalOutput drops oldest chunks once over the cap", () => {
    const chunk = "y".repeat(512 * 1024);
    for (let i = 0; i < 10; i += 1) {
      store.getState().setTerminalOutput("term-1", chunk);
    }
    const terminal = store.getState().terminal.terminals.find((t) => t.id === "term-1");
    const total = terminal?.output.reduce((sum, c) => sum + c.length, 0) ?? 0;
    expect(total).toBeLessThanOrEqual(MAX_BYTES);
    // Never empties the buffer entirely while data is flowing.
    expect(terminal?.output.length ?? 0).toBeGreaterThan(0);
  });

  it("setTerminalOutput keeps small buffers as separate chunks", () => {
    store.getState().setTerminalOutput("term-1", "a");
    store.getState().setTerminalOutput("term-1", "b");
    const terminal = store.getState().terminal.terminals.find((t) => t.id === "term-1");
    expect(terminal?.output).toEqual(["a", "b"]);
  });

  it("setTerminalOutput clamps a single oversized chunk to the cap", () => {
    // A lone chunk bigger than the cap must not slip through untrimmed.
    store.getState().setTerminalOutput("term-1", "z".repeat(MAX_BYTES + 1024));
    const terminal = store.getState().terminal.terminals.find((t) => t.id === "term-1");
    const total = terminal?.output.reduce((sum, c) => sum + c.length, 0) ?? 0;
    expect(total).toBe(MAX_BYTES);
  });

  it("setTerminalOutput enforces the cap on the first chunk of a new terminal", () => {
    // The new-terminal branch must go through the same cap as appends.
    store.getState().setTerminalOutput("fresh", "q".repeat(MAX_BYTES + 4096));
    const terminal = store.getState().terminal.terminals.find((t) => t.id === "fresh");
    const total = terminal?.output.reduce((sum, c) => sum + c.length, 0) ?? 0;
    expect(total).toBe(MAX_BYTES);
  });
});

it("does not trim process output between UTF-16 surrogate halves", () => {
  const store = makeStore();
  store.getState().appendProcessOutput("proc-1", `😀${"x".repeat(MAX_BYTES - 1)}`);
  const process = store.getState().processes;
  expect(process.outputsByProcessId["proc-1"]).toHaveLength(MAX_BYTES - 1);
  expect(process.outputsByProcessId["proc-1"].startsWith("x")).toBe(true);
  expect(process.outputStartByProcessId["proc-1"]).toBe(2);
});
