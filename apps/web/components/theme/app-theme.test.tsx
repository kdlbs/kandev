import { StateProvider, useAppStoreApi } from "@/components/state-provider";
import { getThemeDefinition, listThemes } from "@/lib/api/domains/themes-api";
import type { ThemeDefinition } from "@/lib/theme/theme-types";
import {
  act,
  renderHook,
  waitFor,
  cleanup,
  fireEvent,
  render,
  screen,
} from "@testing-library/react";
import { useEffect } from "react";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { AppThemeProvider, useTheme } from "./app-theme";

function ThemeProbe() {
  const { theme, savedTheme, previewTheme, commitTheme, restoreTheme } = useTheme();
  return (
    <div>
      <span data-testid="current-theme">{theme}</span>
      <span data-testid="saved-theme">{savedTheme}</span>
      <button type="button" onClick={() => previewTheme("light")}>
        Preview light
      </button>
      <button type="button" onClick={() => commitTheme("light")}>
        Save light
      </button>
      <button type="button" onClick={restoreTheme}>
        Discard preview
      </button>
    </div>
  );
}

describe("AppThemeProvider settings preview", () => {
  beforeEach(() => {
    window.localStorage.setItem("theme", "dark");
    vi.stubGlobal("matchMedia", () => ({
      matches: false,
      addEventListener: vi.fn(),
      removeEventListener: vi.fn(),
    }));
  });

  afterEach(() => {
    cleanup();
    document.documentElement.className = "";
    window.localStorage.clear();
    vi.unstubAllGlobals();
  });

  it("applies the initial resolved theme before descendant passive effects", () => {
    const observedRootThemes: string[] = [];

    function InitialThemeProbe() {
      useEffect(() => {
        observedRootThemes.push(document.documentElement.className);
      }, []);
      return null;
    }

    render(
      <AppThemeProvider>
        <InitialThemeProbe />
      </AppThemeProvider>,
    );

    expect(observedRootThemes).toEqual(["dark"]);
  });

  it("previews without writing storage and restores the saved theme", () => {
    render(
      <AppThemeProvider>
        <ThemeProbe />
      </AppThemeProvider>,
    );

    fireEvent.click(screen.getByRole("button", { name: "Preview light" }));

    expect(screen.getByTestId("current-theme").textContent).toBe("light");
    expect(screen.getByTestId("saved-theme").textContent).toBe("dark");
    expect(window.localStorage.getItem("theme")).toBe("dark");

    fireEvent.click(screen.getByRole("button", { name: "Discard preview" }));
    expect(screen.getByTestId("current-theme").textContent).toBe("dark");
  });

  it("writes the durable theme only when committed", () => {
    render(
      <AppThemeProvider>
        <ThemeProbe />
      </AppThemeProvider>,
    );

    fireEvent.click(screen.getByRole("button", { name: "Save light" }));

    expect(screen.getByTestId("saved-theme").textContent).toBe("light");
    expect(window.localStorage.getItem("theme")).toBe("light");
  });
});

vi.mock("@/lib/api/domains/themes-api", () => ({
  listThemes: vi.fn(),
  getThemeDefinition: vi.fn(),
}));

const night = "theme:aurora/night";
const definition: ThemeDefinition = {
  schema_version: 1,
  base: "dark",
  ui: { background: "#272822" },
};
async function mountThemes() {
  localStorage.setItem("theme", "dark");
  vi.mocked(listThemes).mockResolvedValue({
    boot_id: "a",
    revision: 1,
    themes: [
      {
        package_id: "aurora",
        package_name: "Aurora",
        key: "night",
        label: "Night",
        base: "dark",
        version: "1",
        digest: "abc",
      },
    ],
  });
  const { result } = renderHook(() => ({ ...useTheme(), store: useAppStoreApi() }), {
    wrapper: ({ children }) => (
      <StateProvider>
        <AppThemeProvider>{children}</AppThemeProvider>
      </StateProvider>
    ),
  });
  await waitFor(() => expect(result.current.themeInventory?.revision).toBe(1));
  return result;
}

describe("palette theme selection", () => {
  afterEach(() => {
    cleanup();
    vi.restoreAllMocks();
    localStorage.clear();
    document.documentElement.removeAttribute("style");
  });
  // @covers AC-UI-APP-THEMES-003.2
  it("commits an uncached variant only after loading it", async () => {
    const result = await mountThemes();
    const canFinishOlderSave = result.current.captureThemeSaveGuard();
    expect(canFinishOlderSave()).toBe(true);
    const pending = Promise.withResolvers<ThemeDefinition>();
    vi.mocked(getThemeDefinition).mockReturnValueOnce(pending.promise);
    const selection = result.current.selectTheme(night);
    expect(canFinishOlderSave()).toBe(false);
    expect(localStorage.getItem("theme")).toBe("dark");
    expect(result.current.theme).toBe("dark");
    await act(async () => {
      pending.resolve(definition);
      await selection;
    });
    expect(result.current.savedTheme).toBe(night);
    expect(localStorage.getItem("theme")).toBe(night);
    expect(result.current.effectiveTheme.digest).toBe("abc");
  });

  // @covers AC-UI-APP-THEMES-003.4
  it.each(["built-in", "preview", "removal", "logout"])(
    "ignores late content after %s",
    async (reason) => {
      const result = await mountThemes();
      const pending = Promise.withResolvers<ThemeDefinition>();
      vi.mocked(getThemeDefinition).mockReturnValueOnce(pending.promise);
      const selection = result.current.selectTheme(night);
      act(() => {
        if (reason === "built-in") result.current.setTheme("light");
        if (reason === "preview") result.current.previewTheme("light");
        if (reason === "removal")
          result.current.store
            .getState()
            .setThemeInventory({ boot_id: "a", revision: 2, themes: [] });
        if (reason === "logout")
          result.current.store.setState((s) => ({ auth: { ...s.auth, authenticated: false } }));
      });
      pending.resolve(definition);
      if (reason === "removal") await expect(selection).rejects.toThrow();
      else await selection;
      expect(localStorage.getItem("theme")).toBe(reason === "built-in" ? "light" : "dark");
      expect(result.current.theme).toBe(
        ["built-in", "preview"].includes(reason) ? "light" : "dark",
      );
      expect(result.current.store.getState().themeDefinitions).toEqual({});
    },
  );

  it("preserves a choice saved in another tab while a variant loads", async () => {
    const result = await mountThemes();
    const pending = Promise.withResolvers<ThemeDefinition>();
    vi.mocked(getThemeDefinition).mockReturnValueOnce(pending.promise);
    const selection = result.current.selectTheme(night);
    localStorage.setItem("theme", "light");
    await act(async () => {
      pending.resolve(definition);
      await selection;
    });
    expect(localStorage.getItem("theme")).toBe("light");
    expect(result.current.savedTheme).not.toBe(night);
  });

  it("keeps the previous theme when storage rejects the choice", async () => {
    const result = await mountThemes();
    vi.mocked(getThemeDefinition).mockResolvedValueOnce(definition);
    vi.spyOn(window.localStorage, "setItem").mockImplementation(() => {
      throw new Error("blocked");
    });
    await expect(result.current.selectTheme(night)).rejects.toThrow("blocked");
    expect(result.current.theme).toBe("dark");
    expect(result.current.savedTheme).toBe("dark");
  });
});
