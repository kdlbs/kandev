import { act, cleanup, renderHook, waitFor } from "@testing-library/react";
import { afterEach, describe, expect, it, vi } from "vitest";
import { StateProvider, useAppStoreApi } from "@/components/state-provider";
import type { ReactNode } from "react";
import type { StoreApi } from "zustand";
import type { AppState } from "@/lib/state/store";
import type { AgentCapabilitiesSnapshot, AvailableAgent, HostSetup } from "@/lib/types/http";
import type { InstallJob } from "@/lib/state/slices/settings/types";
import { registerAgentsHandlers } from "@/lib/ws/handlers/agents";

const { installAgent, listInstallJobs, probeAgentCapabilities } = vi.hoisted(() => ({
  installAgent: vi.fn(),
  listInstallJobs: vi.fn(),
  probeAgentCapabilities: vi.fn(),
}));

vi.mock("@/lib/api", async (importOriginal) => ({
  ...(await importOriginal<typeof import("@/lib/api")>()),
  installAgent: (...args: unknown[]) => installAgent(...args),
  listInstallJobs: (...args: unknown[]) => listInstallJobs(...args),
  probeAgentCapabilities: (...args: unknown[]) => probeAgentCapabilities(...args),
}));

import { useAgentSetup } from "./use-agent-setup";

const AGENT = "claude-acp";
const AVAILABLE_UPDATED = "agent.available.updated";
const RUNTIME_ONE = "runtime-1";
const CHECKED_AT = "2026-11-01T00:00:00.000Z";

function installJob(overrides: Partial<InstallJob> = {}): InstallJob {
  return {
    job_id: "job-1",
    agent_name: AGENT,
    status: "running",
    output: "current output",
    started_at: CHECKED_AT,
    ...overrides,
  };
}

function capability(
  setupState: "ready" | "sign_in_required" | "unverified",
  overrides: Partial<HostSetup> = {},
) {
  return {
    agent_type: AGENT,
    status: "ok",
    host_setup: {
      state: setupState,
      reason_code: setupState,
      scope: "kandev_server",
      runtime_revision: `revision-${setupState}`,
      checked_at: CHECKED_AT,
      duration_ms: 1,
      ...overrides,
    },
  } as AgentCapabilitiesSnapshot;
}

function availableAgent(hostSetup: HostSetup, updatedAt = CHECKED_AT) {
  return {
    name: AGENT,
    display_name: "Claude Code",
    description: "Claude Code",
    supports_mcp: false,
    mcp_config_path: null,
    installation_paths: ["/usr/local/bin/claude"],
    available: true,
    matched_path: "/usr/local/bin/claude",
    capabilities: {
      supports_session_resume: false,
      supports_shell: true,
      supports_workspace_only: false,
    },
    install_script: "install claude",
    supports_local_install: false,
    host_setup: hostSetup,
    model_config: {
      default_model: "sonnet",
      available_models: [],
      supports_dynamic_models: false,
      status: "ok",
    },
    updated_at: updatedAt,
  } as AvailableAgent;
}

function renderAgentSetup(refresh: () => Promise<void>) {
  let store: StoreApi<AppState>;
  function CaptureStore({ children }: { children: ReactNode }) {
    store = useAppStoreApi();
    return children;
  }
  const rendered = renderHook(() => useAgentSetup(refresh), {
    wrapper: ({ children }) => (
      <StateProvider>
        <CaptureStore>{children}</CaptureStore>
      </StateProvider>
    ),
  });
  return { ...rendered, getStore: () => store };
}

afterEach(() => {
  cleanup();
  vi.clearAllMocks();
});

describe("useAgentSetup", () => {
  it("keeps a live install event when the earlier job snapshot arrives later", async () => {
    let resolveJobs!: (value: { jobs: InstallJob[] }) => void;
    listInstallJobs.mockReturnValueOnce(
      new Promise((resolve) => {
        resolveJobs = resolve;
      }),
    );
    const { result, getStore } = renderAgentSetup(vi.fn(async () => {}));
    await waitFor(() => expect(getStore().getState().upsertInstallJob).toBeDefined());
    act(() => getStore().getState().upsertInstallJob(installJob()));

    await act(async () => {
      resolveJobs({ jobs: [installJob({ status: "queued", output: "" })] });
    });

    expect(result.current.installJobs[AGENT]).toMatchObject({
      status: "running",
      output: "current output",
    });
  });

  it("ignores an earlier sign-in check when a newer check finishes first", async () => {
    listInstallJobs.mockResolvedValue({ jobs: [] });
    const refresh = vi.fn(async () => {});
    const { result } = renderAgentSetup(refresh);
    const pending: Array<(value: AgentCapabilitiesSnapshot) => void> = [];
    probeAgentCapabilities.mockImplementation(
      () => new Promise((resolve) => pending.push(resolve)),
    );

    let earlier!: Promise<unknown>;
    let latest!: Promise<unknown>;
    act(() => {
      earlier = result.current.checkSignIn(AGENT);
      latest = result.current.checkSignIn(AGENT);
    });

    await act(async () => {
      pending[1](capability("ready"));
      await latest;
    });
    await act(async () => {
      pending[0](capability("sign_in_required"));
      await earlier;
    });

    expect(result.current.checks[AGENT]).toMatchObject({
      status: "checked",
      setup: { state: "ready" },
    });
    expect(refresh).toHaveBeenCalledTimes(1);
  });

  it("keeps a server install job when the enqueue response fails", async () => {
    listInstallJobs.mockResolvedValue({ jobs: [] });
    let rejectInstall!: (error: Error) => void;
    installAgent.mockReturnValueOnce(
      new Promise((_, reject) => {
        rejectInstall = reject;
      }),
    );
    const { result, getStore } = renderAgentSetup(vi.fn(async () => {}));

    let installing!: Promise<void>;
    act(() => {
      installing = result.current.install(AGENT);
    });
    const serverJob = installJob({ job_id: "server-job", status: "running" });
    act(() => {
      getStore().getState().upsertInstallJob(serverJob);
    });

    await act(async () => {
      rejectInstall(new Error("network unavailable"));
      await installing;
    });

    expect(result.current.installJobs[AGENT]).toMatchObject({
      job_id: "server-job",
      status: "running",
    });
  });

  it("refreshes the agent lists after a successful install", async () => {
    listInstallJobs.mockResolvedValue({ jobs: [] });
    installAgent.mockResolvedValue(installJob({ status: "queued", output: "" }));
    const refresh = vi.fn(async () => {});
    const { result, getStore } = renderAgentSetup(refresh);

    await act(async () => {
      await result.current.install(AGENT);
    });
    act(() => {
      // The real completion arrives through the same store path as the WS event.
      const job = installJob({ status: "succeeded", output: "installed" });
      getStore().getState().upsertInstallJob(job);
    });

    await waitFor(() => expect(refresh).toHaveBeenCalledTimes(1));
  });
});

describe("useAgentSetup install transition", () => {
  it("keeps the initiating install job through the availability broadcast", async () => {
    listInstallJobs.mockResolvedValue({ jobs: [] });
    let resolveInstall!: (job: InstallJob) => void;
    installAgent.mockReturnValueOnce(new Promise((resolve) => (resolveInstall = resolve)));
    const { result, getStore } = renderAgentSetup(vi.fn(async () => {}));
    const handlers = registerAgentsHandlers(getStore());
    const queuedJob = installJob({ status: "queued", output: "" });

    let installing!: Promise<void>;
    act(() => {
      installing = result.current.install(AGENT);
    });
    act(() => {
      handlers["agent.install.started"]!({
        type: "notification",
        action: "agent.install.started",
        payload: queuedJob,
      });
    });

    const finishedJob = installJob({
      status: "succeeded",
      output: "installed",
      finished_at: "2026-11-01T00:01:00.000Z",
    });
    act(() => {
      handlers["agent.install.finished"]!({
        type: "notification",
        action: "agent.install.finished",
        payload: finishedJob,
      });
      handlers[AVAILABLE_UPDATED]!({
        type: "notification",
        action: AVAILABLE_UPDATED,
        payload: {
          agents: [
            availableAgent({
              state: "sign_in_required",
              reason_code: "not_signed_in",
              scope: "kandev_server",
              runtime_revision: "revision-installed",
              checked_at: "2026-11-01T00:01:01.000Z",
            }),
          ],
        },
      });
    });

    expect(result.current.initiatedInstallJobIds[AGENT]).toBe(finishedJob.job_id);
    expect(result.current.installJobs[AGENT]).toMatchObject({
      job_id: finishedJob.job_id,
      status: "succeeded",
      output: "installed",
    });

    await act(async () => {
      resolveInstall(queuedJob);
      await installing;
    });

    expect(result.current.initiatedInstallJobIds[AGENT]).toBe(finishedJob.job_id);
    expect(result.current.installJobs[AGENT]).toMatchObject({
      job_id: finishedJob.job_id,
      status: "succeeded",
      output: "installed",
    });
  });
});

describe("useAgentSetup runtime change", () => {
  it("does not let a delayed check publish after the runtime changes", async () => {
    listInstallJobs.mockResolvedValue({ jobs: [] });
    const { result, getStore } = renderAgentSetup(vi.fn(async () => {}));
    const handlers = registerAgentsHandlers(getStore());
    const publishAvailable = (hostSetup: HostSetup) => {
      handlers[AVAILABLE_UPDATED]!({
        type: "notification",
        action: AVAILABLE_UPDATED,
        payload: { agents: [availableAgent(hostSetup)] },
      });
    };
    publishAvailable({
      state: "sign_in_required",
      reason_code: "not_signed_in",
      scope: "kandev_server",
      runtime_revision: RUNTIME_ONE,
      checked_at: CHECKED_AT,
    });
    let resolveProbe!: (snapshot: AgentCapabilitiesSnapshot) => void;
    probeAgentCapabilities.mockReturnValueOnce(new Promise((resolve) => (resolveProbe = resolve)));

    let check!: Promise<unknown>;
    act(() => {
      check = result.current.checkSignIn(AGENT);
    });
    expect(result.current.checks[AGENT]).toMatchObject({ status: "checking" });

    act(() => {
      publishAvailable({
        state: "unverified",
        reason_code: "runtime_changed",
        scope: "kandev_server",
        runtime_revision: "runtime-2",
        checked_at: "2026-11-01T00:00:30.000Z",
      });
    });

    await act(async () => {
      resolveProbe(capability("ready", { runtime_revision: RUNTIME_ONE }));
      await check;
    });

    expect(result.current.checks[AGENT]).toBeUndefined();
  });
});

it("refreshes the catalog when a probe returns another runtime", async () => {
  listInstallJobs.mockResolvedValue({ jobs: [] });
  const refresh = vi.fn(async () => {});
  const { result, getStore } = renderAgentSetup(refresh);
  const handlers = registerAgentsHandlers(getStore());
  act(() =>
    handlers[AVAILABLE_UPDATED]!({
      type: "notification",
      action: AVAILABLE_UPDATED,
      payload: {
        agents: [
          availableAgent({
            state: "sign_in_required",
            scope: "kandev_server",
            reason_code: "not_signed_in",
            runtime_revision: RUNTIME_ONE,
            checked_at: CHECKED_AT,
          }),
        ],
      },
    }),
  );
  probeAgentCapabilities.mockResolvedValueOnce(
    capability("ready", { runtime_revision: "different" }),
  );
  await act(async () => {
    await result.current.checkSignIn(AGENT);
  });
  expect(result.current.checks[AGENT]).toBeUndefined();
  expect(refresh).toHaveBeenCalledTimes(1);
});

describe("useAgentSetup newer snapshot", () => {
  it("retires a manual result when a newer host snapshot arrives after it", async () => {
    listInstallJobs.mockResolvedValue({ jobs: [] });
    const storeRef: { current?: StoreApi<AppState> } = {};
    const refresh = vi.fn(async () => {
      const store = storeRef.current;
      if (!store) throw new Error("Expected the setup store before refreshing");
      registerAgentsHandlers(store)[AVAILABLE_UPDATED]!({
        type: "notification",
        action: AVAILABLE_UPDATED,
        payload: {
          agents: [
            availableAgent(
              {
                state: "sign_in_required",
                reason_code: "not_signed_in",
                scope: "kandev_server",
                runtime_revision: RUNTIME_ONE,
                checked_at: "2026-11-01T00:02:00.000Z",
              },
              "2026-11-01T00:02:00.000Z",
            ),
          ],
        },
      });
    });
    const rendered = renderAgentSetup(refresh);
    const store = rendered.getStore();
    storeRef.current = store;
    registerAgentsHandlers(store)[AVAILABLE_UPDATED]!({
      type: "notification",
      action: AVAILABLE_UPDATED,
      payload: {
        agents: [
          availableAgent({
            state: "sign_in_required",
            reason_code: "not_signed_in",
            scope: "kandev_server",
            runtime_revision: RUNTIME_ONE,
            checked_at: CHECKED_AT,
          }),
        ],
      },
    });
    probeAgentCapabilities.mockResolvedValueOnce(
      capability("ready", {
        runtime_revision: RUNTIME_ONE,
        checked_at: "2026-11-01T00:01:00.000Z",
      }),
    );

    await act(async () => {
      await rendered.result.current.checkSignIn(AGENT);
    });

    expect(refresh).toHaveBeenCalledTimes(1);
    expect(rendered.result.current.checks[AGENT]).toBeUndefined();
  });

  it("rejects an in-flight result older than the current host snapshot", async () => {
    listInstallJobs.mockResolvedValue({ jobs: [] });
    const { result, getStore } = renderAgentSetup(vi.fn(async () => {}));
    const handlers = registerAgentsHandlers(getStore());
    const publishAvailable = (checkedAt: string) => {
      handlers[AVAILABLE_UPDATED]!({
        type: "notification",
        action: AVAILABLE_UPDATED,
        payload: {
          agents: [
            availableAgent(
              {
                state: "sign_in_required",
                reason_code: "not_signed_in",
                scope: "kandev_server",
                runtime_revision: RUNTIME_ONE,
                checked_at: checkedAt,
              },
              checkedAt,
            ),
          ],
        },
      });
    };
    publishAvailable(CHECKED_AT);
    let resolveProbe!: (snapshot: AgentCapabilitiesSnapshot) => void;
    probeAgentCapabilities.mockReturnValueOnce(new Promise((resolve) => (resolveProbe = resolve)));

    let check!: Promise<unknown>;
    act(() => {
      check = result.current.checkSignIn(AGENT);
    });
    act(() => {
      publishAvailable("2026-11-01T00:01:00.000Z");
    });
    await act(async () => {
      resolveProbe(capability("ready", { runtime_revision: RUNTIME_ONE }));
      await check;
    });

    expect(result.current.checks[AGENT]).toBeUndefined();
  });
});
