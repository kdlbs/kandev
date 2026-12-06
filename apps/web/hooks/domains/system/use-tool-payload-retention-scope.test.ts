import { act, cleanup, renderHook, waitFor } from "@testing-library/react";
import { createElement, Fragment, type ReactNode } from "react";
import type { StoreApi } from "zustand";
import { afterEach, beforeEach, expect, it, vi } from "vitest";
import { StateProvider, useAppStoreApi } from "@/components/state-provider";
import { SystemInfoQueryProvider } from "@/components/system-info-query-provider";
import type { AppState } from "@/lib/state/store";
import * as api from "@/lib/api/domains/tool-payload-retention-api";
import * as systemApi from "@/lib/api/domains/system-api";
import type { ToolPayloadRetentionStatus } from "@/lib/types/tool-payload-retention";
import { useBackups } from "./use-backups";
import { useToolPayloadRetention } from "./use-tool-payload-retention";

vi.mock("@/lib/api/domains/tool-payload-retention-api");
vi.mock("@/lib/api/domains/system-api", () => ({ fetchBackups: vi.fn() }));
const config = vi.hoisted(() => ({ apiBaseUrl: "https://backend.example" }));
vi.mock("@/lib/config", () => ({ getBackendConfig: () => ({ apiBaseUrl: config.apiBaseUrl }) }));

const AUTH = {
  mode: "enabled" as const,
  authenticated: true,
  user: {
    id: "user-1",
    email: "user@example.com",
    display_name: "User",
    role: "admin" as const,
    status: "active" as const,
  },
};
let currentStore: StoreApi<AppState> | undefined;
let observeBackups = false;

function StoreCapture() {
  currentStore = useAppStoreApi();
  return null;
}

function BackupObserver() {
  useBackups();
  return null;
}

function TestHarness({ children }: { children: ReactNode }) {
  return createElement(StateProvider, {
    initialState: { auth: AUTH },
    children: createElement(
      Fragment,
      null,
      createElement(StoreCapture),
      createElement(SystemInfoQueryProvider, {
        bootId: "retention-scope-test-boot",
        children: createElement(
          Fragment,
          null,
          observeBackups ? createElement(BackupObserver) : null,
          children,
        ),
      }),
    ),
  });
}

function renderRetentionHook() {
  return renderHook(useToolPayloadRetention, { wrapper: TestHarness });
}

const status: ToolPayloadRetentionStatus = {
  supported: true,
  policy: { enabled: false, age: { value: 3, unit: "months" }, revision: 0 },
  preparation: { state: "none", choice: "" },
};
const backupPolicy = {
  ...status.policy,
  enabled: true,
  age: { value: 4, unit: "months" as const },
  backup_choice: "backup" as const,
};

function preparationStatus(
  revision: number,
  state: ToolPayloadRetentionStatus["preparation"]["state"],
  choice: ToolPayloadRetentionStatus["preparation"]["choice"] = "backup",
): ToolPayloadRetentionStatus {
  const { backup_choice: _choice, ...policy } = backupPolicy;
  return { ...status, policy: { ...policy, revision }, preparation: { state, choice } };
}

function deferred<T>() {
  let resolve!: (value: T) => void;
  const promise = new Promise<T>((done) => {
    resolve = done;
  });
  return { promise, resolve };
}

beforeEach(() => {
  vi.resetAllMocks();
  currentStore = undefined;
  observeBackups = false;
  config.apiBaseUrl = "https://backend.example";
  vi.mocked(api.fetchToolPayloadRetention).mockResolvedValue(status);
  vi.mocked(systemApi.fetchBackups).mockResolvedValue([]);
});
afterEach(cleanup);

it("ignores a deferred save response from an obsolete auth identity", async () => {
  observeBackups = true;
  const { result } = renderRetentionHook();
  await waitFor(() => expect(result.current.status).toEqual(status));
  await waitFor(() => expect(systemApi.fetchBackups).toHaveBeenCalledOnce());
  vi.mocked(systemApi.fetchBackups).mockClear();
  const response = deferred<ToolPayloadRetentionStatus>();
  vi.mocked(api.saveToolPayloadRetention).mockReturnValueOnce(response.promise);
  let save!: Promise<ToolPayloadRetentionStatus>;
  act(() => {
    save = result.current.save(backupPolicy, { backupChoiceAttempt: true });
  });

  act(() =>
    currentStore?.getState().setAuthState({ ...AUTH, user: { ...AUTH.user, id: "user-2" } }),
  );
  await waitFor(() => expect(systemApi.fetchBackups).toHaveBeenCalledOnce());
  await waitFor(() => expect(api.fetchToolPayloadRetention).toHaveBeenCalledTimes(2));

  await act(async () => {
    response.resolve(preparationStatus(1, "ready"));
    await expect(save).resolves.toEqual(preparationStatus(1, "ready"));
  });
  expect(result.current.status).toEqual(status);
  expect(result.current.pending).toBe(false);
  expect(systemApi.fetchBackups).toHaveBeenCalledOnce();
});

it("ignores a deferred status read after an auth identity change", async () => {
  observeBackups = true;
  const { result } = renderRetentionHook();
  await waitFor(() => expect(result.current.status).toEqual(status));
  await waitFor(() => expect(systemApi.fetchBackups).toHaveBeenCalledOnce());
  vi.mocked(systemApi.fetchBackups).mockClear();
  const oldStatus = deferred<ToolPayloadRetentionStatus>();
  vi.mocked(api.fetchToolPayloadRetention).mockReturnValueOnce(oldStatus.promise);
  let reload!: Promise<void>;
  act(() => {
    reload = result.current.reload();
  });

  act(() =>
    currentStore?.getState().setAuthState({ ...AUTH, user: { ...AUTH.user, id: "user-2" } }),
  );
  await waitFor(() => expect(systemApi.fetchBackups).toHaveBeenCalledOnce());
  await waitFor(() => expect(api.fetchToolPayloadRetention).toHaveBeenCalledTimes(3));
  await act(async () => {
    oldStatus.resolve(preparationStatus(1, "failed"));
    await reload;
  });

  expect(result.current.status).toEqual(status);
  expect(systemApi.fetchBackups).toHaveBeenCalledOnce();
});

it("ignores a deferred cancellation response after an auth identity change", async () => {
  observeBackups = true;
  const { result } = renderRetentionHook();
  await waitFor(() => expect(result.current.status).toEqual(status));
  await waitFor(() => expect(systemApi.fetchBackups).toHaveBeenCalledOnce());
  vi.mocked(systemApi.fetchBackups).mockClear();
  vi.mocked(api.saveToolPayloadRetention).mockResolvedValueOnce(preparationStatus(1, "pending"));
  await act(async () => {
    await result.current.save(backupPolicy, { backupChoiceAttempt: true });
  });
  const response = deferred<ToolPayloadRetentionStatus>();
  vi.mocked(api.cancelToolPayloadRetention).mockReturnValueOnce(response.promise);
  let cancel!: Promise<ToolPayloadRetentionStatus>;
  act(() => {
    cancel = result.current.cancel("preparation-operation");
  });

  act(() =>
    currentStore?.getState().setAuthState({ ...AUTH, user: { ...AUTH.user, id: "user-2" } }),
  );
  await waitFor(() => expect(systemApi.fetchBackups).toHaveBeenCalledOnce());
  await waitFor(() => expect(api.fetchToolPayloadRetention).toHaveBeenCalledTimes(2));
  await act(async () => {
    response.resolve(preparationStatus(1, "none", ""));
    await expect(cancel).resolves.toEqual(preparationStatus(1, "none", ""));
  });

  expect(result.current.status).toEqual(status);
  expect(result.current.pending).toBe(false);
  expect(systemApi.fetchBackups).toHaveBeenCalledOnce();
});
