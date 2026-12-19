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
  private forceNextRead = false;
  private backgroundNextRead = false;
  private revision = 0;
  private observedRevision: number | undefined;
  private initialized = false;
  private live = true;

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

  retire() {
    this.live = false;
    this.clearTimer();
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
    this.clearTimer();
    if (this.flight) {
      this.forceNextRead ||= force;
      this.backgroundNextRead ||= applyBackgroundDelay && !force;
      return;
    }
    if (this.listeners.size === 0 || !this.current()) return;
    this.schedule(delay, force, applyBackgroundDelay);
  };

  refetch = async () => {
    this.invalidate(0, true, false);
    await this.flight?.promise;
  };

  private schedule(delay: number, force = false, applyBackgroundDelay = false) {
    const backgroundDelay =
      force || !applyBackgroundDelay ? 0 : Math.max(0, this.options.backgroundDelay?.() ?? 0);
    const effectiveDelay = Math.max(delay, backgroundDelay);
    // A retry requested by the current fetch must wait for its flight to clear.
    if (effectiveDelay === 0 && !this.flight) {
      this.clearTimer();
      this.start();
      return;
    }
    if (
      this.timer !== null &&
      this.timerBaseDelay === delay &&
      this.timerEffectiveDelay === effectiveDelay &&
      this.timerForced === force &&
      this.timerBackground === applyBackgroundDelay
    ) {
      return;
    }
    this.clearTimer();
    this.timerBaseDelay = delay;
    this.timerEffectiveDelay = effectiveDelay;
    this.timerForced = force;
    this.timerBackground = applyBackgroundDelay;
    this.timer = setTimeout(() => {
      this.clearTimer();
      if (this.current() && this.scope.owns(this) && this.listeners.size > 0 && !this.flight) {
        this.start();
      }
    }, effectiveDelay);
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
