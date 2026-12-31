/**
 * Host implementation of `host.dataV1`: live browser reads for typed plugin
 * views. Every read is authorized by the server; the store only supplies
 * selection and change hints, never cached grants or values.
 */
import type { StoreApi } from "zustand";
import type {
  PluginDataOpenTask,
  PluginDataOpenTasks,
  PluginDataOpenTasksResource,
  PluginDataPage,
  PluginDataResource,
  PluginDataResult,
  PluginDataSession,
  PluginDataSnapshot,
  PluginDataStatus,
  PluginDataTask,
  PluginDataV1,
} from "@kdlbs/plugin-sdk";
import { ApiError, fetchJson } from "@/lib/api/client";
import { linkToTask } from "@/lib/links";
import { softNavigate } from "@/lib/routing/client-router";
import type { AppState } from "@/lib/state/store";

type DataErrorCode = Extract<PluginDataSnapshot<unknown>, { kind: "error" }>["code"];
type Selection = { workspaceId: string; sessionId: string };

type ResourceConfig<T> = {
  empty: () => T;
  key: (state: AppState) => string | null;
  hint: (state: AppState) => string;
  load: (signal: AbortSignal) => Promise<T>;
  onKeyChange?: (key: string | null) => void;
};

type InFlight = { controller: AbortController; promise: Promise<void> };

const LOADING: PluginDataSnapshot<never> = { kind: "loading" };
const CONNECTED = "connected";
const OPEN_TASKS_PAGE = 50;
const OPEN_TASKS_MAX = 200;
const EMPTY_OPEN_TASKS: PluginDataOpenTasks = { items: [], total: 0 };

/**
 * The viewer's explicit ordinary chat in the active workspace: an active
 * selection with a recorded revision, else the remembered chat. Never falls
 * back to another tab.
 */
function selectedChat(state: AppState): Selection | null {
  const workspaceId = state.workspaces.activeId;
  if (!workspaceId) return null;
  const quickChat = state.quickChat;
  const chats = quickChat.sessions.filter(
    (session) => session.workspaceId === workspaceId && (session.kind ?? "chat") === "chat",
  );
  const revision = quickChat.selectionRevisionByWorkspace[workspaceId] ?? 0;
  if (revision > 0) {
    const active = chats.find((session) => session.sessionId === quickChat.activeSessionId);
    if (active) return { workspaceId, sessionId: active.sessionId };
  }
  const remembered = quickChat.rememberedSelectionByWorkspace[workspaceId]?.chat;
  if (!remembered) return null;
  const match = chats.find((session) => session.sessionId === remembered);
  return match ? { workspaceId, sessionId: match.sessionId } : null;
}

function dataErrorCode(error: unknown): DataErrorCode {
  if (!(error instanceof ApiError)) return "offline";
  if (error.status === 403) return "denied";
  if (error.status === 400) {
    const body = error.body as { code?: unknown } | null | undefined;
    return body?.code === "invalidCursor" ? "invalidCursor" : "unavailable";
  }
  return "unavailable";
}

function dataUrl(
  pluginId: string,
  resource: string,
  query: Record<string, string | undefined>,
): string {
  const params = new URLSearchParams();
  for (const [name, value] of Object.entries(query)) {
    if (value) params.set(name, value);
  }
  const search = params.toString();
  const path = `/api/plugins/${encodeURIComponent(pluginId)}/data/v1/${resource}`;
  return search ? `${path}?${search}` : path;
}

async function fetchSelectedAgent(
  pluginId: string,
  selection: Selection,
  signal: AbortSignal,
): Promise<PluginDataStatus | null> {
  const url = dataUrl(pluginId, "selected-agent", {
    workspace_id: selection.workspaceId,
    session_id: selection.sessionId,
  });
  const body = await fetchJson<{ value: PluginDataStatus | null }>(url, {
    cache: "no-store",
    init: { signal },
  });
  if (!body.value) return null;
  return { agentLabel: body.value.agentLabel, state: body.value.state };
}

async function fetchTasks(
  pluginId: string,
  workspaceId: string,
  workflowId: string,
  cursor: string | undefined,
  signal: AbortSignal,
): Promise<PluginDataPage<PluginDataTask>> {
  const url = dataUrl(pluginId, "tasks", {
    workspace_id: workspaceId,
    workflow_id: workflowId,
    cursor,
  });
  const body = await fetchJson<{ value: PluginDataPage<PluginDataTask> | null }>(url, {
    cache: "no-store",
    init: { signal },
  });
  return body.value ?? { items: [] };
}

async function fetchSessions(
  pluginId: string,
  workspaceId: string,
  taskId: string,
  cursor: string | undefined,
  signal: AbortSignal,
): Promise<PluginDataPage<PluginDataSession>> {
  const url = dataUrl(pluginId, "sessions", {
    workspace_id: workspaceId,
    task_id: taskId,
    cursor,
  });
  const body = await fetchJson<{ value: PluginDataPage<PluginDataSession> | null }>(url, {
    cache: "no-store",
    init: { signal },
  });
  return body.value ?? { items: [] };
}

async function fetchOpenTasks(
  pluginId: string,
  workspaceId: string,
  limit: number,
  signal: AbortSignal,
): Promise<PluginDataOpenTasks> {
  const url = dataUrl(pluginId, "tasks", {
    workspace_id: workspaceId,
    view: "open",
    limit: String(limit),
  });
  const body = await fetchJson<{ value: PluginDataOpenTasks | null }>(url, {
    cache: "no-store",
    init: { signal },
  });
  const value = body.value;
  if (!value) return EMPTY_OPEN_TASKS;
  return {
    items: (value.items ?? []) as readonly PluginDataOpenTask[],
    total: value.total ?? 0,
    ...(Array.isArray(value.steps) ? { steps: value.steps } : {}),
  };
}

type KanbanTask = AppState["kanban"]["tasks"][number];
type StoredSession = AppState["taskSessions"]["items"][string];

function kanbanTaskFingerprint(tasks: readonly KanbanTask[]): string {
  return tasks
    .map((task) =>
      [
        task.id,
        task.workflowId,
        task.workflowStepId,
        task.position,
        task.title,
        task.state ?? "",
        task.updatedAt ?? "",
      ].join(":"),
    )
    .join("|");
}

function workflowKanbanHint(state: AppState, workflowId: string): string {
  const parts: string[] = [];
  if (state.kanban.workflowId === workflowId) {
    parts.push(kanbanTaskFingerprint(state.kanban.tasks));
  }
  const snapshot = state.kanbanMulti.snapshots[workflowId];
  if (snapshot) parts.push(kanbanTaskFingerprint(snapshot.tasks));
  return parts.join("||");
}

function sessionFingerprint(sessions: readonly StoredSession[]): string {
  return sessions
    .map((session) =>
      [
        session.id,
        session.task_id,
        session.state,
        session.updated_at ?? "",
        session.name ?? "",
        session.agent_profile_id ?? "",
      ].join(":"),
    )
    .sort()
    .join("|");
}

function taskSessionsHint(state: AppState, taskId: string): string {
  const fromItems = Object.values(state.taskSessions.items).filter(
    (session) => session.task_id === taskId,
  );
  const listed = state.taskSessionsByTask.itemsByTaskId[taskId] ?? [];
  return `${sessionFingerprint(fromItems)}||${sessionFingerprint(listed)}`;
}

function openTaskSessionFingerprint(sessions: readonly StoredSession[]): string {
  return sessions
    .map((session) => [session.id, session.task_id, session.state].join(":"))
    .sort()
    .join("|");
}

function openTasksHint(state: AppState): string {
  const workspaceId = state.workspaces.activeId;
  if (!workspaceId) return "";
  const revision = state.sidebarArchivedTasks?.revisionByWorkspaceId?.[workspaceId] ?? 0;
  return `${revision}|${openTaskSessionFingerprint(Object.values(state.taskSessions?.items ?? {}))}`;
}

/**
 * One shared live read. Subscribers share a single store hint subscription and
 * request; the snapshot is replaced only when its value changes, and late
 * replies from an older selection are dropped by generation.
 */
class DataResource<T> implements PluginDataResource<T> {
  private snapshot: PluginDataSnapshot<T> = LOADING;
  private readonly listeners = new Set<() => void>();
  private unsubscribeStore: (() => void) | null = null;
  private inFlight: InFlight | null = null;
  private generation = 0;
  private dirty = false;
  private key: string | null = null;
  private hint = "";
  private connection = "";
  private disposed = false;

  constructor(
    private readonly storeApi: StoreApi<AppState>,
    private readonly config: ResourceConfig<T>,
  ) {}

  readonly getSnapshot = (): PluginDataSnapshot<T> => this.snapshot;

  readonly subscribe = (onChange: () => void): (() => void) => {
    if (this.disposed) return () => {};
    this.listeners.add(onChange);
    if (this.listeners.size === 1) this.activate();
    return () => this.release(onChange);
  };

  readonly refetch = (): Promise<void> => {
    if (this.disposed || this.listeners.size === 0) return Promise.resolve();
    if (this.inFlight) {
      this.dirty = true;
      return this.inFlight.promise;
    }
    const state = this.storeApi.getState();
    const key = this.config.key(state);
    this.key = key;
    this.hint = this.config.hint(state);
    this.connection = state.connection.status;
    if (key === null) {
      this.setSnapshot({ kind: "ready", value: this.config.empty() });
      return Promise.resolve();
    }
    return this.startFetch(this.snapshot.kind === "ready");
  };

  dispose(): void {
    if (this.disposed) return;
    this.disposed = true;
    this.listeners.clear();
    this.stopListening();
    this.invalidate();
    this.setSnapshot(LOADING);
  }

  private activate(): void {
    const state = this.storeApi.getState();
    this.key = this.config.key(state);
    this.hint = this.config.hint(state);
    this.connection = state.connection.status;
    this.unsubscribeStore = this.storeApi.subscribe(() => this.onStoreChange());
    if (this.key === null) {
      this.setSnapshot({ kind: "ready", value: this.config.empty() });
      return;
    }
    void this.startFetch(false);
  }

  private release(onChange: () => void): void {
    if (!this.listeners.delete(onChange) || this.listeners.size > 0) return;
    this.stopListening();
    this.invalidate();
    this.setSnapshot(LOADING);
  }

  private stopListening(): void {
    this.unsubscribeStore?.();
    this.unsubscribeStore = null;
  }

  private onStoreChange(): void {
    if (this.disposed) return;
    const state = this.storeApi.getState();
    const key = this.config.key(state);
    const hint = this.config.hint(state);
    const connection = state.connection.status;
    const previousKey = this.key;
    const previousHint = this.hint;
    const previousConnection = this.connection;
    this.key = key;
    this.hint = hint;
    this.connection = connection;
    if (key !== previousKey) {
      this.handleKeyChange(key);
    } else if (connection !== previousConnection) {
      this.handleConnectionChange(previousConnection, connection);
    } else if (hint !== previousHint) {
      this.handleHintChange();
    }
  }

  private handleKeyChange(key: string | null): void {
    this.invalidate();
    this.config.onKeyChange?.(key);
    if (key === null) {
      this.setSnapshot({ kind: "ready", value: this.config.empty() });
      return;
    }
    void this.startFetch(false);
  }

  private handleConnectionChange(previous: string, next: string): void {
    if (next === CONNECTED) {
      if (this.key === null) return;
      if (this.inFlight) {
        this.dirty = true;
        return;
      }
      void this.startFetch(this.snapshot.kind === "ready");
      return;
    }
    const hadData =
      previous === CONNECTED || this.inFlight !== null || this.snapshot.kind === "ready";
    if (!hadData || this.key === null) return;
    this.invalidate();
    this.setSnapshot({ kind: "error", code: "offline" });
  }

  private handleHintChange(): void {
    if (this.key === null) return;
    if (this.inFlight) {
      this.dirty = true;
      return;
    }
    if (this.snapshot.kind === "ready") void this.startFetch(true);
  }

  private invalidate(): void {
    this.generation += 1;
    this.inFlight?.controller.abort();
    this.inFlight = null;
    this.dirty = false;
  }

  private startFetch(keepSnapshot: boolean): Promise<void> {
    this.invalidate();
    const controller = new AbortController();
    const generation = this.generation;
    if (!keepSnapshot) this.setSnapshot(LOADING);
    const slot: InFlight = { controller, promise: Promise.resolve() };
    this.inFlight = slot;
    slot.promise = this.runFetch(generation, slot);
    return slot.promise;
  }

  private async runFetch(generation: number, slot: InFlight): Promise<void> {
    for (;;) {
      let value: T;
      try {
        value = await this.config.load(slot.controller.signal);
      } catch (error) {
        if (generation !== this.generation) return;
        this.inFlight = null;
        this.dirty = false;
        this.setSnapshot({ kind: "error", code: dataErrorCode(error) });
        return;
      }
      if (generation !== this.generation) return;
      this.setSnapshot({ kind: "ready", value });
      if (!this.dirty) {
        this.inFlight = null;
        return;
      }
      this.dirty = false;
    }
  }

  private setSnapshot(next: PluginDataSnapshot<T>): void {
    if (this.snapshot === next) return;
    this.snapshot = next;
    for (const listener of [...this.listeners]) listener();
  }
}

type Disposable = { dispose(): void };

class OpenTasksHandle implements PluginDataOpenTasksResource, Disposable {
  private limit = OPEN_TASKS_PAGE;
  private disposed = false;
  private readonly inner: DataResource<PluginDataOpenTasks>;

  constructor(pluginId: string, storeApi: StoreApi<AppState>) {
    this.inner = new DataResource(storeApi, {
      empty: () => EMPTY_OPEN_TASKS,
      key: (state) => state.workspaces.activeId,
      hint: openTasksHint,
      onKeyChange: () => {
        this.limit = OPEN_TASKS_PAGE;
      },
      load: async (signal) => {
        const workspaceId = storeApi.getState().workspaces.activeId;
        if (!workspaceId) return EMPTY_OPEN_TASKS;
        return fetchOpenTasks(pluginId, workspaceId, this.limit, signal);
      },
    });
  }

  readonly getSnapshot = (): PluginDataSnapshot<PluginDataOpenTasks> => this.inner.getSnapshot();

  readonly subscribe = (onChange: () => void): (() => void) => this.inner.subscribe(onChange);

  readonly refetch = (): Promise<void> => this.inner.refetch();

  readonly loadMore = async (): Promise<void> => {
    if (this.disposed) return;
    const next = Math.min(this.limit + OPEN_TASKS_PAGE, OPEN_TASKS_MAX);
    if (next === this.limit) return;
    this.limit = next;
    await this.inner.refetch();
  };

  dispose(): void {
    this.disposed = true;
    this.inner.dispose();
  }
}

class PluginDataRuntime {
  private readonly selected: DataResource<PluginDataStatus | null>;
  private openTasksResource: OpenTasksHandle | null = null;
  private readonly resources = new Set<Disposable>();
  private readonly taskResources = new Map<string, DataResource<PluginDataPage<PluginDataTask>>>();
  private readonly sessionResources = new Map<
    string,
    DataResource<PluginDataPage<PluginDataSession>>
  >();
  private disposed = false;

  constructor(
    readonly pluginId: string,
    private readonly storeApi: StoreApi<AppState>,
  ) {
    this.selected = this.track(
      new DataResource(storeApi, {
        empty: () => null,
        key: (state) => {
          const selection = selectedChat(state);
          return selection ? `${selection.workspaceId}\n${selection.sessionId}` : null;
        },
        hint: (state) => {
          const selection = selectedChat(state);
          return selection ? (state.taskSessions.items[selection.sessionId]?.state ?? "") : "";
        },
        load: async (signal) => {
          const selection = selectedChat(this.storeApi.getState());
          if (!selection) return null;
          return fetchSelectedAgent(this.pluginId, selection, signal);
        },
      }),
    );
  }

  readonly selectedAgent = (): PluginDataResource<PluginDataStatus | null> => this.selected;

  readonly openTasks = (): PluginDataOpenTasksResource => {
    if (!this.openTasksResource) {
      this.openTasksResource = this.track(new OpenTasksHandle(this.pluginId, this.storeApi));
    }
    return this.openTasksResource;
  };

  readonly tasks = (
    workflowId: string,
    cursor?: string,
  ): PluginDataResource<PluginDataPage<PluginDataTask>> => {
    const cacheKey = `${workflowId}\n${cursor ?? ""}`;
    let resource = this.taskResources.get(cacheKey);
    if (!resource) {
      resource = this.track(
        new DataResource<PluginDataPage<PluginDataTask>>(this.storeApi, {
          empty: () => ({ items: [] }),
          key: (state) => {
            const workspaceId = state.workspaces.activeId;
            return workspaceId ? `${workspaceId}\n${workflowId}\n${cursor ?? ""}` : null;
          },
          hint: (state) => workflowKanbanHint(state, workflowId),
          load: async (signal) => {
            const workspaceId = this.storeApi.getState().workspaces.activeId;
            if (!workspaceId) return { items: [] };
            return fetchTasks(this.pluginId, workspaceId, workflowId, cursor, signal);
          },
        }),
      );
      this.taskResources.set(cacheKey, resource);
    }
    return resource;
  };

  readonly sessions = (
    taskId: string,
    cursor?: string,
  ): PluginDataResource<PluginDataPage<PluginDataSession>> => {
    const cacheKey = `${taskId}\n${cursor ?? ""}`;
    let resource = this.sessionResources.get(cacheKey);
    if (!resource) {
      resource = this.track(
        new DataResource<PluginDataPage<PluginDataSession>>(this.storeApi, {
          empty: () => ({ items: [] }),
          key: (state) => {
            const workspaceId = state.workspaces.activeId;
            return workspaceId ? `${workspaceId}\n${taskId}\n${cursor ?? ""}` : null;
          },
          hint: (state) => taskSessionsHint(state, taskId),
          load: async (signal) => {
            const workspaceId = this.storeApi.getState().workspaces.activeId;
            if (!workspaceId) return { items: [] };
            return fetchSessions(this.pluginId, workspaceId, taskId, cursor, signal);
          },
        }),
      );
      this.sessionResources.set(cacheKey, resource);
    }
    return resource;
  };

  readonly openTask = async (taskId: string, sessionId?: string): Promise<PluginDataResult> => {
    const workspaceId = this.storeApi.getState().workspaces.activeId;
    if (!workspaceId || !taskId || this.disposed) return "unavailable";
    let result: string;
    try {
      const body = await fetchJson<{ value: string }>(
        dataUrl(this.pluginId, "open-target", {
          workspace_id: workspaceId,
          task_id: taskId,
          session_id: sessionId,
        }),
        { cache: "no-store" },
      );
      result = body.value;
    } catch (error) {
      return error instanceof ApiError && error.status === 403 ? "denied" : "unavailable";
    }
    if (result !== "ok") return "unavailable";
    if (this.disposed || this.storeApi.getState().workspaces.activeId !== workspaceId) {
      return "unavailable";
    }
    softNavigate(linkToTask(taskId, sessionId ? { sessionId } : undefined));
    return "ok";
  };

  readonly openChat = async (): Promise<PluginDataResult> => {
    if (this.disposed) return "unavailable";
    const state = this.storeApi.getState();
    const workspaceId = state.workspaces.activeId;
    if (!workspaceId) return "unavailable";
    const selection = selectedChat(state);
    state.openQuickChat(selection?.sessionId ?? "", workspaceId, undefined, "chat");
    return "ok";
  };

  dispose(): void {
    if (this.disposed) return;
    this.disposed = true;
    for (const resource of this.resources) resource.dispose();
    this.resources.clear();
    this.openTasksResource = null;
    this.taskResources.clear();
    this.sessionResources.clear();
  }

  private track<T extends Disposable>(resource: T): T {
    if (this.disposed) resource.dispose();
    else this.resources.add(resource);
    return resource;
  }
}

const runtimesByPlugin = new Map<string, Set<PluginDataRuntime>>();
const runtimeByApi = new WeakMap<PluginDataV1, PluginDataRuntime>();

export function buildPluginDataApi(pluginId: string, storeApi: StoreApi<AppState>): PluginDataV1 {
  const runtime = new PluginDataRuntime(pluginId, storeApi);
  const api: PluginDataV1 = {
    selectedAgent: runtime.selectedAgent,
    tasks: runtime.tasks,
    sessions: runtime.sessions,
    openTasks: runtime.openTasks,
    openTask: runtime.openTask,
    openChat: runtime.openChat,
  };
  runtimeByApi.set(api, runtime);
  let runtimes = runtimesByPlugin.get(pluginId);
  if (!runtimes) {
    runtimes = new Set();
    runtimesByPlugin.set(pluginId, runtimes);
  }
  runtimes.add(runtime);
  return api;
}

function disposeRuntime(runtime: PluginDataRuntime): void {
  runtime.dispose();
  const runtimes = runtimesByPlugin.get(runtime.pluginId);
  runtimes?.delete(runtime);
  if (runtimes?.size === 0) runtimesByPlugin.delete(runtime.pluginId);
}

/** Aborts and clears every data read created for one plugin when it unloads. */
export function clearPluginDataResources(pluginId: string): void {
  const runtimes = runtimesByPlugin.get(pluginId);
  if (!runtimes) return;
  runtimesByPlugin.delete(pluginId);
  for (const runtime of [...runtimes]) runtime.dispose();
}

/** Aborts and clears the reads of one host API instance when its generation retires. */
export function disposePluginDataApi(api: PluginDataV1): void {
  const runtime = runtimeByApi.get(api);
  if (!runtime) return;
  runtimeByApi.delete(api);
  disposeRuntime(runtime);
}
