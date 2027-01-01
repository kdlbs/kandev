import { cleanup, fireEvent, render, screen, waitFor, within } from "@testing-library/react";
import { afterEach, describe, expect, it, vi } from "vitest";
import { emitSettingsTargetRequest } from "@/lib/settings-discovery/target";
import { GENERAL_SETTINGS_TARGETS } from "@/lib/settings-discovery/catalog/preferences";
import type { NotificationProvider } from "@/lib/types/http";
import { NotificationsSettings } from "./notifications-settings";
import { SettingsSaveProvider } from "./settings-save-provider";
import { SettingsTargetProvider } from "./settings-target-provider";

const mocks = vi.hoisted(() => ({
  createNotificationProvider: vi.fn(),
  deleteNotificationProvider: vi.fn(),
  testNotificationProvider: vi.fn(),
  updateNotificationProvider: vi.fn(),
  setNotificationProviders: vi.fn(),
  rescanApprise: vi.fn(),
}));

vi.mock("@/lib/api", () => ({
  createNotificationProvider: mocks.createNotificationProvider,
  deleteNotificationProvider: mocks.deleteNotificationProvider,
  testNotificationProvider: mocks.testNotificationProvider,
  updateNotificationProvider: mocks.updateNotificationProvider,
}));

// Identities must be stable: the hydration effect in `useNotificationsState`
// compares them by reference, so a fresh array per render re-hydrates forever.
const PROVIDERS: NotificationProvider[] = [];
const EVENTS = ["session.turn_finished"];
const APPRISE_PROVIDER: NotificationProvider = {
  id: "apprise-provider",
  name: "Saved Apprise",
  type: "apprise",
  config: { urls: ["json://saved"] },
  enabled: true,
  events: EVENTS,
  created_at: "",
  updated_at: "",
};
let appriseAvailable = false;
let appriseRescanPending = false;
let appriseRescanError = false;
let appriseRescanResult: boolean | null = null;

vi.mock("@/hooks/domains/settings/use-notification-providers", () => ({
  useNotificationProviders: () => ({
    providers: PROVIDERS,
    events: EVENTS,
    appriseAvailable,
    loaded: true,
    rescanApprise: mocks.rescanApprise,
    appriseRescanPending,
    appriseRescanError,
    appriseRescanResult,
  }),
}));

vi.mock("@/components/state-provider", () => ({
  useAppStore: (selector: (state: Record<string, unknown>) => unknown) =>
    selector({ setNotificationProviders: mocks.setNotificationProviders }),
}));

vi.mock("@/lib/desktop/native-notification-client", () => ({
  nativeNotifications: {
    isAvailable: () => false,
    permission: { get: vi.fn(), request: vi.fn() },
  },
}));

afterEach(() => {
  cleanup();
  PROVIDERS.length = 0;
  appriseAvailable = false;
  appriseRescanPending = false;
  appriseRescanError = false;
  appriseRescanResult = null;
});

describe("NotificationsSettings", () => {
  it("renders the Apprise install notice as one sentence around its link", () => {
    // <Trans> addresses the anchor by child index, and a drifted index renders
    // duplicated fragments with an empty tag rather than failing (docs/i18n.md).
    const { container } = render(
      <SettingsSaveProvider>
        <NotificationsSettings />
      </SettingsSaveProvider>,
    );

    const anchor = container.querySelector("a");
    expect(anchor?.textContent).toBe("View installation instructions");
    expect(anchor?.getAttribute("href")).toBe(
      "https://github.com/caronc/apprise?tab=readme-ov-file#installation",
    );
    expect(anchor?.parentElement?.textContent).toBe(
      "Apprise is not installed yet. You can add it later to enable remote notifications. " +
        "View installation instructions.",
    );
  });

  // The page body is frameless; each preference group owns its one bordered
  // surface. jsdom has no Tailwind, so assert on the utility classes rather
  // than computed sizes.
  it("keeps grouped notification content within the settings type scale", () => {
    const { container } = render(
      <SettingsSaveProvider>
        <NotificationsSettings />
      </SettingsSaveProvider>,
    );

    const body = container.querySelector('[data-settings-page-content="true"]');
    expect(body).not.toBeNull();
    const groupHeadings = new Set(body!.querySelectorAll("[data-settings-group] h3"));
    const oversized = [...body!.querySelectorAll("[class]")]
      .filter((element) => !groupHeadings.has(element))
      .map((element) => element.getAttribute("class") ?? "")
      // Lookahead, not `(?:\s|$)`: Tailwind's line-height modifier makes the
      // next character `/` (the Card base is literally `text-xs/relaxed`), so a
      // consuming boundary would let `text-xl/relaxed` through.
      .filter((className) => /(?:^|\s)text-(?:base|lg|\d?xl)(?=[\s/]|$)/.test(className));
    expect(oversized).toEqual([]);
  });

  it("rescans Apprise and exposes the fresh detection result", () => {
    const { rerender } = render(
      <SettingsSaveProvider>
        <NotificationsSettings />
      </SettingsSaveProvider>,
    );

    const rescan = screen.getByRole("button", { name: "Rescan Apprise" });
    expect(rescan).toBeTruthy();
    expect(screen.getByText(/Detection runs on the Kandev server/)).toBeTruthy();

    fireEvent.click(rescan);
    expect(mocks.rescanApprise).toHaveBeenCalledOnce();

    appriseRescanPending = true;
    rerender(
      <SettingsSaveProvider>
        <NotificationsSettings />
      </SettingsSaveProvider>,
    );
    expect(
      (screen.getByRole("button", { name: "Checking Apprise" }) as HTMLButtonElement).disabled,
    ).toBe(true);

    appriseAvailable = true;
    appriseRescanPending = false;
    appriseRescanResult = true;
    rerender(
      <SettingsSaveProvider>
        <NotificationsSettings />
      </SettingsSaveProvider>,
    );
    expect(screen.getByText("Apprise detected.")).toBeTruthy();
    expect(screen.getByRole("button", { name: "Add Apprise Provider" })).toBeTruthy();
  });

  it("keeps the last availability and offers retry feedback after a rescan error", () => {
    const { rerender } = render(
      <SettingsSaveProvider>
        <NotificationsSettings />
      </SettingsSaveProvider>,
    );

    appriseRescanError = true;
    rerender(
      <SettingsSaveProvider>
        <NotificationsSettings />
      </SettingsSaveProvider>,
    );

    expect(screen.getByText("Could not check Apprise. Try again.")).toBeTruthy();
    expect(screen.getByRole("button", { name: "Rescan Apprise" })).toBeTruthy();
    expect(screen.getByText(/Apprise is not installed yet/)).toBeTruthy();
  });

  it("routes edit Cancel through the draft rollback handler", () => {
    PROVIDERS.push(APPRISE_PROVIDER);
    appriseAvailable = true;
    render(
      <SettingsSaveProvider>
        <NotificationsSettings />
      </SettingsSaveProvider>,
    );

    fireEvent.click(screen.getByRole("button", { name: "Edit" }));
    fireEvent.change(screen.getByDisplayValue("Saved Apprise"), {
      target: { value: "Changed Apprise" },
    });
    fireEvent.change(screen.getByDisplayValue("json://saved"), {
      target: { value: "json://changed" },
    });
    fireEvent.click(screen.getByRole("button", { name: "Cancel" }));

    expect(screen.getAllByText("Saved Apprise").length).toBeGreaterThan(0);
    expect(screen.queryByDisplayValue("Changed Apprise")).toBeNull();
    expect(screen.queryByDisplayValue("json://changed")).toBeNull();
  });
});

describe("NotificationsSettings device preferences", () => {
  it("shows one page introduction and compact device rows before push", () => {
    const { container } = render(
      <SettingsSaveProvider>
        <NotificationsSettings />
      </SettingsSaveProvider>,
    );

    expect(screen.getByRole("heading", { level: 2, name: "Notifications" })).toBeTruthy();
    expect(
      screen.getByText(
        "Choose how this device alerts you to agent turns, questions, and Office events.",
      ),
    ).toBeTruthy();
    expect(
      screen.queryByText(
        "Notify this device when a selected agent turn, question, or Office event occurs.",
      ),
    ).toBeNull();
    expect(
      screen.queryByText(
        "Play a sound on this device when a selected agent turn, question, or Office event occurs.",
      ),
    ).toBeNull();
    expect(screen.queryByRole("heading", { name: "Desktop Notifications" })).toBeNull();
    expect(screen.queryByRole("heading", { name: "Notification Sound" })).toBeNull();

    const desktopRow = container.querySelector(
      '[data-testid="notification-permission-group"][data-notification-preference-row="true"]',
    );
    const soundRow = container.querySelector(
      '[data-testid="notification-sound-group"][data-notification-preference-row="true"]',
    );
    const pushHeading = screen.getByRole("heading", { name: "Push Notifications" });
    expect(desktopRow).toBeTruthy();
    expect(soundRow).toBeTruthy();
    expect(
      desktopRow!.compareDocumentPosition(soundRow!) & Node.DOCUMENT_POSITION_FOLLOWING,
    ).toBeTruthy();
    expect(
      soundRow!.compareDocumentPosition(pushHeading) & Node.DOCUMENT_POSITION_FOLLOWING,
    ).toBeTruthy();
    expect(desktopRow!.contains(screen.getByText("Notification Sound"))).toBe(false);
  });

  it("keeps both device preference settings-search targets registered", async () => {
    const reveal = vi.fn();
    render(
      <SettingsTargetProvider revealTarget={reveal}>
        <SettingsSaveProvider>
          <NotificationsSettings />
        </SettingsSaveProvider>
      </SettingsTargetProvider>,
    );

    emitSettingsTargetRequest(GENERAL_SETTINGS_TARGETS.desktopNotifications);
    await waitFor(() => expect(reveal).toHaveBeenCalledTimes(1));
    expect((reveal.mock.calls[0][0] as HTMLElement).getAttribute("data-testid")).toBe(
      "notification-permission-group",
    );

    emitSettingsTargetRequest(GENERAL_SETTINGS_TARGETS.notificationSound);
    await waitFor(() => expect(reveal).toHaveBeenCalledTimes(2));
    expect((reveal.mock.calls[1][0] as HTMLElement).getAttribute("data-testid")).toBe(
      "notification-sound-group",
    );
  });
});

describe("NotificationsSettings webhook providers", () => {
  it("offers a webhook provider form next to Apprise", () => {
    render(
      <SettingsSaveProvider>
        <NotificationsSettings />
      </SettingsSaveProvider>,
    );

    expect(screen.getByText("Webhooks")).toBeTruthy();
    expect(screen.getByText("No webhook providers configured yet.")).toBeTruthy();

    fireEvent.click(screen.getByRole("button", { name: "Add Webhook Provider" }));

    fireEvent.change(screen.getByPlaceholderText("Provider name"), {
      target: { value: "GoClaw" },
    });
    fireEvent.change(screen.getByPlaceholderText("Webhook URL"), {
      target: { value: "http://goclaw.local:18789/hooks/kandev/turn-finished" },
    });
    fireEvent.change(screen.getByPlaceholderText("Headers, one per line (Name: value)"), {
      target: { value: "X-Tenant: acme" },
    });
    fireEvent.change(screen.getByPlaceholderText("Secret (optional)"), {
      target: { value: "gateway-token" },
    });

    expect(screen.getByDisplayValue("GoClaw")).toBeTruthy();
    expect(
      screen.getByDisplayValue("http://goclaw.local:18789/hooks/kandev/turn-finished"),
    ).toBeTruthy();
  });

  it("blocks duplicate webhook headers with an actionable message", () => {
    render(
      <SettingsSaveProvider>
        <NotificationsSettings />
      </SettingsSaveProvider>,
    );

    fireEvent.click(screen.getByRole("button", { name: "Add Webhook Provider" }));
    fireEvent.change(screen.getByPlaceholderText("Webhook URL"), {
      target: { value: "https://hooks.example.com/kandev" },
    });
    fireEvent.change(screen.getByPlaceholderText("Headers, one per line (Name: value)"), {
      target: { value: "X-Tenant: acme\nx-tenant: other" },
    });

    expect(screen.getByRole("alert").textContent).toContain(
      "Webhook headers must use valid HTTP header names and must not repeat.",
    );
    fireEvent.click(
      within(screen.getByTestId("settings-floating-save")).getByRole("button", {
        name: "Save changes",
      }),
    );
    const headersInput = screen.getByPlaceholderText("Headers, one per line (Name: value)");
    expect(document.activeElement).toBe(headersInput);
  });
});
