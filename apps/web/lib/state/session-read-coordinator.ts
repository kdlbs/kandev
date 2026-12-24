import type { StoreApi } from "zustand";
import type { AppState } from "./store";
import { getBackendConfig } from "@/lib/config";
import { getWebSocketClient, subscribeWebSocketClient } from "@/lib/ws/connection";

type Resource = "shells" | "commits" | "diff";
export type SessionReadSnapshot<T> = { data: T | undefined; loading: boolean; error: unknown };
export type SessionReadResult<T> = { data?: T; retryAfter?: number };
export type SessionReadOptions<T> = {
  resource: Resource;
  key: string;
  environmentId: string;
  /**
   * Publication identity for resources whose results are not environment-wide
   * (ordinary task terminals). Request identity stays `key`; this decides
   * which reader owns the writer slot.
   */
  publishKey?: string;
  sessionId?: string;
  backgroundDelay?: () => number;
  fetch: (isCurrent: () => boolean) => Promise<SessionReadResult<T>>;
  isCurrent: () => boolean;
  onLoading?: (loading: boolean) => void;
};

const INACTIVE_READ_LIMIT = 32;

export class SessionRead<T> {
  private snapshot: SessionReadSnapshot<T> = { data: undefined, loading: false, error: null };
  private listeners = new Set<() => void>();
  private flight: { promise?: Promise<void> } | null = null;
  private timer: ReturnType<typeof setTimeout> | null = null;
  private timerBaseDelay = 0;
  private timerEffectiveDelay = 0;
  private timerForced = false;
  private timerBackground = false;
  private backgroundDelayDeadline: number | null = null;
  private forceNextRead = false;
  private backgroundNextRead = false;
  private revision = 0;
  private observedRevision: number | undefined;
  private initialized = false;
  private live = true;
  private automaticPaused = false;

  constructor(
    private scope: SessionReadScope,
    public options: SessionReadOptions<T>,
  ) {}

  getSnapshot = () => this.snapshot;
  get inactive() {
    return this.listeners.size === 0 && !this.flight;
  }
  get hasListeners() {
    return this.listeners.size > 0;
  }
  get group() {
    const { resource, key, environmentId, publishKey } = this.options;
    const publicationID = resource === "diff" ? key : (publishKey ?? environmentId);
    return JSON.stringify([resource, publicationID]);
  }
  private current = () => this.live && this.scope.current() && this.options.isCurrent();
  private writable = () => this.current() && this.scope.owns(this);

  subscribe = (listener: () => void) => {
    this.listeners.add(listener);
    return () => {
      this.listeners.delete(listener);
      if (this.listeners.size === 0) {
        this.clearTimer();
        this.clearBackgroundDelayDeadline();
        if (!this.flight) this.update({ loading: false });
        this.scope.trim();
        this.scope.releaseRetiredSession(this.options.sessionId);
      }
    };
  };

  private update(patch: Partial<SessionReadSnapshot<T>>) {
    this.snapshot = { ...this.snapshot, ...patch };
    if (patch.loading !== undefined && this.writable()) this.options.onLoading?.(patch.loading);
    for (const listener of this.listeners) listener();
  }

  private clearTimer() {
    if (this.timer !== null) clearTimeout(this.timer);
    this.timer = null;
    this.timerBaseDelay = 0;
    this.timerEffectiveDelay = 0;
    this.timerForced = false;
    this.timerBackground = false;
  }

  private clearBackgroundDelayDeadline() {
    this.backgroundDelayDeadline = null;
  }

  private setBackgroundDelayDeadline(delay: number) {
    if (delay > 0) this.backgroundDelayDeadline ??= performance.now() + delay;
    else this.clearBackgroundDelayDeadline();
    return this.backgroundDelayDeadline;
  }

  pauseAutomatic() {
    this.automaticPaused = true;
    this.clearTimer();
    this.clearBackgroundDelayDeadline();
  }

  resumeAutomatic() {
    this.automaticPaused = false;
  }

  observeRevision(revision: number | undefined) {
    if (revision !== undefined) this.observedRevision = revision;
  }

  retire() {
    this.live = false;
    this.clearTimer();
    this.clearBackgroundDelayDeadline();
    this.revision++;
    this.initialized = false;
    this.forceNextRead = false;
    this.backgroundNextRead = false;
    this.update({ data: undefined, loading: false, error: null });
  }

  ensure = (revision?: number, reset = false) => {
    if (!this.current()) return;
    if (revision !== undefined && revision !== this.observedRevision) {
      if (this.observedRevision !== undefined) this.invalidate();
      this.observedRevision = revision;
    }
    if (reset) this.initialized = false;
    if (!this.scope.owns(this)) {
      this.scope.claim(this);
      this.initialized = false;
    }
    if (this.flight) return;
    if (this.timer !== null) {
      this.schedule(this.timerBaseDelay, this.timerForced, this.timerBackground);
      return;
    }
    if (!this.initialized) this.schedule(0);
  };

  invalidate = (delay = 0, force = false, applyBackgroundDelay = true) => {
    this.initialized = false;
    this.revision++;
    if (force || !applyBackgroundDelay) this.clearBackgroundDelayDeadline();
    this.clearTimer();
    if (this.flight) {
      this.queueInvalidationDuringFlight(force, applyBackgroundDelay);
      return;
    }
    if (this.listeners.size === 0 || !this.current()) {
      this.clearBackgroundDelayDeadline();
      return;
    }
    this.schedule(delay, force, applyBackgroundDelay);
  };

  refreshRevision(revision: number) {
    this.observedRevision = revision;
    this.invalidate(0, true, false);
  }

  refetch = async () => {
    if (this.current() && !this.scope.owns(this)) {
      this.scope.claim(this);
      this.initialized = false;
    }
    this.invalidate(0, true, false);
    await this.flight?.promise;
  };

  private schedule(delay: number, force = false, applyBackgroundDelay = false) {
    if (this.automaticPaused && !force) {
      this.clearTimer();
      this.clearBackgroundDelayDeadline();
      return;
    }
    const effectiveDelay = this.scheduleDelay(delay, force, applyBackgroundDelay);
    // A retry requested by the current fetch must wait for its flight to clear.
    if (effectiveDelay === 0 && !this.flight) {
      this.clearTimer();
      this.clearBackgroundDelayDeadline();
      this.start();
      return;
    }
    if (
      this.timer !== null &&
      this.timerMatches(delay, effectiveDelay, force, applyBackgroundDelay)
    ) {
      return;
    }
    this.clearTimer();
    this.timerBaseDelay = delay;
    this.timerEffectiveDelay = effectiveDelay;
    this.timerForced = force;
    this.timerBackground = applyBackgroundDelay;
    this.timer = setTimeout(() => this.runScheduledRead(), effectiveDelay);
  }

  private queueInvalidationDuringFlight(force: boolean, applyBackgroundDelay: boolean) {
    if (applyBackgroundDelay && !force && this.listeners.size > 0 && this.current()) {
      this.setBackgroundDelayDeadline(Math.max(0, this.options.backgroundDelay?.() ?? 0));
    }
    if (force) this.forceNextRead = true;
    if (applyBackgroundDelay && !force) this.backgroundNextRead = true;
  }

  private scheduleDelay(delay: number, force: boolean, applyBackgroundDelay: boolean) {
    const backgroundDelay =
      force || !applyBackgroundDelay ? 0 : Math.max(0, this.options.backgroundDelay?.() ?? 0);
    if (backgroundDelay === 0) {
      this.clearBackgroundDelayDeadline();
      return Math.max(0, delay);
    }
    const now = performance.now();
    const deadline = this.setBackgroundDelayDeadline(backgroundDelay) ?? now;
    const remainingBackgroundDelay = Math.max(0, deadline - now);
    const debouncedPressureDelay = Math.max(
      delay,
      Math.min(backgroundDelay, remainingBackgroundDelay),
    );
    return Math.min(remainingBackgroundDelay, debouncedPressureDelay);
  }

  private timerMatches(
    delay: number,
    effectiveDelay: number,
    force: boolean,
    applyBackgroundDelay: boolean,
  ) {
    return (
      this.timerBaseDelay === delay &&
      this.timerEffectiveDelay === effectiveDelay &&
      this.timerForced === force &&
      this.timerBackground === applyBackgroundDelay
    );
  }

  private runScheduledRead() {
    const wasBackgroundDelayed = this.timerBackground;
    this.clearTimer();
    if (wasBackgroundDelayed) this.clearBackgroundDelayDeadline();
    if (this.scheduledReadIsCurrent()) this.start();
  }

  private scheduledReadIsCurrent() {
    return this.current() && this.scope.owns(this) && this.listeners.size > 0 && !this.flight;
  }

  private start() {
    if (!this.current() || !this.scope.owns(this) || this.listeners.size === 0 || this.flight)
      return;
    const flight: { promise?: Promise<void> } = {};
    const revision = this.revision;
    this.flight = flight;
    const isCurrent = () => this.writable() && this.flight === flight && this.revision === revision;
    this.update({ loading: true, error: null });
    flight.promise = this.options
      .fetch(isCurrent)
      .then((result) => {
        if (!isCurrent()) return;
        if (result.retryAfter !== undefined) {
          if (this.listeners.size > 0) {
            this.schedule(result.retryAfter);
          }
          return;
        }
        this.initialized = true;
        if ("data" in result) this.update({ data: result.data });
      })
      .catch((error: unknown) => {
        if (isCurrent()) this.update({ error });
      })
      .finally(() => {
        if (this.flight !== flight) return;
        this.flight = null;
        if (!this.current()) {
          this.update({ loading: false });
          this.scope.trim();
          return;
        }
        if (this.revision !== revision && this.listeners.size > 0) {
          this.clearTimer();
          const force = this.forceNextRead;
          const background = this.backgroundNextRead;
          this.forceNextRead = false;
          this.backgroundNextRead = false;
          if (force) this.start();
          else if (background) this.schedule(0, false, true);
          else this.ensure();
        } else if (this.timer === null) {
          this.update({ loading: false });
        }
        this.scope.trim();
      });
  }
}

export class SessionReadScope {
  private reads = new Map<Resource, Map<string, SessionRead<unknown>>>();
  private writers = new Map<string, unknown>();
  private retiredSessions = new Set<string>();
  private live = true;
  readonly client = getWebSocketClient();

  constructor(private store: StoreApi<AppState>) {}

  current = () =>
    this.live &&
    this.client !== null &&
    this.client === getWebSocketClient() &&
    this.store.getState().connection.status === "connected";

  owns(read: { group: string }) {
    return this.writers.get(read.group) === read;
  }

  claim(read: { group: string }) {
    this.writers.set(read.group, read);
  }

  get<T>(options: SessionReadOptions<T>): SessionRead<T> {
    const reads = this.reads.get(options.resource) ?? new Map();
    this.reads.set(options.resource, reads);
    if (options.sessionId && this.retiredSessions.has(options.sessionId)) {
      const retired = [...reads.values()].find(
        (entry) => entry.options.sessionId === options.sessionId,
      );
      if (retired) return retired as SessionRead<T>;
      const read = new SessionRead<T>(this, options);
      read.retire();
      reads.set(options.key, read as SessionRead<unknown>);
      return read;
    }
    let read = reads.get(options.key) as SessionRead<T> | undefined;
    if (!read) read = new SessionRead<T>(this, options);
    read.options = options;
    reads.delete(options.key);
    reads.set(options.key, read as SessionRead<unknown>);
    return read;
  }

  retireSession(sessionId: string) {
    this.retiredSessions.add(sessionId);
    const vacatedGroups = new Set<string>();
    for (const reads of this.reads.values()) {
      for (const read of reads.values()) {
        if (read.options.sessionId !== sessionId) continue;
        if (this.owns(read)) {
          vacatedGroups.add(read.group);
          this.writers.delete(read.group);
        }
        read.retire();
      }
    }
    this.promoteReaders(vacatedGroups);
    this.releaseRetiredSession(sessionId);
  }

  private promoteReaders(vacatedGroups: Set<string>) {
    for (const reads of this.reads.values()) {
      for (const read of reads.values()) {
        if (!vacatedGroups.has(read.group) || !read.hasListeners || this.writers.has(read.group))
          continue;
        if (read.options.sessionId && this.retiredSessions.has(read.options.sessionId)) continue;
        read.ensure();
        if (this.owns(read)) vacatedGroups.delete(read.group);
      }
    }
  }

  releaseRetiredSession(sessionId?: string) {
    if (!sessionId || !this.retiredSessions.has(sessionId)) return;
    for (const reads of this.reads.values()) {
      for (const read of reads.values()) {
        if (read.options.sessionId === sessionId && read.hasListeners) return;
      }
    }
    for (const reads of this.reads.values()) {
      for (const [key, read] of reads) {
        if (read.options.sessionId === sessionId) reads.delete(key);
      }
    }
  }

  refreshComparison(environmentId: string) {
    this.store.getState().bumpEnvironmentCommitsRefetch(environmentId);
    const revision = this.store.getState().sessionCommits.refetchTrigger[environmentId] ?? 0;
    for (const read of this.reads.get("commits")?.values() ?? []) {
      if (read.options.environmentId === environmentId) read.refreshRevision(revision);
    }
    for (const read of this.reads.get("diff")?.values() ?? []) {
      if (read.options.environmentId === environmentId) read.invalidate(0, true, false);
    }
  }

  invalidate(resource: Resource, environmentId: string, delay = 0) {
    for (const read of this.reads.get(resource)?.values() ?? []) {
      if (read.options.environmentId === environmentId) read.invalidate(delay);
    }
  }

  retireInvalidBindings() {
    for (const reads of this.reads.values()) {
      for (const [key, read] of reads) {
        if (read.options.sessionId && this.retiredSessions.has(read.options.sessionId)) continue;
        if (read.options.isCurrent()) continue;
        reads.delete(key);
        if (this.owns(read)) this.writers.delete(read.group);
        read.retire();
      }
    }
  }

  trim() {
    for (const reads of this.reads.values()) {
      let inactive = [...reads.values()].filter((read) => read.inactive).length;
      for (const [key, read] of reads) {
        if (inactive <= INACTIVE_READ_LIMIT) break;
        if (!read.inactive) continue;
        read.retire();
        reads.delete(key);
        if (this.owns(read)) this.writers.delete(read.group);
        inactive--;
      }
    }
  }

  retire() {
    this.live = false;
    for (const reads of this.reads.values()) {
      for (const read of reads.values()) read.retire();
    }
    this.reads.clear();
    this.writers.clear();
    this.retiredSessions.clear();
  }
}

function identity(state: AppState) {
  return JSON.stringify([
    getBackendConfig().apiBaseUrl,
    state.auth.mode,
    state.auth.authenticated,
    state.auth.user?.id,
    state.workspaces.activeId,
    state.workspaceContextGeneration,
    state.connection.status,
  ]);
}

type ScopeOwner = {
  scope: SessionReadScope;
  identity: string;
  listeners: Set<() => void>;
};
const owners = new WeakMap<StoreApi<AppState>, ScopeOwner>();

export function retireSessionReads(store: StoreApi<AppState>, sessionId: string) {
  owners.get(store)?.scope.retireSession(sessionId);
}

export function getSessionReadScope(store: StoreApi<AppState>): SessionReadScope {
  let owner = owners.get(store);
  const nextIdentity = identity(store.getState());
  if (!owner) {
    owner = { scope: new SessionReadScope(store), identity: nextIdentity, listeners: new Set() };
    owners.set(store, owner);
    store.subscribe((state, previous) => {
      refreshScope(store);
      if (
        state.environmentIdBySessionId !== previous.environmentIdBySessionId ||
        state.workspaceRestoration !== previous.workspaceRestoration
      ) {
        // Observe each store transition, including rebindings batched before React renders.
        getSessionReadScope(store).retireInvalidBindings();
      }
    });
  } else if (owner.identity !== nextIdentity || owner.scope.client !== getWebSocketClient()) {
    const previous = owner.scope;
    owner.scope = new SessionReadScope(store);
    owner.identity = nextIdentity;
    previous.retire();
  }
  return owner.scope;
}

function refreshScope(store: StoreApi<AppState>) {
  const owner = owners.get(store);
  const previous = owner?.scope;
  if (getSessionReadScope(store) !== previous) {
    for (const listener of owner?.listeners ?? []) listener();
  }
}

export function subscribeSessionReadScope(store: StoreApi<AppState>, listener: () => void) {
  getSessionReadScope(store);
  const owner = owners.get(store)!;
  owner.listeners.add(listener);
  const unsubscribeClient = subscribeWebSocketClient(() => refreshScope(store));
  return () => {
    owner.listeners.delete(listener);
    unsubscribeClient();
  };
}

export function environmentReadIdentity(state: AppState, environmentId: string) {
  const attempt = state.workspaceRestoration.byEnvironmentId[environmentId];
  return JSON.stringify([attempt?.attemptId, attempt?.revision, attempt?.status]);
}
