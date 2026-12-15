import { cleanup, fireEvent, render, screen, waitFor } from "@testing-library/react";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { StateProvider, useAppStoreApi } from "@/components/state-provider";
import type { AppState } from "@/lib/state/store";
import type { RemoteMachinesOverview } from "@/lib/types/http-remote-machines";
import { NewLinkDialog } from "./new-link-dialog";
import { RemoteMachinesEntry } from "./remote-machines-entry";

const access = vi.hoisted(() => ({ enabled: true, admin: true }));
vi.mock("@/hooks/domains/features/use-feature", () => ({ useFeature: () => access.enabled }));
vi.mock("@/hooks/domains/auth/use-is-admin", () => ({ useIsAdmin: () => access.admin }));

const api = vi.hoisted(() => ({
  listRemoteMachines: vi.fn(),
  createRemoteMachineLink: vi.fn(),
}));
vi.mock("@/lib/api/domains/remote-machines-api", () => api);

const SECRET = "7QKD-M2XA-9TPE-HV4C";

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
    link: { id: "link-1" },
    command: "curl -fsS http://localhost:3000/m/k7dm2x | sh",
    link_url: "http://localhost:3000/m/k7dm2x",
    secret: SECRET,
    helpers: [],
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
    expect(screen.getByRole("button", { name: "Create link" }).hasAttribute("disabled")).toBe(true);
    fireEvent.change(address, { target: { value: "kandev.example.com" } });
    expect(screen.getByText(/Enter a full address/)).toBeTruthy();
  });

  it("shows the secret once and never stores it", async () => {
    const { onOpenChange } = renderDialog();
    fireEvent.change(screen.getByLabelText("Label"), { target: { value: "Lab boxes" } });
    fireEvent.click(screen.getByRole("button", { name: "Create link" }));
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
    await waitFor(() => expect(screen.queryByText(SECRET)).toBeNull());
    expect(screen.getByRole("button", { name: "Create link" })).toBeTruthy();
  });
});
