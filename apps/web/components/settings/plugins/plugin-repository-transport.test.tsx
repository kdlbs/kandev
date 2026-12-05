import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { cleanup, fireEvent, render, screen, waitFor } from "@testing-library/react";
import { StateProvider } from "@/components/state-provider";
import type { PluginRecord } from "@/lib/types/plugins";

const setPluginAllowInsecureHTTP = vi.fn();
vi.mock("@/lib/api/domains/plugins-api", async () => {
  const actual = await vi.importActual<typeof import("@/lib/api/domains/plugins-api")>(
    "@/lib/api/domains/plugins-api",
  );
  return {
    ...actual,
    setPluginAllowInsecureHTTP: (...args: unknown[]) => setPluginAllowInsecureHTTP(...args),
  };
});

import { PluginRepositoryTransport } from "./plugin-repository-transport";

const TOGGLE_TEST_ID = "plugin-allow-insecure-http";

const plugin = (overrides: Partial<PluginRecord> = {}): PluginRecord => ({
  id: "kandev-plugin-forgejo",
  api_version: 1,
  version: "1.0.0",
  display_name: "Forgejo",
  description: "",
  author: "Kandev",
  categories: [],
  capabilities: {},
  repository_providers: ["forgejo"],
  status: "active",
  install_path: "/tmp/plugin",
  signed: true,
  installed_at: "2026-01-01T00:00:00Z",
  restart_count: 0,
  allow_insecure_http: false,
  ...overrides,
});

function renderSetting(record: PluginRecord) {
  return render(
    <StateProvider
      initialState={{ plugins: { items: [record], loading: false, loaded: true, error: null } }}
    >
      <PluginRepositoryTransport plugin={record} />
    </StateProvider>,
  );
}

beforeEach(() => setPluginAllowInsecureHTTP.mockReset());
afterEach(() => cleanup());

describe("PluginRepositoryTransport", () => {
  it("shows the cleartext warning with the setting off", () => {
    renderSetting(plugin());
    expect(screen.getByTestId("plugin-repository-transport-card")).not.toBeNull();
    expect(screen.getByTestId(TOGGLE_TEST_ID).getAttribute("aria-checked")).toBe("false");
    expect(screen.getByTestId("plugin-insecure-http-warning").textContent).toContain(
      "sent in cleartext over HTTP",
    );
  });

  it("persists the opt-in and reflects the returned record", async () => {
    const updated = plugin({ allow_insecure_http: true });
    setPluginAllowInsecureHTTP.mockResolvedValueOnce(updated);
    renderSetting(plugin());

    fireEvent.click(screen.getByTestId(TOGGLE_TEST_ID));

    await waitFor(() =>
      expect(setPluginAllowInsecureHTTP).toHaveBeenCalledWith("kandev-plugin-forgejo", true),
    );
    await waitFor(() =>
      expect(screen.getByTestId(TOGGLE_TEST_ID).getAttribute("aria-checked")).toBe("true"),
    );
    expect(screen.getByTestId("plugin-insecure-http-warning").textContent).toContain("enabled");
  });

  it("keeps the switch off and shows an alert when the update fails", async () => {
    setPluginAllowInsecureHTTP.mockRejectedValueOnce(new Error("network"));
    renderSetting(plugin());

    fireEvent.click(screen.getByTestId(TOGGLE_TEST_ID));

    expect(await screen.findByRole("alert")).not.toBeNull();
    expect(screen.getByTestId(TOGGLE_TEST_ID).getAttribute("aria-checked")).toBe("false");
  });
});
