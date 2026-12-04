import { cleanup, fireEvent, render, screen, waitFor } from "@testing-library/react";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";

import { StateProvider } from "@/components/state-provider";
import { SettingsSaveProvider } from "@/components/settings/settings-save-provider";
import { SSHCreatePage } from "./ssh-create-page";
import {
  createExecutor,
  createExecutorProfile,
  deleteExecutor,
  fetchLocalGitIdentity,
  listRemoteCredentials,
  updateExecutor,
} from "@/lib/api/domains/settings-api";
import { listAgentConfigBundles } from "@/lib/api/domains/agent-config-api";
import { testSSHConnection } from "@/lib/api/domains/ssh-api";

vi.mock("@/lib/api/domains/settings-api", () => ({
  createExecutor: vi.fn(),
  createExecutorProfile: vi.fn(),
  deleteExecutor: vi.fn(),
  fetchLocalGitIdentity: vi.fn(),
  listRemoteCredentials: vi.fn(),
  updateExecutor: vi.fn(),
}));
vi.mock("@/lib/api/domains/agent-config-api", () => ({
  listAgentConfigBundles: vi.fn(),
}));
vi.mock("@/lib/api/domains/ssh-api", () => ({
  testSSHConnection: vi.fn(),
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

async function testTrustAndSave() {
  vi.mocked(testSSHConnection).mockResolvedValue({
    success: true,
    fingerprint: "SHA256:abc",
    steps: [{ name: "SSH connection", success: true, duration_ms: 1 }],
    total_duration_ms: 1,
  });

  fireEvent.change(screen.getByTestId("ssh-input-name"), { target: { value: "prod-box" } });
  fireEvent.change(screen.getByTestId("ssh-input-host"), { target: { value: "10.0.0.5" } });
  fireEvent.click(screen.getAllByTestId("ssh-test-button")[0]);

  await waitFor(() => expect(vi.mocked(testSSHConnection)).toHaveBeenCalled());
  fireEvent.click(screen.getAllByTestId("ssh-trust-checkbox")[0]);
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
    await testTrustAndSave();

    await waitFor(() => expect(vi.mocked(createExecutorProfile)).toHaveBeenCalledTimes(1));
    expect((await screen.findByTestId("ssh-error")).textContent).toContain("profile create failed");
    expect(vi.mocked(createExecutor)).toHaveBeenCalledTimes(1);

    fireEvent.click(screen.getAllByTestId("ssh-save-button")[0]);

    await waitFor(() => expect(push).toHaveBeenCalledWith("/settings/executors/profile-1"));
    expect(vi.mocked(createExecutor)).toHaveBeenCalledTimes(1);
    expect(vi.mocked(updateExecutor)).toHaveBeenCalledWith(EXECUTOR_ID, {
      name: "prod-box",
      config: expect.objectContaining({ ssh_host_fingerprint: "SHA256:abc" }),
    });
    expect(vi.mocked(createExecutorProfile).mock.calls.at(-1)?.[1]).toMatchObject({
      name: "prod-box",
      config: { auth_mode: "executor" },
    });
  });
});
