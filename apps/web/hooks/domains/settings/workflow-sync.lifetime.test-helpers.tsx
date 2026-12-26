import type { ReactNode } from "react";
import { StateProvider } from "@/components/state-provider";
import { ToastProvider } from "@/components/toast-provider";
import type { ApiRequestOptions } from "@/lib/api/client";
import type { WorkflowSyncConfig } from "@/lib/types/workflow-sync";

export function Providers({ children }: { children: ReactNode }) {
  return (
    <StateProvider>
      <ToastProvider>{children}</ToastProvider>
    </StateProvider>
  );
}

export function config(workspace = "A", overrides: Partial<WorkflowSyncConfig> = {}) {
  return {
    workspace_id: workspace,
    provider: "github" as const,
    repo_owner: "team",
    repo_name: workspace,
    project_path: "",
    branch: "main",
    path: ".kandev/workflows",
    interval_seconds: 300,
    poll_enabled: true,
    last_ok: true,
    created_at: "2026-01-01T00:00:00Z",
    updated_at: "2026-01-01T00:00:00Z",
    ...overrides,
  };
}

export function deferred<T = unknown>() {
  let resolve!: (value: T) => void;
  let reject!: (reason: Error) => void;
  const promise = new Promise<T>((yes, no) => {
    resolve = yes;
    reject = no;
  });
  return { promise, resolve, reject };
}

const REVIEW_LOG_TITLE = "Review logs"; // i18n-exempt: fixture task title, not rendered UI copy

function blockerTask(workspace: string) {
  return {
    id: "task-1",
    workspace_id: workspace,
    workflow_id: "wf-old",
    workflow_step_id: "step-review",
    title: REVIEW_LOG_TITLE,
    updated_at: "2026-01-01T00:00:00Z",
    archived_at: null,
  };
}

function mockedTaskResponse(
  pathname: string,
  workspace: string,
  tasks: Map<string, Record<string, unknown>>,
) {
  const taskId = pathname.split("/").pop() ?? "";
  return tasks.get(taskId) ?? blockerTask(workspace);
}

// SYNC_PROVIDERS_RESPONSE is the built-in sync provider catalog: the dialog
// picker reads it on open, and like the status reads below it is incidental
// UI data, so it stays out of the request log the lifetime tests count.
const SYNC_PROVIDERS_RESPONSE = {
  providers: [
    { id: "github", plugin_contributed: false },
    { id: "gitlab", plugin_contributed: false },
  ],
};

function staticResponse(pathname: string) {
  if (pathname === "/api/v1/system/logs/frontend-errors") return Promise.resolve();
  if (pathname === "/api/v1/github/status") {
    return Promise.resolve({ authenticated: false, github_host: "github.com" });
  }
  if (
    pathname === "/api/v1/workflow-sync/providers" ||
    pathname === "/api/v1/prompt-sync/providers"
  ) {
    return Promise.resolve(SYNC_PROVIDERS_RESPONSE);
  }
  return undefined;
}

function readResponse(
  pathname: string,
  workspace: string,
  configs: Map<string, WorkflowSyncConfig | undefined>,
  tasks: Map<string, Record<string, unknown>>,
) {
  if (pathname.startsWith("/api/v1/tasks/")) {
    return Promise.resolve(mockedTaskResponse(pathname, workspace || "A", tasks));
  }
  return Promise.resolve(configs.get(workspace));
}

function writeResponse(
  pathname: string,
  workspace: string,
  options: ApiRequestOptions | undefined,
  configs: Map<string, WorkflowSyncConfig | undefined>,
) {
  if (pathname.endsWith("/sync")) {
    return Promise.resolve({ config: configs.get(workspace), result: { unchanged: false } });
  }
  const body = options?.init?.body;
  if (!body) return Promise.resolve(undefined);
  return Promise.resolve(config(workspace, JSON.parse(body as string)));
}

export function transport() {
  const configs = new Map<string, WorkflowSyncConfig | undefined>([
    ["A", config("A")],
    ["B", config("B")],
  ]);
  const requests: { workspace: string; method: string; path: string; body?: string }[] = [];
  const taskOverrides = new Map<string, Record<string, unknown>>();
  const setTask = (taskId: string, task: Record<string, unknown>) => {
    taskOverrides.set(taskId, task);
  };
  const holds: { method: string; path: string; response: ReturnType<typeof deferred> }[] = [];
  const pending: ReturnType<typeof deferred>[] = [];
  const hold = (method: string, path = "/api/v1/workflow-sync/config") => {
    const response = deferred();
    pending.push(response);
    holds.push({ method, path, response });
    return response;
  };
  const fetch = (path: string, options?: ApiRequestOptions) => {
    const url = new URL(path, "http://localhost");
    const staticResult = staticResponse(url.pathname);
    if (staticResult) return staticResult;
    const method = options?.init?.method ?? "GET";
    const workspace = url.searchParams.get("workspace_id") ?? "";
    requests.push({
      workspace,
      method,
      path: `${url.pathname}${url.search}`,
      body: options?.init?.body as string,
    });
    const held = holds.findIndex((entry) => entry.method === method && entry.path === url.pathname);
    if (held >= 0) return holds.splice(held, 1)[0].response.promise;
    if (method === "GET") return readResponse(url.pathname, workspace, configs, taskOverrides);
    if (method === "DELETE") return Promise.resolve({ deleted: true });
    return writeResponse(url.pathname, workspace, options, configs);
  };
  const drain = () => pending.forEach((response) => response.resolve(undefined));
  return { configs, requests, hold, fetch, drain, setTask };
}
