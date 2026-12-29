import { useState } from "react";
import { act, cleanup, fireEvent, render, screen, waitFor } from "@testing-library/react";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { LOCATION_CHANGE_EVENT } from "@/lib/routing/navigation-event";
import { RootErrorBoundary, RouteErrorBoundary } from "./app-error-boundary";

const failure = vi.hoisted(() => ({
  location: null as "boot" | "provider" | "route" | null,
}));

vi.mock("@/components/state-provider", () => ({
  StateProvider: ({ children }: { children: React.ReactNode }) => {
    if (failure.location === "provider") {
      throw new Error("private provider diagnostics");
    }
    return children;
  },
  useAppStore: (
    selector: (state: { auth: { mode: string; authenticated: boolean; user: null } }) => unknown,
  ) => selector({ auth: { mode: "disabled", authenticated: false, user: null } }),
  useAppStoreApi: () => ({
    getState: () => ({ clearAuthenticated: vi.fn(), system: { jobs: {} } }),
    subscribe: () => () => undefined,
  }),
}));

vi.mock("@/components/plugins/plugin-modal-host", () => ({
  PluginModalHost: () => null,
}));

vi.mock("@/lib/plugins/plugin-boot-bridge", () => ({
  PluginBootBridge: () => null,
}));

vi.mock("@/lib/api/client", () => ({
  setOnUnauthorized: vi.fn(),
}));

vi.mock("./auth-gate", () => ({
  AuthGatedScreen: () => null,
  useAuthGateDecision: () => "app",
}));

vi.mock("./boot-payload", () => ({
  loadBootPayload: () =>
    failure.location === "boot"
      ? Promise.reject(new Error("private boot diagnostics"))
      : Promise.resolve({ initialState: {}, plugins: [] }),
}));

const clipboard = vi.hoisted(() => ({ copy: vi.fn<(text: string) => Promise<boolean>>() }));
vi.mock("@/lib/utils/copy-to-clipboard", () => ({ copyToClipboard: clipboard.copy }));

vi.mock("./app-shell", () => ({
  AppShell: ({ children }: { children: React.ReactNode }) => (
    <>
      <nav aria-label="App navigation">Navigation</nav>
      <main>{children}</main>
    </>
  ),
}));

vi.mock("./spa-routes", () => ({
  SpaRoutes: () => {
    if (failure.location === "route") {
      throw new Error("private route diagnostics");
    }
    return <div>Route content</div>;
  },
}));

async function bootApplication() {
  document.body.innerHTML = '<div id="root"></div>';
  await act(async () => {
    await import("./main");
    await Promise.resolve();
  });
}

function Boom(): never {
  throw new Error("private render diagnostics");
}

function navigate(href: string) {
  act(() => {
    window.history.pushState({}, "", href);
    window.dispatchEvent(new Event(LOCATION_CHANGE_EVENT));
  });
}

beforeEach(() => {
  vi.resetModules();
  vi.spyOn(console, "error").mockImplementation(() => undefined);
  window.history.replaceState({}, "", "/");
});

afterEach(() => {
  failure.location = null;
  clipboard.copy.mockReset();
  cleanup();
  document.body.replaceChildren();
  vi.restoreAllMocks();
});

describe("application failure containment", () => {
  it("shows a dependency-minimal recovery alert when the state provider throws", async () => {
    failure.location = "provider";

    await bootApplication();

    const alert = await waitFor(() => screen.getByRole("alert"));
    expect(alert.textContent).toMatch(/reload/i);
    expect(alert.textContent).not.toContain("private provider diagnostics");
  });

  // @covers AC-UI-APPLICATION-RECOVERY-NOTICES-002.1
  it("shows a recovery page when startup fails before mounting", async () => {
    failure.location = "boot";

    await bootApplication();

    const alert = await waitFor(() => screen.getByRole("alert"));
    expect(alert.textContent).toContain("Kandev could not start");
    expect(alert.textContent).not.toContain("private boot diagnostics");
    expect(screen.getByRole("button", { name: "Reload" })).toBeTruthy();
  });

  it("preserves shell navigation and shows recovery when a route throws", async () => {
    failure.location = "route";

    await bootApplication();

    expect(await waitFor(() => screen.getByRole("navigation"))).not.toBeNull();
    const alert = screen.getByRole("alert");
    expect(alert.textContent).toMatch(/reload/i);
    expect(alert.textContent).not.toContain("private route diagnostics");
  });
});

describe("application recovery surfaces", () => {
  it.each([
    ["root", RootErrorBoundary],
    ["route", RouteErrorBoundary],
  ] as const)("offers a touch-safe hard reload action for a %s failure", (_, Boundary) => {
    const reload = vi.spyOn(window.location, "reload").mockImplementation(() => undefined);

    render(
      <Boundary>
        <Boom />
      </Boundary>,
    );

    const button = screen.getByRole("button", { name: "Reload" });
    expect(button.className).toContain("max-md:min-h-[44px]");

    fireEvent.click(button);

    expect(reload).toHaveBeenCalledOnce();
  });

  // @covers AC-UI-APPLICATION-RECOVERY-NOTICES-002.2, AC-UI-APPLICATION-RECOVERY-NOTICES-002.3
  it("copies route error details only on request and reports the result", async () => {
    window.history.replaceState({}, "", "/office?token=secret-value#private");
    clipboard.copy.mockResolvedValueOnce(true).mockResolvedValueOnce(false);
    render(
      <RouteErrorBoundary>
        <Boom />
      </RouteErrorBoundary>,
    );
    expect(screen.getByRole("alert").textContent).toContain("The rest of Kandev still works.");
    expect(screen.getByRole("alert").textContent).not.toContain("private render diagnostics");
    expect(clipboard.copy).not.toHaveBeenCalled();

    const copy = screen.getByRole("button", { name: "Copy error details" });
    fireEvent.click(copy);
    expect(await screen.findByText("Error details copied.")).toBeTruthy();
    const details = clipboard.copy.mock.calls[0]![0];
    expect(details).toContain("private render diagnostics");
    expect(details).toContain("Boom");
    expect(details).toContain("/office");
    expect(details).not.toContain("secret-value");

    fireEvent.click(copy);
    expect(await screen.findByText("Could not copy the error details.")).toBeTruthy();
  });

  it("uses full-viewport geometry for a root failure", () => {
    render(
      <RootErrorBoundary>
        <Boom />
      </RootErrorBoundary>,
    );

    expect(screen.getByRole("alert").className).toContain("min-h-dvh");
  });

  it.each([
    ["/settings?section=general", "/office?section=general"],
    ["/settings?section=general", "/settings?section=agents"],
  ])("resets an errored route after its location changes from %s to %s", (from, to) => {
    let shouldThrow = true;
    function RecoverableRoute() {
      if (shouldThrow) throw new Error("private route diagnostics");
      return <div>Recovered route</div>;
    }

    window.history.replaceState({}, "", from);
    const { rerender } = render(
      <RouteErrorBoundary>
        <RecoverableRoute />
      </RouteErrorBoundary>,
    );
    expect(screen.getByRole("alert")).not.toBeNull();

    shouldThrow = false;
    rerender(
      <RouteErrorBoundary>
        <RecoverableRoute />
      </RouteErrorBoundary>,
    );
    expect(screen.getByRole("alert")).not.toBeNull();

    navigate(to);

    expect(screen.getByText("Recovered route")).not.toBeNull();
  });

  it("does not remount healthy route state when the location changes", () => {
    function StatefulRoute() {
      const [count, setCount] = useState(0);
      return <button onClick={() => setCount((current) => current + 1)}>Count {count}</button>;
    }

    window.history.replaceState({}, "", "/settings");
    render(
      <RouteErrorBoundary>
        <StatefulRoute />
      </RouteErrorBoundary>,
    );
    fireEvent.click(screen.getByRole("button", { name: "Count 0" }));

    navigate("/office");

    expect(screen.getByRole("button", { name: "Count 1" })).not.toBeNull();
  });
});
