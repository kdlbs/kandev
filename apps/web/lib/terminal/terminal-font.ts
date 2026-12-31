export type FontCategory = "icons" | "ligatures" | "system";

export type TerminalFontPreset = {
  value: string;
  label: string;
  /**
   * Catalog key used instead of `label` when the entry names no typeface.
   * Resolved at render (`FontGroupOptions`), never here — a module-scope `t()`
   * would freeze the copy at the boot locale.
   */
  labelKey?: string;
  category: FontCategory;
};

// i18n-exempt: `value` is a CSS font-family stack and `label` is the typeface's
// own name; both are verbatim data. The one entry that names no typeface
// ("System Default") carries `labelKey` and is resolved at render instead.
export const TERMINAL_FONT_PRESETS: TerminalFontPreset[] = [
  // Nerd Fonts (icon/glyph support)
  {
    value: '"JetBrainsMono Nerd Font", "JetBrains Mono", Menlo, Consolas, monospace',
    label: "JetBrains Mono Nerd Font",
    category: "icons",
  },
  {
    value: '"FiraCode Nerd Font", "Fira Code", Menlo, Consolas, monospace',
    label: "Fira Code Nerd Font",
    category: "icons",
  },
  {
    value: '"MesloLGS NF", "MesloLGS Nerd Font", Menlo, Consolas, monospace',
    label: "MesloLGS Nerd Font",
    category: "icons",
  },
  {
    value: '"Hack Nerd Font", Hack, Menlo, Consolas, monospace',
    label: "Hack Nerd Font",
    category: "icons",
  },
  {
    value: '"CaskaydiaCove Nerd Font", "Cascadia Code", Menlo, Consolas, monospace',
    label: "Cascadia Code Nerd Font",
    category: "icons",
  },
  // Programming fonts (ligatures)
  {
    value: '"JetBrains Mono", "Fira Code", Menlo, Consolas, monospace',
    label: "JetBrains Mono",
    category: "ligatures",
  },
  {
    value: '"Fira Code", "JetBrains Mono", Menlo, Consolas, monospace',
    label: "Fira Code",
    category: "ligatures",
  },
  {
    value: '"Cascadia Code", "Cascadia Mono", Menlo, Consolas, monospace',
    label: "Cascadia Code",
    category: "ligatures",
  },
  {
    value: '"Source Code Pro", "DejaVu Sans Mono", Menlo, Consolas, monospace',
    label: "Source Code Pro",
    category: "ligatures",
  },
  // System monospace (cross-platform fallback chains)
  {
    value: 'Menlo, "DejaVu Sans Mono", Consolas, monospace',
    label: "System Default",
    labelKey: "settings:terminalFontSystemDefault",
    category: "system",
  },
  {
    value: '"SF Mono", Menlo, "DejaVu Sans Mono", Consolas, monospace',
    label: "SF Mono",
    category: "system",
  },
  {
    value: '"Ubuntu Mono", "DejaVu Sans Mono", Menlo, Consolas, monospace',
    label: "Ubuntu Mono",
    category: "system",
  },
];

// i18n-exempt: CSS font-family stack, not copy.
const DEFAULT_FONT_FAMILY = 'Menlo, Monaco, "Courier New", monospace';

export const DEFAULT_FONT_SIZE = 13;

/** Font faces Kandev delivers, by the start of the installed names they stand in for. */
const BUNDLED_FONTS: [installed: string, bundled: string][] = [
  ["firacode", "FiraCodeBundled"],
  ["jetbrainsmono", "JetBrainsMonoBundled"],
];

function bundledFontFor(family: string): string | undefined {
  const name = family.replace(/["'\s]/g, "").toLowerCase();
  return BUNDLED_FONTS.find(([installed]) => name.startsWith(installed))?.[1];
}

/** Puts the delivered font and icons behind the installed names, so an installed font wins. */
function withBundledFont(stack: string): string {
  const families = stack.split(",");
  const bundled = families.map(bundledFontFor);
  const font = bundled.find(Boolean);
  if (!font) return stack;
  families.splice(bundled.lastIndexOf(font) + 1, 0, ` "${font}"`, ' "NerdFontTerminalGlyphs"');
  return families.join(",");
}

export function buildTerminalFontFamily(selected: string | null): string {
  if (!selected) return DEFAULT_FONT_FAMILY;
  return withBundledFont(selected);
}
