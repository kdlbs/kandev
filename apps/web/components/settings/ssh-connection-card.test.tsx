import { cleanup, fireEvent, render, screen, waitFor } from "@testing-library/react";
import { afterEach, describe, expect, it, vi } from "vitest";
import { SettingsSaveProvider } from "./settings-save-provider";
import { SSHConnectionCard, type SSHExecutorConfig } from "./ssh-connection-card";
import { testRemoteDockerConnection } from "@/lib/api/domains/remote-docker-api";
import { testSSHConnection } from "@/lib/api/domains/ssh-api";
import type { SSHTestResult, SSHTestStep } from "@/lib/types/http-ssh";

const TEST_BUTTON = "ssh-test-button";

vi.mock("@/lib/api/domains/remote-docker-api", () => ({ testRemoteDockerConnection: vi.fn() }));
vi.mock("@/lib/api/domains/ssh-api", () => ({ testSSHConnection: vi.fn() }));

afterEach(() => {
  cleanup();
  vi.clearAllMocks();
});

const initial: SSHExecutorConfig = {
  name: "Primary host",
  host: "host.example.com",
  identity_source: "agent",
  host_fingerprint: "SHA256:old",
};

describe("SSHConnectionCard", () => {
  it("uses the shared save action for an existing executor", async () => {
    vi.mocked(testRemoteDockerConnection).mockResolvedValue({
      success: true,
      fingerprint: "SHA256:old",
      steps: [],
      total_duration_ms: 1,
    });
    const onSave = vi.fn().mockResolvedValue(undefined);
    render(
      <SettingsSaveProvider>
        <SSHConnectionCard
          initial={initial}
          onSave={onSave}
          testConnection={testRemoteDockerConnection}
          coordinatedSaveId="ssh-executor:executor-1"
        />
      </SettingsSaveProvider>,
    );

    fireEvent.change(screen.getByTestId("ssh-input-name"), {
      target: { value: "Renamed host" },
    });
    expect(screen.getByTestId("ssh-input-name").getAttribute("data-settings-dirty")).toBe("true");
    expect(screen.getByTestId("ssh-connection-card").getAttribute("data-settings-dirty")).toBe(
      "true",
    );
    expect(screen.queryByTestId("ssh-save-button")).toBeNull();
    expect(onSave).not.toHaveBeenCalled();

    fireEvent.click(screen.getByTestId(TEST_BUTTON));
    await waitFor(() => expect(screen.getByTestId("ssh-trust-checkbox")).toBeTruthy());
    fireEvent.click(screen.getByTestId("ssh-trust-checkbox"));
    fireEvent.click(screen.getByRole("button", { name: "Save changes" }));

    await waitFor(() =>
      expect(onSave).toHaveBeenCalledWith(
        expect.objectContaining({ name: "Renamed host", host_fingerprint: "SHA256:old" }),
      ),
    );
    await waitFor(() =>
      expect(screen.getByTestId("ssh-connection-card").getAttribute("data-settings-dirty")).toBe(
        "false",
      ),
    );
  });
});

const overrideInitial: SSHExecutorConfig = {
  name: "build-box",
  host: "build-box",
  identity_source: "agent",
};

describe("SSHConnectionCard testConnection override", () => {
  it("runs the supplied endpoint instead of the SSH one", async () => {
    const remoteTest = vi.fn().mockResolvedValue({
      success: true,
      fingerprint: "SHA256:remote",
      steps: [{ name: "Docker daemon", success: true, duration_ms: 3 }],
      total_duration_ms: 5,
    });

    const view = render(
      <SettingsSaveProvider>
        <SSHConnectionCard initial={overrideInitial} onSave={vi.fn()} testConnection={remoteTest} />
      </SettingsSaveProvider>,
    );

    fireEvent.click(view.getAllByTestId(TEST_BUTTON)[0]);

    await waitFor(() => expect(remoteTest).toHaveBeenCalledTimes(1));
    expect(vi.mocked(testSSHConnection)).not.toHaveBeenCalled();
    expect(remoteTest.mock.calls[0][0]).toMatchObject({ host: "build-box" });
  });

  it("still gates save on an explicit trust of the returned fingerprint", async () => {
    const remoteTest = vi.fn().mockResolvedValue({
      success: true,
      fingerprint: "SHA256:remote",
      steps: [],
      total_duration_ms: 1,
    });
    const onSave = vi.fn().mockResolvedValue(undefined);

    const view = render(
      <SettingsSaveProvider>
        <SSHConnectionCard initial={overrideInitial} onSave={onSave} testConnection={remoteTest} />
      </SettingsSaveProvider>,
    );

    fireEvent.click(view.getAllByTestId(TEST_BUTTON)[0]);
    await waitFor(() => expect(remoteTest).toHaveBeenCalled());

    const save = view.getAllByTestId("ssh-save-button")[0] as HTMLButtonElement;
    expect(save.disabled).toBe(true);

    fireEvent.click(view.getAllByTestId("ssh-trust-checkbox")[0]);
    await waitFor(() => expect(save.disabled).toBe(false));
  });
});

const DAEMON_STEP_TESTID = "ssh-test-step-docker-daemon";
const DAEMON_HINT_TESTID = `${DAEMON_STEP_TESTID}-hint`;

const hintsInitial: SSHExecutorConfig = {
  name: "build-box",
  host: "build-box",
  identity_source: "agent",
};

function failedDaemonStep(hint?: string): SSHTestStep {
  return {
    name: "Docker daemon",
    duration_ms: 227,
    success: false,
    error: "docker ping failed: docker: remote user cannot access the Docker socket",
    ...(hint ? { hint } : {}),
  };
}

function resultWith(step: SSHTestStep): SSHTestResult {
  return { success: false, steps: [step], total_duration_ms: 895 };
}

async function renderTestedCard(result: SSHTestResult) {
  const test = vi.fn().mockResolvedValue(result);
  const view = render(
    <SettingsSaveProvider>
      <SSHConnectionCard initial={hintsInitial} onSave={vi.fn()} testConnection={test} />
    </SettingsSaveProvider>,
  );
  fireEvent.click(view.getAllByTestId(TEST_BUTTON)[0]);
  await waitFor(() => expect(test).toHaveBeenCalled());
  return view;
}

describe("SSHConnectionCard step remediation", () => {
  it("shows the remediation for the hint the backend reported", async () => {
    const view = await renderTestedCard(
      resultWith(failedDaemonStep("remote_user_needs_docker_access")),
    );

    const hint = await waitFor(() => view.getAllByTestId(DAEMON_HINT_TESTID)[0]);
    expect(hint.textContent).toContain("docker group");
  });

  it("names the missing CLI rather than a dead daemon", async () => {
    const view = await renderTestedCard(
      resultWith(failedDaemonStep("remote_host_needs_docker_cli")),
    );

    const hint = await waitFor(() => view.getAllByTestId(DAEMON_HINT_TESTID)[0]);
    expect(hint.textContent).toContain("Docker CLI");
  });

  it("renders no remediation when the step carries no hint", async () => {
    const view = await renderTestedCard(resultWith(failedDaemonStep()));

    await waitFor(() => expect(view.getAllByTestId(DAEMON_STEP_TESTID)).not.toHaveLength(0));
    expect(view.queryAllByTestId(DAEMON_HINT_TESTID)).toHaveLength(0);
  });

  it("renders no remediation for an unknown hint", async () => {
    const view = await renderTestedCard(resultWith(failedDaemonStep("remote_host_is_on_fire")));

    await waitFor(() => expect(view.getAllByTestId(DAEMON_STEP_TESTID)).not.toHaveLength(0));
    expect(view.queryAllByTestId(DAEMON_HINT_TESTID)).toHaveLength(0);
  });
});
