import {
  MAX_UNCLAIMED_BYTES,
  MAX_UNCLAIMED_FACTS,
  SHELL_OUTCOMES_BEHAVIOR,
  SHELL_OUTCOMES_VERSION,
  UNCLAIMED_FACT_LIFETIME_MS,
  type BehaviorConfig,
  decodeShellClaims,
  type ObservationPayload,
  type ShellClaim,
  type ShellTerminalStatus,
} from "../protocol.js";
import type { Behavior, BehaviorContext } from "./types.js";

import type { ControlRuntime } from "./automatic-control.js";

interface ShellFact {
  live?: number;
  notice?: { inbox: string; job: string };
  wake?: "consumed" | "cancelled";
  phase?: string;
  readonly shellId: string;
  readonly nativeSessionId: string;
  readonly startedAt?: number;
  ambiguous?: boolean;
  status?: ShellTerminalStatus;
  exitCode?: number;
  completedAt?: number;
  lastSeen: number;
  owner?: Pick<ShellClaim, "nativeGeneration" | "sourceCallId">;
}

/**
 * Observes native shell terminal facts for jobs that ACP already confirmed.
 * A fact is emitted only after its exact claim arrives; unrelated foreground
 * shells never gain a claim and cannot create background work.
 */
export class ShellOutcomesBehavior implements Behavior {
  readonly id = SHELL_OUTCOMES_BEHAVIOR;
  readonly version = SHELL_OUTCOMES_VERSION;
  readonly eventTypes = ["shell.created", "shell.exited", "shell.deleted"];
  private registration?: { dispose(): Promise<void> };
  constructor(private readonly runtime?: ControlRuntime) {}

  get commandWait() {
    return !!this.registration;
  }

  async prepare(log: BehaviorContext["log"]) {
    if (!this.runtime) return true;
    try {
      this.registration = await this.runtime.session.hook(
        "experimental.idle",
        ({ sessionID, background }) => {
          if (!Array.isArray(background)) return;
          for (const job of background) {
            if (job.kind !== "shell" || job.sessionID !== sessionID || !job.shellID) continue;
            const fact = this.facts.get(job.shellID);
            if (!fact || fact.nativeSessionId !== sessionID || fact.status) continue;
            fact.live = Date.now();
            if (fact.phase === "live") delete fact.phase;
            this.tryEmit(job.shellID);
          }
        },
      );
      this.eventTypes.push(
        "session.inbox.enqueued",
        "session.inbox.delivered",
        "session.inbox.cancelled",
      );
    } catch {
      log("shell_snapshot_unavailable");
    }
    return true;
  }

  private readonly facts = new Map<string, ShellFact>();
  private readonly claims = new Map<string, ShellClaim>();
  private context: BehaviorContext | undefined;
  private pruneTimer: ReturnType<typeof setInterval> | undefined;

  start(context: BehaviorContext): void {
    this.context = context;
    this.pruneTimer = setInterval(() => this.prune(), 15_000);
    this.pruneTimer.unref?.();
  }

  configure(config: BehaviorConfig): void {
    const claims = decodeShellClaims(config.data);
    this.claims.clear();
    for (const claim of claims) {
      this.claims.set(claim.shellId, claim);
    }
    for (const claim of claims) {
      this.tryEmit(claim.shellId);
      this.confirmCoverage(claim);
    }
  }

  // Only a running native subscription receives config responses. A new
  // plugin instance must obtain its own idle snapshot before confirming.
  private confirmCoverage(claim: ShellClaim) {
    const fact = this.facts.get(claim.shellId);
    if (
      !fact?.live ||
      fact.phase !== "live" ||
      fact.status ||
      fact.ambiguous ||
      !this.registration ||
      claim.waitVersion !== 1 ||
      this.context?.signal?.aborted
    )
      return;
    const now = Date.now();
    if (now - fact.live < 15_000) return;
    fact.live = now;
    this.context?.emit(
      {
        kind: "shell.live",
        shellId: fact.shellId,
        startedAt: fact.startedAt,
        wait: "confirmed",
        confirmedAt: now,
      },
      claim.nativeSessionId,
      claim.nativeGeneration,
    );
  }

  observationKey(
    payload: ObservationPayload,
    nativeSessionId: string,
    nativeGeneration: number,
  ): string {
    const value = asRecord(payload);
    if (!value || !stringValue(value.shellId)) return "";
    return [
      nativeSessionId,
      nativeGeneration,
      value.shellId,
      value.wait ?? value.status,
      value.confirmedAt ?? "-",
      value.exitCode ?? "-",
    ].join(":");
  }

  private observeNotice(type: string, data: Record<string, unknown> | undefined) {
    const session = stringValue(data?.sessionID);
    const inbox = stringValue(data?.inboxID);
    if (!session || !inbox || inbox.length > 256) return;
    const owner = Array.from(this.facts.values()).find(
      (f) => f.nativeSessionId === session && f.notice?.inbox === inbox,
    );
    if (type === "session.inbox.enqueued") {
      const item = asRecord(data?.item);
      if (item?.type !== "synthetic") return;
      const meta = asRecord(asRecord(item.payload)?.metadata);
      const shell = stringValue(meta?.shellID);
      const job = stringValue(meta?.jobID);
      if (!shell || !job || job.length > 256) return;
      const fact = this.facts.get(shell);
      if (owner && owner !== fact) this.cancelNotice(owner);
      if (!fact || fact.nativeSessionId !== session) return;
      if (
        (owner && owner !== fact) ||
        (fact.notice && (fact.notice.inbox !== inbox || fact.notice.job !== job))
      ) {
        this.cancelNotice(fact);
        return;
      }
      fact.notice = { inbox, job };
      this.trimFacts();
    } else if (owner && !owner.wake) {
      owner.wake = type === "session.inbox.delivered" ? "consumed" : "cancelled";
      this.tryEmit(owner.shellId);
    }
  }

  private cancelNotice(fact: ShellFact) {
    fact.wake ??= "cancelled";
    this.tryEmit(fact.shellId);
  }

  handleEvent(event: {
    readonly type: string;
    readonly data?: unknown;
    readonly created?: unknown;
  }): void {
    const data = asRecord(event.data);
    if (this.registration && event.type.startsWith("session.inbox.")) {
      this.observeNotice(event.type, data);
      return;
    }
    if (event.type === "shell.created") {
      this.observeCreated(data);
      return;
    }
    if (event.type === "shell.exited") {
      this.observeExited(data, numberValue(event, "created"));
      return;
    }
    if (event.type === "shell.deleted") {
      const shellId = stringValue(data?.id);
      // Native cleanup can precede the ACP result that claims this exit.
      if (shellId && !this.facts.get(shellId)?.status) this.drop(shellId);
    }
  }

  dispose(): void {
    if (this.pruneTimer) clearInterval(this.pruneTimer);
    this.pruneTimer = undefined;
    void this.registration?.dispose().catch(() => {});
    this.facts.clear();
    this.claims.clear();
  }

  private observeCreated(data: Record<string, unknown> | undefined): void {
    const info = asRecord(data?.info);
    const shellId = stringValue(info?.id);
    const metadata = asRecord(info?.metadata);
    const nativeSessionId = stringValue(metadata?.sessionID);
    if (!shellId || !nativeSessionId) return;
    const now = Date.now();
    const startedAt = numberValue(info?.time, "started");
    const existing = this.facts.get(shellId);
    if (existing) {
      if (
        existing.nativeSessionId !== nativeSessionId ||
        (startedAt !== undefined && existing.startedAt !== startedAt)
      ) {
        existing.ambiguous = true;
      }
      return;
    }
    this.facts.set(shellId, {
      shellId,
      nativeSessionId,
      startedAt: startedAt ?? now,
      lastSeen: now,
    });
    this.trimFacts();
    this.tryEmit(shellId);
  }

  private observeExited(data: Record<string, unknown> | undefined, eventCreated?: number): void {
    const shellId = stringValue(data?.id);
    const status = terminalStatus(data?.status);
    if (!shellId || !status) return;
    const fact = this.facts.get(shellId);
    if (!fact || fact.status || fact.ambiguous) return;
    fact.status = status;
    const exitCode = integerValue(data?.exit);
    if (exitCode !== undefined) fact.exitCode = exitCode;
    fact.completedAt = eventCreated ?? Date.now();
    fact.lastSeen = Date.now();
    this.tryEmit(shellId);
  }

  private tryEmit(shellId: string): void {
    const fact = this.facts.get(shellId);
    const claim = this.claims.get(shellId);
    const context = this.context;
    if (!fact || fact.ambiguous || !claim || !context) return;
    if (fact.nativeSessionId !== claim.nativeSessionId) {
      context.log("claim_session_mismatch");
      return;
    }
    // Bind before exit so replacing a claim cannot inherit a running shell.
    const { nativeGeneration, sourceCallId } = claim;
    if (!fact.owner) {
      fact.owner = { nativeGeneration, sourceCallId };
      this.trimFacts();
      if (!this.facts.has(shellId)) return;
    }
    if (
      fact.owner.nativeGeneration !== nativeGeneration ||
      fact.owner.sourceCallId !== sourceCallId
    ) {
      fact.ambiguous = true;
      return;
    }
    const enabled = this.registration && claim.waitVersion === 1;
    if (!fact.status) {
      if (enabled && fact.live && !fact.phase) {
        fact.phase = "live";
        context.emit(
          {
            kind: "shell.live",
            shellId,
            startedAt: fact.startedAt,
            wait: "live",
            confirmedAt: fact.live,
          },
          claim.nativeSessionId,
          nativeGeneration,
        );
      }
      return;
    }
    if (claim.candidate && !enabled) return;
    const phase = enabled ? (fact.wake ?? "exited") : "legacy";
    if (fact.phase === phase) return;
    fact.phase = phase;
    const payload: ObservationPayload = {
      kind: "shell.terminal",
      ...(enabled ? { wait: phase } : {}),
      shellId,
      status: fact.status,
      ...(fact.exitCode !== undefined ? { exitCode: fact.exitCode } : {}),
      ...(fact.startedAt !== undefined ? { startedAt: fact.startedAt } : {}),
      ...(fact.completedAt !== undefined ? { completedAt: fact.completedAt } : {}),
    };
    context.emit(payload, claim.nativeSessionId, claim.nativeGeneration);
  }

  private drop(shellId: string) {
    const fact = this.facts.get(shellId);
    if (fact?.phase === "live" && fact.owner) {
      this.context?.emit(
        { kind: "shell.lost", shellId, startedAt: fact.startedAt, wait: "lost" },
        fact.nativeSessionId,
        fact.owner.nativeGeneration,
      );
    }
    if (fact?.phase === "exited") this.cancelNotice(fact);
    this.facts.delete(shellId);
  }

  private prune(): void {
    const now = Date.now();
    for (const [shellId, fact] of this.facts) {
      // A foreground timeout can detach a still-running shell long after
      // creation. Count and byte limits bound live facts until exit or deletion.
      const lifetime = fact.phase === "exited" ? 30 * 60_000 : UNCLAIMED_FACT_LIFETIME_MS;
      if ((fact.status || fact.ambiguous) && now - fact.lastSeen > lifetime) this.drop(shellId);
    }
  }

  private trimFacts(): void {
    let bytes = 0;
    for (const fact of this.facts.values()) bytes += approximateBytes(fact);
    while (this.facts.size > MAX_UNCLAIMED_FACTS || bytes > MAX_UNCLAIMED_BYTES) {
      const facts = Array.from(this.facts.values());
      const fact =
        facts.find((f) => f.status && !f.owner) ??
        facts.find((f) => !f.owner) ??
        facts.find((f) => f.status) ??
        facts[0];
      if (!fact) break;
      bytes -= approximateBytes(fact);
      this.drop(fact.shellId);
      this.context?.log("unclaimed_fact_gap");
    }
  }
}

function approximateBytes(fact: ShellFact): number {
  return (
    256 +
    (fact.notice?.inbox.length ?? 0) +
    (fact.notice?.job.length ?? 0) +
    fact.shellId.length +
    fact.nativeSessionId.length +
    (fact.owner?.sourceCallId.length ?? 0)
  );
}

function terminalStatus(value: unknown): ShellTerminalStatus | undefined {
  if (value === "exited" || value === "timeout" || value === "killed") return value;
  return undefined;
}

function asRecord(value: unknown): Record<string, unknown> | undefined {
  if (typeof value !== "object" || value === null || Array.isArray(value)) return undefined;
  return value as Record<string, unknown>;
}

function stringValue(value: unknown): string | undefined {
  return typeof value === "string" && value !== "" ? value : undefined;
}

function integerValue(value: unknown): number | undefined {
  return typeof value === "number" && Number.isSafeInteger(value) ? value : undefined;
}

function numberValue(value: unknown, key: string): number | undefined {
  const record = asRecord(value);
  const raw = record?.[key];
  return typeof raw === "number" && Number.isFinite(raw) ? raw : undefined;
}
