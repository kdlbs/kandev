import { cleanup, render, screen, fireEvent } from "@testing-library/react";
import { afterEach, expect, it, vi } from "vitest";
import type { MarketplaceEntry } from "@/lib/types/plugins";
import { ThemeMarketplace } from "./theme-marketplace";

const entry: MarketplaceEntry = {
  id: "night",
  kind: "theme",
  name: "Night",
  version: "2.0.0",
  author: "Atelier",
  license: "MIT",
  description: "Soft charcoal",
  categories: ["theme"],
  stars: 3,
  updated_at: "",
  source_id: "official",
  source_name: "Official",
  package_url: "https://example.org/theme.tgz",
  package_sha256: "a".repeat(64),
  repo_url: "https://example.org/night",
  icon_url: "",
  min_kandev_version: "",
  install_state: "available",
};
vi.mock("@/hooks/domains/plugins/use-marketplace", () => ({
  useMarketplace: () => ({
    catalog: { themes: [entry], plugins: [], sources: [] },
    softReload: vi.fn(),
    reload: vi.fn(),
  }),
}));
afterEach(() => {
  cleanup();
  entry.install_state = "available";
  delete entry.installed_version;
});
const props = {
  canManage: true,
  onChange: vi.fn(async () => {}),
  busy: new Set<string>(),
  errors: {},
  installed: [],
  onRefresh: vi.fn(),
};
it("offers only direct installation on the shared card", () => {
  render(<ThemeMarketplace {...props} />);
  expect(screen.getByTestId("marketplace-entry-night")).toBeTruthy();
  expect(screen.getByText("MIT")).toBeTruthy();
  fireEvent.click(screen.getByRole("button", { name: "Install" }));
  expect(props.onChange).toHaveBeenCalledWith(entry);
  expect(screen.queryByRole("dialog")).toBeNull();
});
it("keeps the catalog readable without member mutations", () => {
  render(<ThemeMarketplace {...props} canManage={false} />);
  expect(screen.getByText("Night")).toBeTruthy();
  expect(screen.queryByRole("button", { name: /Install|Remove|Import theme|Refresh/ })).toBeNull();
});
it("does not offer a delete for an unresolved installed ID", () => {
  entry.install_state = "installed";
  entry.installed_version = "1.0.0";
  render(<ThemeMarketplace {...props} />);
  expect(screen.queryByRole("button", { name: /Install|Remove/ })).toBeNull();
});

it("reconciles an interrupted request without repeating the write or resetting search", async () => {
  const pending = Promise.withResolvers<void>();
  const onChange = vi.fn(() => pending.promise);
  const onRefresh = vi.fn();
  const view = render(<ThemeMarketplace {...props} onChange={onChange} onRefresh={onRefresh} />);
  fireEvent.click(screen.getByRole("button", { name: "Install" }));
  const search = screen.getByTestId("marketplace-search") as HTMLInputElement;
  fireEvent.change(search, { target: { value: "changed" } });
  pending.resolve();
  await vi.waitFor(() => expect(onRefresh).toHaveBeenCalledOnce());
  entry.install_state = "installed";
  entry.installed_version = "2.0.0";
  view.rerender(<ThemeMarketplace {...props} onChange={onChange} onRefresh={onRefresh} />);
  fireEvent.click(screen.getByRole("button", { name: "Try again" }));
  expect(onRefresh).toHaveBeenCalledTimes(2);
  expect(onChange).toHaveBeenCalledOnce();
  expect(search.value).toBe("changed");
});
