import { randomUUID } from "node:crypto";

import type { BehaviorConfig } from "../protocol.js";
import type { Behavior, BehaviorContext } from "./types.js";

type Registration = { dispose(): Promise<void> };
type Hook = (request: { sessionID: string; id?: string }) => Promise<void>;
export interface ControlRuntime {
  experimental?: {
    automation?: {
      list(input: { sessionID: string }): Promise<
        Array<{
          sessionID?: string;
          status: string;
          nextDueAt?: number;
          action?: { type: string; to?: { session?: string } };
        }>
      >;
    };
  };
  storage: {
    get(key: string): Promise<unknown>;
    set(key: string, value: boolean): Promise<void>;
    remove(key: string): Promise<void>;
  };
  session: {
    hook(
      name: "experimental.idle",
      callback: (input: {
        sessionID: string;
        background: readonly { kind: string; sessionID: string; shellID?: string }[];
      }) => void,
    ): Promise<Registration>;
    hook(name: "model.request", callback: Hook): Promise<Registration>;
    hook(name: "context", callback: (input: ModelContext) => void): Promise<Registration>;
    interrupt(input: { sessionID: string; resume: false }): Promise<{ interrupted: boolean }>;
  };
  tool: { hook(name: "execute.before", callback: Hook): Promise<Registration> };
}

interface ModelContext {
  sessionID: string;
  messages: Array<{
    role: string;
    content: Array<{
      type: string;
      id?: string;
      result?: { type: string; value?: { error?: { message: string } } };
    }>;
  }>;
}
const marker = "kandev-wakeup-paused";

// Preserve the provider's tool call/result pairing without feeding an internal
// guard exception back to the model as a tool failure to repair.
function describeCancellation(input: ModelContext) {
  for (const message of input.messages) {
    if (message.role !== "tool" || !Array.isArray(message.content)) continue;
    for (const part of message.content) {
      if (part.type !== "tool-result" || !part.id || part.result?.type !== "error") continue;
      const error = part.result.value?.error;
      if (error?.message === marker + ":" + part.id)
        error.message = "Cancelled by the user. Do not retry.";
    }
  }
}

interface Binding {
  nativeSessionId: string;
  nativeGeneration: number;
  revision: number;
  mode: "paused" | "enabled" | "interrupt" | "inspect";
}

function valid(value: unknown): value is Binding {
  if (!value || typeof value !== "object") return false;
  const b = value as Binding;
  return (
    typeof b.nativeSessionId === "string" &&
    !!b.nativeSessionId &&
    Number.isSafeInteger(b.nativeGeneration) &&
    b.nativeGeneration > 0 &&
    Number.isSafeInteger(b.revision) &&
    b.revision > 0 &&
    ["paused", "enabled", "interrupt", "inspect"].includes(b.mode)
  );
}

export class AutomaticControl implements Behavior {
  readonly id = "automatic-control";
  readonly version = 1;
  readonly eventTypes = ["shell.created", "shell.exited", "shell.deleted"];
  private lastBlocked: string | undefined;
  private shells = new Map<string, string>();
  paused(id: string) {
    return id === this.activePause;
  }
  handleEvent(event: { type: string; data?: unknown }) {
    const data = event.data as
      | { id?: string; info?: { id?: string; metadata?: { sessionID?: string } } }
      | undefined;
    const info = data?.info;
    if (event.type === "shell.created" && info?.id && info.metadata?.sessionID) {
      this.lastBlocked = undefined;
      if (this.shells.size < 1024) this.shells.set(info.id, info.metadata.sessionID);
    } else if (data?.id && this.shells.delete(data.id)) {
      this.lastBlocked = undefined;
    }
  }

  private async pendingWake(id: string) {
    const liveShell = () => [...this.shells.values()].includes(id);
    if (liveShell()) return true;
    const jobs = await this.runtime.experimental?.automation
      ?.list({ sessionID: id })
      .catch(() => undefined);
    if (liveShell()) return true;
    return jobs?.some(
      (job) =>
        job.sessionID === id &&
        job.status === "active" &&
        job.action?.type === "prompt" &&
        (job.action.to === undefined || job.action.to.session === id) &&
        typeof job.nextDueAt === "number",
    );
  }
  private registrations: Registration[] = [];
  private binding?: Binding;
  private context: BehaviorContext | undefined;
  private sequence = 0;
  private activePause: string | undefined;
  private pending = Promise.resolve();
  private readonly instanceIdentity = randomUUID();
  constructor(private readonly runtime: ControlRuntime) {}

  async prepare(log: BehaviorContext["log"]) {
    try {
      const { storage, session, tool } = this.runtime;
      const primitives = [storage.get, storage.set, storage.remove, session.interrupt];
      if (primitives.some((primitive) => typeof primitive !== "function"))
        throw new Error("missing control primitive");
      this.registrations.push(
        await session.hook("model.request", (input) => this.check(input.sessionID, "model")),
      );
      this.registrations.push(
        await tool.hook("execute.before", (input) => this.check(input.sessionID, "tool", input.id)),
      );
      this.registrations.push(
        await session.hook("context", (input) => {
          if (this.binding?.nativeSessionId === input.sessionID) describeCancellation(input);
        }),
      );
      return true;
    } catch {
      await Promise.allSettled(this.registrations.splice(0).map(async (r) => r.dispose()));
      log("automatic_control_unavailable");
      return false;
    }
  }

  start(context: BehaviorContext) {
    this.context = context;
    if (context.signal.aborted) this.dispose();
  }

  private async check(id: string, source: string, callID?: string) {
    // A replacement process may receive inbox work before host configuration.
    if (this.activePause !== id && (await this.runtime.storage.get("pause:" + id)) !== true) return;
    const b = this.binding;
    if (source === "model") this.lastBlocked = id;
    if (b?.nativeSessionId === id) this.emit(b, "control.blocked", source);
    throw new Error(callID ? marker + ":" + callID : marker);
  }

  configure({ data }: BehaviorConfig) {
    if (!this.context || !valid(data)) return;
    const prev = this.binding;
    if (
      prev &&
      (data.nativeGeneration < prev.nativeGeneration ||
        (data.nativeGeneration === prev.nativeGeneration &&
          (data.nativeSessionId !== prev.nativeSessionId || data.revision <= prev.revision)))
    )
      return;
    this.binding = data;
    this.pending = this.pending
      .then(() => this.apply(data))
      .catch(() => this.context?.log("control_apply_failed"));
    return this.pending;
  }

  private async apply(data: Binding) {
    if (this.binding !== data || !this.context) return;
    const key = "pause:" + data.nativeSessionId;
    if (data.mode === "inspect") {
      let paused = (await this.runtime.storage.get(key)) === true;
      const pending = await this.pendingWake(data.nativeSessionId);
      // A shell exit alone can precede its own inbox delivery. Require a
      // blocked request after the final exit and a successful schedule read.
      if (paused && pending === false && this.lastBlocked === data.nativeSessionId) {
        await this.runtime.storage.remove(key);
        this.activePause = undefined;
        paused = false;
      }
      if (paused) this.activePause = data.nativeSessionId;
      this.emit(data, "control.status", paused ? "paused" : pending ? "available" : "none");
      return;
    }
    if (data.mode !== "interrupt") {
      this.lastBlocked = undefined;
      if (data.mode === "paused") {
        this.activePause = data.nativeSessionId;
        try {
          await this.runtime.storage.set(key, true);
        } catch (error) {
          this.activePause = undefined;
          throw error;
        }
      } else {
        await this.runtime.storage.remove(key);
        this.activePause = undefined;
      }
      this.emit(data, "control.applied", data.mode);
      return;
    }
    await this.runtime.session.interrupt({ sessionID: data.nativeSessionId, resume: false }).then(
      (result) => this.emit(data, "control.interrupt", result.interrupted ? "interrupted" : "idle"),
      () => this.emit(data, "control.interrupt", "failed"),
    );
  }

  private emit(b: Binding, kind: string, result: string) {
    if (this.binding !== b) return;
    this.context?.emit(
      { kind, result, revision: b.revision, ordinal: ++this.sequence },
      b.nativeSessionId,
      b.nativeGeneration,
    );
  }

  observationKey(payload: unknown, id: string, generation: number) {
    return `${this.instanceIdentity}:${id}:${generation}:${(payload as { ordinal: number }).ordinal}`;
  }
  dispose() {
    this.context = undefined;
    for (const registration of this.registrations.splice(0))
      void registration.dispose().catch(() => undefined);
  }
}
