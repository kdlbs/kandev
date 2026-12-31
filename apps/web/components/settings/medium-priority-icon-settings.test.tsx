import { cleanup, fireEvent, render, screen, waitFor } from "@testing-library/react";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { StateProvider, useAppStore } from "@/components/state-provider";
import { defaultState } from "@/lib/state/default-state";
import { SettingsSaveProvider } from "./settings-save-provider";

const updateUserSettings = vi.fn();

vi.mock("@/lib/api", () => ({
  updateUserSettings: (...args: unknown[]) => updateUserSettings(...args),
}));

import { MediumPriorityIconSettings } from "./medium-priority-icon-settings";

function EffectivePreference() {
  const enabled = useAppStore((state) => state.userSettings.showMediumPriorityIcon);
  return <output data-testid="effective">{String(enabled)}</output>;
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
  updateUserSettings.mockReset().mockResolvedValue({});
});

afterEach(cleanup);

describe("MediumPriorityIconSettings", () => {
  it("is off by default and applies only after saving", async () => {
    const toggle = renderSettings();
    expect(toggle.getAttribute("aria-checked")).toBe("false");

    fireEvent.click(toggle);
    expect(screen.getByTestId("effective").textContent).toBe("false");
    expect(updateUserSettings).not.toHaveBeenCalled();

    fireEvent.click(screen.getByRole("button", { name: "Save changes" }));
    await waitFor(() => expect(screen.getByTestId("effective").textContent).toBe("true"));
    expect(updateUserSettings).toHaveBeenCalledExactlyOnceWith({ show_medium_priority_icon: true });
  });

  it("discards an unsaved change", async () => {
    const toggle = renderSettings();
    fireEvent.click(toggle);
    fireEvent.click(screen.getByRole("button", { name: "Reset" }));
    await waitFor(() => expect(toggle.getAttribute("aria-checked")).toBe("false"));
    expect(updateUserSettings).not.toHaveBeenCalled();
  });
});
