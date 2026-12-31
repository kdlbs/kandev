/**
 * One connection holds one resource demand. Components take leases here and the
 * union is sent as a single replace request, so a released session stops being
 * sampled even when other components still watch their own.
 */
export type ResourceDemandLease = {
  sessionId: string;
  /** Include process rows and masked command lines for this session. */
  detail?: boolean;
  /** Keep the fast sampling rate while the user is inspecting. */
  active?: boolean;
};

export type ResourceDemandPayload = {
  generation: number;
  session_ids: string[];
  detail_session_ids: string[];
  active: boolean;
};

export class ResourceDemandRegistry {
  private readonly leases = new Map<symbol, ResourceDemandLease>();
  private generation = 0;
  private sent = "";
  private demandedSessionIds: string[] = [];
  private scheduled = false;

  constructor(
    private readonly send: (payload: ResourceDemandPayload) => void,
    private readonly isConnected: () => boolean,
    private readonly onReleased: (sessionIds: string[]) => void = () => {},
  ) {}

  acquire(lease: ResourceDemandLease): () => void {
    const key = Symbol(lease.sessionId);
    this.leases.set(key, lease);
    this.scheduleFlush();
    return () => {
      if (this.leases.delete(key)) this.scheduleFlush();
    };
  }

  has(sessionId: string) {
    for (const lease of this.leases.values()) {
      if (lease.sessionId === sessionId) return true;
    }
    return false;
  }

  /** Sends the current demand again: after a reconnect, or to sample promptly. */
  resend() {
    this.flush(true);
  }

  private scheduleFlush() {
    if (this.scheduled) return;
    this.scheduled = true;
    queueMicrotask(() => {
      this.scheduled = false;
      this.flush(false);
    });
  }

  private flush(force: boolean) {
    const leases = [...this.leases.values()];
    const sessionIds = [...new Set(leases.map((lease) => lease.sessionId))].sort();
    const wanted = new Set(sessionIds);
    const released = this.demandedSessionIds.filter((sessionId) => !wanted.has(sessionId));
    this.demandedSessionIds = sessionIds;
    if (released.length > 0) this.onReleased(released);

    // A new socket starts with no demand, so there is nothing to queue offline.
    if (!this.isConnected()) {
      this.sent = "";
      return;
    }
    const detailIds = sessionIds.filter((sessionId) =>
      leases.some((lease) => lease.sessionId === sessionId && lease.detail),
    );
    const next = {
      session_ids: sessionIds,
      detail_session_ids: detailIds,
      active: leases.some((lease) => lease.active),
    };
    const revision = sessionIds.length === 0 ? "" : JSON.stringify(next);
    const unchanged = revision === this.sent;
    if (unchanged && (!force || revision === "")) return;
    this.sent = revision;
    this.generation += 1;
    this.send({ generation: this.generation, ...next });
  }
}
