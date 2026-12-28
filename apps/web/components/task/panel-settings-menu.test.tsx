import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { cleanup, fireEvent, render, screen, waitFor } from "@testing-library/react";
import { TooltipProvider } from "@kandev/ui/tooltip";
import { StateProvider, useAppStoreApi } from "@/components/state-provider";
import { useShowIgnoredPreference } from "@/hooks/domains/settings/use-show-ignored-preference";
import { PanelSettingsMenu } from "./panel-settings-menu";

const mocks = vi.hoisted(() => ({ request: vi.fn(), http: vi.fn(), toast: vi.fn() }));
vi.mock("@/lib/ws/connection", () => ({
  getWebSocketClient: () => ({ request: mocks.request }),
}));
vi.mock("@/lib/api/domains/settings-api", async (importOriginal) => ({
  ...(await importOriginal<object>()),
  updateUserSettings: mocks.http,
}));
vi.mock("@/components/toast-provider", () => ({ useToast: () => ({ toast: mocks.toast }) }));

let store: ReturnType<typeof useAppStoreApi>;

function Harness({ onRetry }: { onRetry?: () => void }) {
  store = useAppStoreApi();
  const { showIgnored, saving, setShowIgnored } = useShowIgnoredPreference("filesPanelShowIgnored");
  return (
    <PanelSettingsMenu
      testId="menu"
      showIgnored={showIgnored}
      saving={saving}
      onShowIgnoredChange={(checked) => void setShowIgnored(checked)}
      onRetry={onRetry}
    />
  );
}

function openMenu(onRetry?: () => void) {
  render(
    <StateProvider>
      <TooltipProvider>
        <Harness onRetry={onRetry} />
      </TooltipProvider>
    </StateProvider>,
  );
  const trigger = screen.getByTestId("menu");
  fireEvent.pointerDown(trigger, { button: 0, ctrlKey: false });
  fireEvent.click(trigger);
}

const checkbox = () => screen.getByRole("menuitemcheckbox", { name: "Show ignored files" });

beforeEach(() => {
  mocks.request.mockReset();
  mocks.http.mockReset();
  mocks.toast.mockReset();
});
afterEach(cleanup);

// @covers AC-UI-IGNORED-FILES-VISIBILITY-001.4
describe("PanelSettingsMenu show ignored files", () => {
  it("sends one save while disabled, then restores only its own field on failure", async () => {
    let rejectSocket!: (reason: Error) => void;
    mocks.request.mockReturnValue(new Promise((_resolve, reject) => (rejectSocket = reject)));
    mocks.http.mockRejectedValue(new Error("offline"));
    openMenu();

    fireEvent.click(checkbox());
    fireEvent.click(checkbox());
    expect(mocks.request).toHaveBeenCalledOnce();
    expect(mocks.request).toHaveBeenCalledWith("user.settings.update", {
      files_panel_show_ignored: false,
    });
    expect(checkbox().getAttribute("aria-checked")).toBe("false");
    expect(checkbox().hasAttribute("data-disabled")).toBe(true);

    const { userSettings, setUserSettings } = store.getState();
    setUserSettings({ ...userSettings, changesPanelShowIgnored: true });
    rejectSocket(new Error("closed"));

    await waitFor(() => expect(mocks.toast).toHaveBeenCalledOnce());
    expect(store.getState().userSettings.filesPanelShowIgnored).toBe(true);
    expect(store.getState().userSettings.changesPanelShowIgnored).toBe(true);
    await waitFor(() => expect(checkbox().hasAttribute("data-disabled")).toBe(false));
  });

  it("keeps the choice when the HTTP fallback succeeds and offers retry", async () => {
    mocks.request.mockRejectedValue(new Error("closed"));
    mocks.http.mockResolvedValue({});
    const onRetry = vi.fn();
    openMenu(onRetry);

    fireEvent.click(checkbox());
    await waitFor(() => expect(checkbox().hasAttribute("data-disabled")).toBe(false));
    expect(store.getState().userSettings.filesPanelShowIgnored).toBe(false);
    expect(mocks.toast).not.toHaveBeenCalled();

    fireEvent.click(screen.getByRole("menuitem", { name: "Retry ignored file status" }));
    expect(onRetry).toHaveBeenCalledOnce();
  });
});
