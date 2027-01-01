import { act, cleanup, fireEvent, render, screen, waitFor } from "@testing-library/react";
import { afterEach, expect, it, vi } from "vitest";
import type { SSHManager } from "@/hooks/domains/settings/use-ssh-connections";
import type { SSHEnrollment, SSHRoute } from "@/lib/types/http-ssh-connections";
import type { ManagerNavigation } from "./use-manager-navigation";
import { ManagerDetail } from "./manager-detail";
vi.mock("react-i18next", () => ({ useTranslation: () => ({ t: (key: string) => key }) }));
vi.mock("./confirmation", () => ({
  ManagerConfirmation: ({
    label,
    onConfirm,
    busy,
  }: {
    label: string;
    onConfirm: () => Promise<unknown>;
    busy: boolean;
  }) => (
    <button
      disabled={busy}
      onClick={() => {
        void onConfirm().catch(() => undefined);
      }}
    >
      {label}
    </button>
  ),
}));
afterEach(cleanup);
const inspectLabel = "settings:sshManager.observe";
const loginLabel = "settings:sshManager.test";
const methodLabel = "settings:sshManager.experience.usePassword";
const passwordLabel = "settings:sshManager.enrollment.password";
const installLabel = "settings:sshManager.ui.installKey";
const fixturePassword = "fixture-only-secret";
function setup() {
  const route: SSHRoute = {
    destination: {
      id: "target",
      name: "Target",
      host: "target.invalid",
      port: 22,
      user: "deploy",
      identity_id: "key",
      fingerprint: "host-pin",
      public_key: "host-public",
      version: 1,
      revision: 1,
      verified_route: "stamp",
    },
    stamp: "stamp",
  };
  const manager = {
    busy: false,
    routes: [route],
    identities: [
      {
        id: "key",
        label: "Key",
        kind: "managed",
        public_key: "ssh-ed25519 public",
        fingerprint: "key-pin",
      },
    ],
    test: vi.fn(),
    observe: vi.fn(),
    preflight: vi.fn(),
    enroll: vi.fn(),
  } as unknown as SSHManager;
  let selected = "target";
  const n = () =>
    ({
      selected,
      identities: false,
      creating: false,
      editing: false,
      edit: vi.fn(),
    }) as unknown as ManagerNavigation;
  const mounted = render(<ManagerDetail manager={manager} navigation={n()} />);
  return {
    route,
    manager,
    ...mounted,
    select: (next: string) => {
      selected = next;
      mounted.rerender(<ManagerDetail manager={manager} navigation={n()} />);
    },
    refresh: () => mounted.rerender(<ManagerDetail manager={manager} navigation={n()} />),
  };
}
// @covers AC-EXECUTORS-SSH-CONNECTIONS-004.10, 004.11
it("keeps credentials absent until installation is explicitly requested", () => {
  const { manager } = setup();
  expect(screen.queryByLabelText(passwordLabel)).toBeNull();
  expect(manager.test).not.toHaveBeenCalled();
  expect(manager.observe).not.toHaveBeenCalled();
  expect(manager.preflight).not.toHaveBeenCalled();
  expect(manager.enroll).not.toHaveBeenCalled();
  fireEvent.click(screen.getByRole("button", { name: installLabel }));
  expect(screen.queryByLabelText(passwordLabel)).toBeNull();
  expect(screen.getByRole("button", { name: methodLabel })).toBeTruthy();
});
it("clears secrets when leaving and reopening a saved connection", () => {
  const result = setup();
  fireEvent.click(screen.getByRole("button", { name: installLabel }));
  fireEvent.click(screen.getByRole("button", { name: methodLabel }));
  fireEvent.change(screen.getByLabelText(passwordLabel), {
    target: { value: fixturePassword },
  });
  result.select("another");
  expect(screen.queryByLabelText(passwordLabel)).toBeNull();
  result.select("target");
  expect(screen.queryByLabelText(passwordLabel)).toBeNull();
  fireEvent.click(screen.getByRole("button", { name: installLabel }));
  expect(screen.queryByLabelText(passwordLabel)).toBeNull();
});
it("replaces verified enrollment with its result and permits deliberate fresh setup", async () => {
  const result = setup();
  vi.mocked(result.manager.enroll).mockImplementation(async () => {
    const completed: SSHEnrollment = {
      request_id: "attempt",
      connection_id: "target",
      stamp: "stamp",
      key_fingerprint: "key-pin",
      created_at: "2026-10-26T00:00:00Z",
      state: "verified",
    };
    result.route.latest_enrollment = completed;
    return completed;
  });
  fireEvent.click(screen.getByRole("button", { name: installLabel }));
  fireEvent.click(screen.getByRole("button", { name: methodLabel }));
  fireEvent.change(screen.getByLabelText(passwordLabel), {
    target: { value: fixturePassword },
  });
  fireEvent.click(
    screen.getByRole("button", { name: "settings:sshManager.experience.reviewInstallation" }),
  );
  const confirm = screen.getByRole("button", { name: "settings:sshManager.enrollment.install" });
  confirm.focus();
  fireEvent.click(confirm);
  await screen.findByText("settings:sshManager.enrollment.states.verified");
  expect(screen.queryByLabelText(passwordLabel)).toBeNull();
  expect(document.activeElement).toBe(confirm);
  fireEvent.click(screen.getByRole("button", { name: "settings:sshManager.ui.cancelInstall" }));
  await waitFor(() =>
    expect(document.activeElement).toBe(screen.getByRole("button", { name: installLabel })),
  );
  fireEvent.click(screen.getByRole("button", { name: installLabel }));
  expect(screen.queryByLabelText(passwordLabel)).toBeNull();
});
it("tests access once and focuses its live test control after an uncertain installation", async () => {
  const { manager, route } = setup();
  vi.mocked(manager.test).mockResolvedValue(route);
  vi.mocked(manager.enroll).mockResolvedValue({
    request_id: "attempt",
    connection_id: "target",
    stamp: "stamp",
    key_fingerprint: "key-pin",
    created_at: "2026-10-26T00:00:00Z",
    state: "outcome_unknown",
  });
  fireEvent.click(screen.getByRole("button", { name: installLabel }));
  fireEvent.click(screen.getByRole("button", { name: methodLabel }));
  fireEvent.change(screen.getByLabelText(passwordLabel), {
    target: { value: fixturePassword },
  });
  fireEvent.click(
    screen.getByRole("button", { name: "settings:sshManager.experience.reviewInstallation" }),
  );
  fireEvent.click(screen.getByRole("button", { name: "settings:sshManager.enrollment.install" }));
  await screen.findByText("settings:sshManager.enrollment.states.outcome_unknown");
  const recovery = screen.getByRole("button", { name: loginLabel });
  fireEvent.click(recovery);
  const testAction = screen.getByRole("button", { name: loginLabel });
  await waitFor(() => expect(document.activeElement).toBe(testAction));
  expect(testAction).not.toBe(recovery);
  expect(manager.test).toHaveBeenCalledExactlyOnceWith(route);
});

it("does not reopen credentials when a dismissed attempt completes later", async () => {
  const result = setup();
  let finish!: (value: SSHEnrollment) => void;
  vi.mocked(result.manager.enroll).mockReturnValue(
    new Promise((resolve) => {
      finish = resolve;
    }),
  );
  fireEvent.click(screen.getByRole("button", { name: installLabel }));
  fireEvent.click(screen.getByRole("button", { name: methodLabel }));
  fireEvent.change(screen.getByLabelText(passwordLabel), {
    target: { value: fixturePassword },
  });
  fireEvent.click(
    screen.getByRole("button", { name: "settings:sshManager.experience.reviewInstallation" }),
  );
  fireEvent.click(screen.getByRole("button", { name: "settings:sshManager.enrollment.install" }));
  result.select("another");
  await act(async () =>
    finish({
      request_id: "late",
      connection_id: "target",
      stamp: "stamp",
      key_fingerprint: "key-pin",
      created_at: "2026-10-26T00:00:00Z",
      state: "verified",
    }),
  );
  result.select("target");
  expect(screen.queryByLabelText(passwordLabel)).toBeNull();
});
it("returns keyboard focus after trust changes the saved route stamp", async () => {
  const result = setup();
  vi.mocked(result.manager.observe).mockResolvedValue({
    stamp: "stamp",
    receipt: "review",
    fingerprint: "SHA256:new",
    public_key: "public",
  });
  result.manager.trust = vi.fn().mockImplementation(async () => {
    result.route.stamp = "trusted-revision";
    result.route.destination.fingerprint = "SHA256:new";
    result.refresh();
    return result.route;
  });
  expect(screen.getByText("host-pin")).toBeTruthy();
  fireEvent.click(screen.getByRole("button", { name: inspectLabel }));
  const confirm = await screen.findByRole("button", { name: "settings:sshManager.trust" });
  fireEvent.click(confirm);
  await waitFor(() =>
    expect(document.activeElement).toBe(screen.getByRole("button", { name: inspectLabel })),
  );
});

it("blocks login and emphasizes host inspection when the server presents a different key", () => {
  const { manager, route, refresh } = setup();
  manager.operation = {
    kind: "test",
    connectionId: route.destination.id,
    stamp: route.stamp,
    status: "failed",
    error: "ssh_host_key_changed",
  };
  refresh();
  expect(screen.queryByText("settings:sshManager.experience.trustedServer")).toBeNull();
  expect(screen.getByRole("alert").textContent).toContain("ssh_host_key_changed");
  expect(screen.getByRole("button", { name: inspectLabel })).toBeTruthy();
  expect(screen.getByRole("button", { name: loginLabel }).getAttribute("aria-disabled")).toBe(
    "true",
  );
  fireEvent.click(screen.getByRole("button", { name: loginLabel }));
  expect(manager.test).not.toHaveBeenCalled();
});

it("keeps the setup report when installation opens and closes", async () => {
  const { manager, route } = setup();
  vi.mocked(manager.preflight).mockResolvedValue({ stamp: route.stamp, ready: true, checks: [] });
  fireEvent.click(
    screen.getByRole("button", { name: "settings:sshManager.preflight", hidden: true }),
  );
  const report = await screen.findByText("settings:sshManager.experience.noSetupIssues");
  fireEvent.click(screen.getByRole("button", { name: installLabel }));
  expect(report.isConnected).toBe(true);
  fireEvent.click(screen.getByRole("button", { name: "settings:sshManager.ui.cancelInstall" }));
  expect(report.isConnected).toBe(true);
  expect(manager.preflight).toHaveBeenCalledTimes(1);
});

it("shows the previous failed installation as history on a verified connection", () => {
  const { route, refresh } = setup();
  route.latest_enrollment = {
    request_id: "previous",
    connection_id: route.destination.id,
    stamp: route.stamp,
    created_at: "2026-11-20T10:00:00Z",
    key_fingerprint: "key-pin",
    state: "failed",
  };
  refresh();
  const outcome = screen.getByText("settings:sshManager.enrollment.states.failed");
  expect(outcome.closest("details")?.open).toBe(false);
  expect(screen.getByText("settings:sshManager.ready")).toBeTruthy();
});

it("keeps the saved fingerprint and login action in place when inspection matches", async () => {
  const { manager, route } = setup();
  const pin = screen.getByText(route.destination.fingerprint!);
  const test = screen.getByRole("button", { name: loginLabel });
  vi.mocked(manager.observe).mockResolvedValue({
    stamp: route.stamp,
    receipt: "inspection",
    fingerprint: route.destination.fingerprint!,
    public_key: route.destination.public_key,
  });
  const inspect = screen.getByRole("button", { name: inspectLabel });
  inspect.focus();
  fireEvent.click(inspect);
  await screen.findByText("settings:sshManager.experience.hostKeyMatches");
  expect(screen.getByText(route.destination.fingerprint!)).toBe(pin);
  expect(document.activeElement).toBe(inspect);
  expect(test.closest("fieldset")?.disabled).toBe(false);
  expect(
    screen.queryByRole("button", { name: "settings:sshManager.experience.inspectionDone" }),
  ).toBeNull();
});
