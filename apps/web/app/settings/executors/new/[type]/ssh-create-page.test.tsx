import { cleanup, fireEvent, render, screen, waitFor } from "@testing-library/react";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";

import { StateProvider } from "@/components/state-provider";
import { SettingsSaveProvider } from "@/components/settings/settings-save-provider";
import { SSHCreatePage } from "./ssh-create-page";
import {
  createExecutor,
  createExecutorProfile,
  deleteExecutor,
  fetchExecutor,
  fetchLocalGitIdentity,
  listRemoteCredentials,
  updateExecutor,
} from "@/lib/api/domains/settings-api";
import { listAgentConfigBundles } from "@/lib/api/domains/agent-config-api";

vi.mock("@/lib/api/domains/settings-api", () => ({
  createExecutor: vi.fn(),
  createExecutorProfile: vi.fn(),
  deleteExecutor: vi.fn(),
  fetchExecutor: vi.fn(),
  fetchLocalGitIdentity: vi.fn(),
  listRemoteCredentials: vi.fn(),
  updateExecutor: vi.fn(),
}));
vi.mock("@/lib/api/domains/agent-config-api", () => ({
  listAgentConfigBundles: vi.fn(),
}));
vi.mock("@/components/settings/ssh-connections/executor-editor", () => ({
  SSHConnectionEditor: ({ onSave }: { onSave: (config: unknown) => Promise<void> }) => (
    <button
      type="button"
      data-testid="ssh-save-button"
      onClick={() => {
        void onSave({
          name: "prod-box",
          connection_id: "conn-1",
          connection_stamp: "1",
          identity_source: "agent",
        }).catch(() => undefined);
      }}
    >
      Save
    </button>
  ),
}));

const push = vi.fn();
vi.mock("@/lib/routing/client-router", () => ({ useRouter: () => ({ push }) }));

const EXECUTOR_ID = "executor-1";
const NOW = "2026-09-17T00:00:00Z";

const EXECUTOR = {
  id: EXECUTOR_ID,
  name: "prod-box",
  type: "ssh" as const,
  status: "active" as const,
  is_system: false,
  config: { host: "10.0.0.5", host_fingerprint: "SHA256:abc" },
  created_at: NOW,
  updated_at: NOW,
};

const PROFILE = {
  id: "profile-1",
  executor_id: EXECUTOR_ID,
  name: "prod-box",
  prepare_script: "",
  cleanup_script: "",
  created_at: NOW,
  updated_at: NOW,
};

function clickSave() {
  fireEvent.click(screen.getAllByTestId("ssh-save-button")[0]);
}

function renderPage() {
  return render(
    <StateProvider initialState={{ executors: { items: [] } }}>
      <SettingsSaveProvider>
        <SSHCreatePage />
      </SettingsSaveProvider>
    </StateProvider>,
  );
}

beforeEach(() => {
  vi.mocked(fetchLocalGitIdentity).mockResolvedValue({
    user_name: "",
    user_email: "",
    detected: false,
  });
  vi.mocked(listRemoteCredentials).mockResolvedValue({ auth_specs: [] });
  vi.mocked(listAgentConfigBundles).mockResolvedValue({ bundles: [] });
  vi.mocked(updateExecutor).mockResolvedValue(undefined);
  vi.mocked(fetchExecutor).mockResolvedValue(EXECUTOR);
});

afterEach(() => {
  cleanup();
  vi.clearAllMocks();
});

describe("SSHCreatePage profile rollback", () => {
  it("reuses a retained parent when rollback is rejected, then saves once", async () => {
    vi.mocked(createExecutor).mockResolvedValue(EXECUTOR);
    vi.mocked(createExecutorProfile)
      .mockRejectedValueOnce(new Error("profile create failed"))
      .mockResolvedValueOnce(PROFILE);
    vi.mocked(deleteExecutor).mockResolvedValue({ success: false });

    renderPage();
    clickSave();

    await waitFor(() => expect(vi.mocked(createExecutorProfile)).toHaveBeenCalledTimes(1));
    expect(vi.mocked(createExecutor)).toHaveBeenCalledTimes(1);

    clickSave();

    await waitFor(() => expect(push).toHaveBeenCalledWith("/settings/executors/profile-1"));
    expect(vi.mocked(createExecutor)).toHaveBeenCalledTimes(1);
    expect(vi.mocked(updateExecutor)).toHaveBeenCalledWith(EXECUTOR_ID, {
      name: "prod-box",
      owner_user_id: null,
      config: { ssh_connection_id: "conn-1", ssh_connection_stamp: "1" },
    });
    expect(vi.mocked(createExecutorProfile).mock.calls.at(-1)?.[1]).toMatchObject({
      name: "prod-box",
      config: { auth_mode: "executor" },
    });
  });

  it("creates a new parent when the retained executor no longer exists", async () => {
    vi.mocked(createExecutor).mockResolvedValue(EXECUTOR);
    vi.mocked(createExecutorProfile)
      .mockRejectedValueOnce(new Error("profile create failed"))
      .mockResolvedValueOnce(PROFILE);
    vi.mocked(deleteExecutor).mockResolvedValue({ success: false });
    vi.mocked(fetchExecutor).mockRejectedValue(new Error("executor not found"));

    renderPage();
    clickSave();

    await waitFor(() => expect(vi.mocked(createExecutorProfile)).toHaveBeenCalledTimes(1));
    clickSave();

    await waitFor(() => expect(push).toHaveBeenCalledWith("/settings/executors/profile-1"));
    expect(vi.mocked(createExecutor)).toHaveBeenCalledTimes(2);
    expect(vi.mocked(updateExecutor)).not.toHaveBeenCalled();
  });
});
