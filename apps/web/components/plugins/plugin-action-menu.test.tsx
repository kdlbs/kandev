import type { PluginActionMenuProps } from "@kdlbs/plugin-sdk";
import { act, cleanup, fireEvent, render, screen } from "@testing-library/react";
import { afterEach, expect, it, vi } from "vitest";
import { buildHostApi } from "@/lib/plugins/host-api";
import { createAppStore } from "@/lib/state/store";
import { i18n } from "@/lib/i18n";
import {
  registerPluginTranslations,
  unregisterPluginTranslations,
} from "@/lib/plugins/plugin-translations";

afterEach(cleanup);

// @covers AC-PLUGINS-UI-KIT-001.1
it("prevents opening an empty or ambiguous menu outside a slot", () => {
  const { ActionMenu } = buildHostApi("menu-test", createAppStore()).ui;
  if (!ActionMenu) throw new Error("Missing host ActionMenu");
  const item = { id: "one", label: "One", onSelect: vi.fn() };
  const { rerender } = render(<ActionMenu label="Preview" items={[item]} />);
  const button = screen.getByRole("button", { name: "Preview" });
  expect(button.hasAttribute("disabled")).toBe(false);
  for (const items of [[], [item, item], [{ ...item, id: " " }], [{ ...item, label: "" }]]) {
    rerender(<ActionMenu label="Preview" items={items} />);
    expect(button.hasAttribute("disabled")).toBe(true);
    button.click();
    expect(screen.queryByRole("menu")).toBeNull();
  }
  expect(item.onSelect).not.toHaveBeenCalled();
});

const runtimeLabel = "Preview";
const runtimeItem = { id: "retry", label: "Retry", onSelect() {} };

it.each([
  ["a missing item ID", { label: runtimeLabel, items: [{ label: "Retry", onSelect() {} }] }],
  ["a null item ID", { label: runtimeLabel, items: [{ ...runtimeItem, id: null }] }],
  ["a non-string item ID", { label: runtimeLabel, items: [{ ...runtimeItem, id: 1 }] }],
  ["a missing item label", { label: runtimeLabel, items: [{ id: "retry", onSelect() {} }] }],
  ["a null item label", { label: runtimeLabel, items: [{ ...runtimeItem, label: null }] }],
  ["a non-string item label", { label: runtimeLabel, items: [{ ...runtimeItem, label: {} }] }],
  ["a missing trigger label", { items: [runtimeItem] }],
  ["a non-string trigger label", { label: {}, items: [runtimeItem] }],
  ["a missing items array", { label: runtimeLabel }],
  ["a non-array items value", { label: runtimeLabel, items: { length: 1 } }],
  ["a null item", { label: runtimeLabel, items: [null] }],
  ["a sparse items array", { label: runtimeLabel, items: new Array(1) }],
  ["a non-function callback", { label: runtimeLabel, items: [{ ...runtimeItem, onSelect: null }] }],
] satisfies [string, unknown][])("disables the menu for %s from a JS plugin", (_name, props) => {
  const { ActionMenu } = buildHostApi("menu-test", createAppStore()).ui;
  if (!ActionMenu) throw new Error("Missing host ActionMenu");
  render(<ActionMenu {...(props as PluginActionMenuProps)} />);
  const button = screen.getByRole("button");
  expect(button.hasAttribute("disabled")).toBe(true);
  button.click();
  expect(screen.queryByRole("menu")).toBeNull();
});

// @covers AC-PLUGINS-UI-KIT-001.2 AC-PLUGINS-UI-KIT-001.3
it("selects once and preserves the result when a mounted menu changes language", async () => {
  const id = "menu-locale";
  const host = buildHostApi(id, createAppStore());
  const previous = i18n.language;
  registerPluginTranslations(id, {
    en: { menu: "Preview", retry: "Retry" },
    "pt-pt": { menu: "Pré-visualizar", retry: "Tentar novamente" },
  });
  function Sample() {
    const { t } = host.i18n.useTranslation();
    const [count, setCount] = host.React.useState(0);
    const Menu = host.ui.ActionMenu!;
    return (
      <>
        <Menu
          label={t("menu")}
          items={[{ id: "retry", label: t("retry"), onSelect: () => setCount((n) => n + 1) }]}
        />
        <output>{count}</output>
      </>
    );
  }
  try {
    await i18n.changeLanguage("en");
    render(<Sample />);
    const open = (name: string) =>
      fireEvent.keyDown(screen.getByRole("button", { name }), { key: "Enter" });
    open("Preview");
    fireEvent.click(await screen.findByRole("menuitem", { name: "Retry" }));
    await act(async () => {
      await i18n.changeLanguage("pt-pt");
    });
    open("Pré-visualizar");
    expect(await screen.findByRole("menuitem", { name: "Tentar novamente" })).toBeTruthy();
    expect(screen.getByRole("status", { hidden: true }).textContent).toBe("1");
  } finally {
    cleanup();
    unregisterPluginTranslations(id);
    await i18n.changeLanguage(previous);
  }
});
