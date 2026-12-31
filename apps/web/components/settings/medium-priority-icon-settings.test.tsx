import { act, cleanup, fireEvent, render, screen, waitFor } from "@testing-library/react";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { StateProvider, useAppStore, useAppStoreApi } from "@/components/state-provider";
import { defaultState } from "@/lib/state/default-state";
import { SettingsSaveProvider } from "./settings-save-provider";

const updateUserSettings = vi.fn();

vi.mock("@/lib/api", () => ({
  updateUserSettings: (...args: unknown[]) => updateUserSettings(...args),
}));

import { MediumPriorityIconSettings } from "./medium-priority-icon-settings";

const SAVE = { name: "Save changes" };
const CHECKED = "aria-checked";

let store: ReturnType<typeof useAppStoreApi>;

function EffectivePreference() {
  store = useAppStoreApi();
  const enabled = useAppStore((state) => state.userSettings.showMediumPriorityIcon);
  return <output data-testid="effective">{String(enabled)}</output>;
}

const response = (enabled: boolean, revision: number) => ({
  settings: { show_medium_priority_icon: enabled, revision },
});

/** A settings event from the server, as another tab or this save's own echo sends it. */
function receiveSetting(enabled: boolean, revision: number) {
  const current = store.getState().userSettings;
  act(() =>
    store.getState().setUserSettings({ ...current, showMediumPriorityIcon: enabled, revision }),
  );
}

/** Turns the setting on and saves, and leaves the request open until the returned call. */
function startSave(toggle: HTMLElement) {
  let finish: (value: unknown) => void = () => {};
  updateUserSettings.mockReturnValue(new Promise((resolve) => (finish = resolve)));
  fireEvent.click(toggle);
  fireEvent.click(screen.getByRole("button", SAVE));
  return (value: unknown) => act(async () => finish(value));
}

function renderSettings() {
  render(
    <StateProvider initialState={{ userSettings: defaultState.userSettings }}>
      <SettingsSaveProvider>
        <MediumPriorityIconSettings />
        <EffectivePreference />
      </SettingsSaveProvider>
    </StateProvider>,
  );
  return screen.getByRole("switch", { name: "Show icon for medium priority" });
}

beforeEach(() => {
  updateUserSettings.mockReset().mockResolvedValue(response(true, 1));
});

afterEach(cleanup);

describe("MediumPriorityIconSettings", () => {
  it("is off by default and applies only after saving", async () => {
    const toggle = renderSettings();
    expect(toggle.getAttribute(CHECKED)).toBe("false");

    fireEvent.click(toggle);
    expect(screen.getByTestId("effective").textContent).toBe("false");
    expect(updateUserSettings).not.toHaveBeenCalled();

    fireEvent.click(screen.getByRole("button", SAVE));
    await waitFor(() => expect(screen.getByTestId("effective").textContent).toBe("true"));
    expect(updateUserSettings).toHaveBeenCalledExactlyOnceWith({ show_medium_priority_icon: true });
  });

  it("discards an unsaved change", async () => {
    const toggle = renderSettings();
    fireEvent.click(toggle);
    fireEvent.click(screen.getByRole("button", { name: "Reset" }));
    await waitFor(() => expect(toggle.getAttribute(CHECKED)).toBe("false"));
    expect(updateUserSettings).not.toHaveBeenCalled();
  });

  it("keeps a newer value from another tab when its own save answers late", async () => {
    const toggle = renderSettings();
    const finish = startSave(toggle);
    receiveSetting(false, 12);
    await finish(response(true, 11));

    expect(screen.getByTestId("effective").textContent).toBe("false");
    expect(toggle.getAttribute(CHECKED)).toBe("false");
    expect(screen.queryByRole("button", SAVE)).toBeNull();
  });

  it("keeps an edit made during the save when the server confirms the first one", async () => {
    const toggle = renderSettings();
    const finish = startSave(toggle);
    fireEvent.click(toggle);
    receiveSetting(true, 1);
    expect(toggle.getAttribute(CHECKED)).toBe("false");
    await finish(response(true, 1));

    expect(toggle.getAttribute(CHECKED)).toBe("false");
    expect(screen.getByTestId("effective").textContent).toBe("true");
    expect(screen.getByRole("button", SAVE)).toBeTruthy();
  });

  it("follows the server again after a change is switched back by hand", () => {
    const toggle = renderSettings();
    fireEvent.click(toggle);
    fireEvent.click(toggle);
    receiveSetting(true, 5);
    expect(toggle.getAttribute(CHECKED)).toBe("true");
  });

  it("clears a draft when successive remote settings values match then move away", () => {
    const toggle = renderSettings();
    fireEvent.click(toggle);

    receiveSetting(true, 12);
    expect(toggle.getAttribute(CHECKED)).toBe("true");
    expect(screen.queryByRole("button", SAVE)).toBeNull();

    receiveSetting(false, 13);
    expect(toggle.getAttribute(CHECKED)).toBe("false");
    expect(screen.queryByRole("button", SAVE)).toBeNull();
  });
});
