import { cleanup, fireEvent, render, screen, waitFor } from "@testing-library/react";
import { useState } from "react";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { ApiError } from "@/lib/api/client";
import { StateProvider, useAppStoreApi } from "@/components/state-provider";
import type { AppState } from "@/lib/state/store";
import type { RemoteMachinesOverview } from "@/lib/types/http-remote-machines";
import type {
  RemoteMachine,
  RemoteMachineLink,
  RemoteMachineLinkSetup,
} from "@/lib/types/http-remote-machines";
import { RemoteMachineLinkList } from "./link-list";
import { RemoteMachineList } from "./machine-list";
import { NewLinkDialog } from "./new-link-dialog";
import { RemoteMachinesEntry } from "./remote-machines-entry";

const access = vi.hoisted(() => ({ enabled: true, admin: true }));
vi.mock("@/hooks/domains/features/use-feature", () => ({ useFeature: () => access.enabled }));
vi.mock("@/hooks/domains/auth/use-is-admin", () => ({ useIsAdmin: () => access.admin }));

const api = vi.hoisted(() => ({
  listRemoteMachines: vi.fn(),
  createRemoteMachineLink: vi.fn(),
  getRemoteMachineLinkSecret: vi.fn(),
}));
vi.mock("@/lib/api/domains/remote-machines-api", () => api);

const SECRET = "maple-river-candle-fox";
const CREATE_LINK = { name: "Create link" };
const SHOW_SECRET = { name: "Show secret" };
const SETUP: RemoteMachineLinkSetup = {
  command: "curl -fsS 'http://10.0.0.5:3000/a&b/m/k7dm2x' | sh",
  connect_command: "./agentctl connect 'http://10.0.0.5:3000/a&b/m/k7dm2x'",
  helpers: [{ platform: "linux/amd64", url: "http://10.0.0.5:3000/h", sha256: "ab12cd" }],
};

function machine(id: string, state: string) {
  return { id, state, fingerprint: `SHA256:${id}`, workspace_id: "ws-1" };
}

beforeEach(() => {
  Object.assign(access, { enabled: true, admin: true });
  api.listRemoteMachines.mockResolvedValue({
    links: [],
    machines: [machine("a", "pending"), machine("b", "pending"), machine("c", "online")],
  } as unknown as RemoteMachinesOverview);
  api.createRemoteMachineLink.mockResolvedValue({
    link: { id: "link-1", state: "active", setup: SETUP },
    secret: SECRET,
  });
});
afterEach(() => {
  cleanup();
  vi.clearAllMocks();
});

describe("RemoteMachinesEntry", () => {
  it("shows the pending count when enabled for an administrator", async () => {
    render(
      <StateProvider>
        <RemoteMachinesEntry />
      </StateProvider>,
    );
    expect((await screen.findByTestId("remote-machines-pending-badge")).textContent).toContain(
      "2 pending",
    );
    expect(screen.getByTestId("remote-machines-entry").getAttribute("href")).toBe(
      "/settings/executors/remote-machines",
    );
  });

  it.each([
    [false, true],
    [true, false],
  ])("is hidden and does not fetch (feature=%s, admin=%s)", (enabled, admin) => {
    Object.assign(access, { enabled, admin });
    render(
      <StateProvider>
        <RemoteMachinesEntry />
      </StateProvider>,
    );
    expect(screen.queryByTestId("remote-machines-entry")).toBeNull();
    expect(api.listRemoteMachines).not.toHaveBeenCalled();
  });

  it("is shown to a member whose sign-in maps to org.config.manage", async () => {
    access.admin = false;
    const initialState = {
      auth: { mode: "enabled", authenticated: true, org_scopes: ["org.config.manage"] },
    } as never;
    render(
      <StateProvider initialState={initialState}>
        <RemoteMachinesEntry />
      </StateProvider>,
    );
    expect(await screen.findByTestId("remote-machines-entry")).toBeTruthy();
  });
});

describe("NewLinkDialog", () => {
  let store: { getState: () => AppState } | null = null;
  function StoreProbe() {
    store = useAppStoreApi();
    return null;
  }

  function renderDialog(onOpenChange = vi.fn()) {
    const initialState = {
      workspaces: { items: [{ id: "ws-1", name: "Core", owner_id: "u" }], activeId: "ws-1" },
    } as never;
    const view = render(
      <StateProvider initialState={initialState}>
        <StoreProbe />
        <NewLinkDialog open onOpenChange={onOpenChange} onCreated={vi.fn()} />
      </StateProvider>,
    );
    return { view, onOpenChange };
  }

  it("explains an address the server would reject", () => {
    renderDialog();
    fireEvent.change(screen.getByLabelText("Label"), { target: { value: "Lab boxes" } });
    const address = screen.getByLabelText("Kandev address");
    fireEvent.change(address, { target: { value: "http://kandev.example.com" } });
    expect(screen.getByText(/Plain HTTP is allowed only/)).toBeTruthy();
    expect(screen.getByRole("button", CREATE_LINK).hasAttribute("disabled")).toBe(true);
    fireEvent.change(address, { target: { value: "kandev.example.com" } });
    expect(screen.getByText(/Enter a full address/)).toBeTruthy();
  });

  it("shows the created secret and never stores it", async () => {
    const { onOpenChange } = renderDialog();
    fireEvent.change(screen.getByLabelText("Label"), { target: { value: "Lab boxes" } });
    fireEvent.click(screen.getByRole("button", CREATE_LINK));
    expect((await screen.findByTestId("remote-machine-link-secret")).textContent).toContain(SECRET);
    expect(api.createRemoteMachineLink).toHaveBeenCalledWith(
      expect.objectContaining({
        workspace_id: "ws-1",
        label: "Lab boxes",
        expires_in_seconds: 3600,
      }),
    );
    expect(JSON.stringify(store?.getState())).not.toContain(SECRET);

    fireEvent.click(screen.getByRole("button", { name: "Done" }));
    expect(onOpenChange).toHaveBeenCalledWith(false);
  });
});

describe("NewLinkDialog ending", () => {
  // @covers AC-EXECUTORS-MACHINE-ENROLL-001.8 AC-EXECUTORS-MACHINE-ENROLL-001.9
  it("checks and previews a chosen ending, and keeps it when the ending is taken", async () => {
    api.createRemoteMachineLink.mockRejectedValueOnce(
      new ApiError("taken", 409, { error: "remote_machines_code_in_use" }),
    );
    render(
      <StateProvider
        initialState={
          {
            workspaces: { items: [{ id: "ws-1", name: "Core", owner_id: "u" }], activeId: "ws-1" },
          } as never
        }
      >
        <NewLinkDialog open onOpenChange={vi.fn()} onCreated={vi.fn()} />
      </StateProvider>,
    );
    const ending = screen.getByLabelText("Link ending (optional)") as HTMLInputElement;
    const submit = screen.getByRole("button", CREATE_LINK);
    fireEvent.change(screen.getByLabelText("Label"), { target: { value: "Lab boxes" } });
    fireEvent.change(screen.getByLabelText("Kandev address"), {
      target: { value: "https://kandev.example" },
    });
    expect(submit.hasAttribute("disabled")).toBe(false);

    fireEvent.change(ending, { target: { value: "lab_boxes" } });
    expect(ending.getAttribute("aria-invalid")).toBe("true");
    expect(submit.hasAttribute("disabled")).toBe(true);

    fireEvent.change(ending, { target: { value: "Lab-Boxes" } });
    expect(ending.getAttribute("aria-invalid")).toBe("false");
    expect(screen.getByText("https://kandev.example/m/lab-boxes")).toBeTruthy();

    fireEvent.click(submit);
    expect(await screen.findByText(/This ending is in use by an active link/)).toBeTruthy();
    expect(api.createRemoteMachineLink).toHaveBeenCalledWith(
      expect.objectContaining({ code: "lab-boxes" }),
    );
    expect(ending.getAttribute("aria-invalid")).toBe("true");
    expect(ending.value).toBe("Lab-Boxes");
    expect((screen.getByLabelText("Label") as HTMLInputElement).value).toBe("Lab boxes");

    fireEvent.change(ending, { target: { value: "lab-boxes-2" } });
    expect(screen.queryByText(/This ending is in use/)).toBeNull();
  });
});

describe("NewLinkDialog lifecycle", () => {
  it("starts a new link each time it opens", async () => {
    render(<Harness />);
    fireEvent.change(screen.getByLabelText("Label"), { target: { value: "Lab boxes" } });
    fireEvent.click(screen.getByRole("button", CREATE_LINK));
    fireEvent.click(await screen.findByRole("button", { name: "Done" }));
    await waitFor(() => expect(screen.queryByTestId("remote-machine-link-dialog")).toBeNull());
    fireEvent.click(screen.getByText("toggle"));
    expect(await screen.findByRole("button", CREATE_LINK)).toBeTruthy();
    expect(screen.queryByText(SECRET)).toBeNull();
  });

  function Harness() {
    const [open, setOpen] = useState(true);
    return (
      <StateProvider
        initialState={
          {
            workspaces: { items: [{ id: "ws-1", name: "Core", owner_id: "u" }], activeId: "ws-1" },
          } as never
        }
      >
        <button type="button" onClick={() => setOpen(!open)}>
          toggle
        </button>
        <NewLinkDialog open={open} onOpenChange={setOpen} onCreated={vi.fn()} />
      </StateProvider>
    );
  }

  it("drops a creation that finishes after the dialog closed", async () => {
    let resolve: (value: unknown) => void = () => {};
    api.createRemoteMachineLink.mockReturnValue(new Promise((r) => (resolve = r)));
    render(<Harness />);
    fireEvent.change(screen.getByLabelText("Label"), { target: { value: "Lab boxes" } });
    fireEvent.click(screen.getByRole("button", CREATE_LINK));
    fireEvent.click(screen.getByText("toggle"));
    await waitFor(() => expect(screen.queryByTestId("remote-machine-link-dialog")).toBeNull());
    resolve({ link: { id: "link-1", state: "active", setup: SETUP }, secret: SECRET });
    await Promise.resolve();
    fireEvent.click(screen.getByText("toggle"));
    expect(await screen.findByRole("button", CREATE_LINK)).toBeTruthy();
    expect(screen.queryByText(SECRET)).toBeNull();
  });
});

describe("RemoteMachineList", () => {
  it("asks before revoking a machine", async () => {
    const onAction = vi.fn();
    render(
      <RemoteMachineList
        machines={[machine("c", "online") as unknown as RemoteMachine]}
        workspaceNames={{}}
        busyId={null}
        onAction={onAction}
      />,
    );
    fireEvent.click(screen.getByTestId("remote-machine-revoke"));
    expect(onAction).not.toHaveBeenCalled();
    fireEvent.click(await screen.findByTestId("remote-machine-revoke-confirm"));
    await waitFor(() => expect(onAction).toHaveBeenCalledWith(expect.anything(), "revoke"));
  });

  // @covers AC-EXECUTORS-MACHINE-ENROLL-004.2
  it("shows the whole fingerprint so it can be compared before approval", () => {
    const fingerprint = "SHA256:9FGzDYJ+/8nid0tAu6as7P4gSQdhnXDsUUq1iZgS+eE";
    render(
      <RemoteMachineList
        machines={[{ ...machine("a", "pending"), fingerprint } as unknown as RemoteMachine]}
        workspaceNames={{}}
        busyId={null}
        onAction={() => undefined}
      />,
    );
    expect(screen.getByTestId("remote-machine-fingerprint").textContent).toBe(fingerprint);
  });
});

describe("RemoteMachineLinkList", () => {
  function link(id: string, state: RemoteMachineLink["state"], setup?: RemoteMachineLinkSetup) {
    return {
      id,
      state,
      setup,
      code: "k7dm2x",
      label: id,
      workspace_id: "ws-1",
      pairing_url: "http://10.0.0.5:3000/a&b",
      expires_at: "2026-12-15T00:00:00Z",
      machine_count: 0,
    } as RemoteMachineLink;
  }

  it("offers the server's quoted commands and helper digests for each active link", () => {
    render(
      <RemoteMachineLinkList
        links={[link("open", "active", SETUP), link("shut", "closed")]}
        workspaceNames={{}}
        busyId={null}
        onClose={vi.fn()}
      />,
    );
    expect(screen.getAllByTestId("remote-machine-link-command").map((c) => c.textContent)).toEqual([
      SETUP.command,
    ]);
    expect(screen.getByTestId("remote-machine-connect-command").textContent).toBe(
      SETUP.connect_command,
    );
    expect(screen.getByText("SHA-256 ab12cd")).toBeTruthy();
  });

  // @covers AC-EXECUTORS-MACHINE-ENROLL-001.2
  it("shows an active link's secret only on demand and drops it when the link ends", async () => {
    api.getRemoteMachineLinkSecret.mockResolvedValue({ secret: SECRET });
    const list = (state: RemoteMachineLink["state"]) => (
      <RemoteMachineLinkList
        links={[link("open", state, SETUP)]}
        workspaceNames={{}}
        busyId={null}
        onClose={vi.fn()}
      />
    );
    const view = render(list("active"));
    expect(api.getRemoteMachineLinkSecret).not.toHaveBeenCalled();
    fireEvent.click(screen.getByRole("button", SHOW_SECRET));
    expect((await screen.findByTestId("remote-machine-link-secret")).textContent).toBe(SECRET);
    expect(api.getRemoteMachineLinkSecret).toHaveBeenCalledWith("open");
    expect(screen.getByRole("button", { name: "Copy secret" })).toBeTruthy();

    fireEvent.click(screen.getByRole("button", { name: "Hide secret" }));
    expect(screen.queryByText(SECRET)).toBeNull();

    fireEvent.click(screen.getByRole("button", SHOW_SECRET));
    await screen.findByText(SECRET);
    expect(api.getRemoteMachineLinkSecret).toHaveBeenCalledTimes(2);
    view.rerender(list("closed"));
    expect(screen.queryByText(SECRET)).toBeNull();
    expect(screen.queryByRole("button", SHOW_SECRET)).toBeNull();
    view.rerender(list("active"));
    expect(screen.queryByText(SECRET)).toBeNull();
  });

  it("explains why a secret cannot be shown", async () => {
    api.getRemoteMachineLinkSecret.mockRejectedValue(
      new ApiError("unavailable", 500, { error: "remote_machines_secret_unavailable" }),
    );
    render(
      <RemoteMachineLinkList
        links={[link("open", "active", SETUP)]}
        workspaceNames={{}}
        busyId={null}
        onClose={vi.fn()}
      />,
    );
    fireEvent.click(screen.getByRole("button", SHOW_SECRET));
    expect((await screen.findByRole("alert")).textContent).toContain("create a new one");
    expect(screen.getByRole("button", SHOW_SECRET).hasAttribute("disabled")).toBe(false);
  });
});
