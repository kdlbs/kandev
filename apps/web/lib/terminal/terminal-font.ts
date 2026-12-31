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

// i18n-exempt: Font family names are CSS data, not user-facing copy.
/** Font faces Kandev delivers, by the supported primary names they stand in for. */
const BUNDLED_FONTS: { aliases: string[]; bundled: string }[] = [
  { aliases: ["FiraCode Nerd Font", "Fira Code"], bundled: "FiraCodeBundled" },
  { aliases: ["JetBrainsMono Nerd Font", "JetBrains Mono"], bundled: "JetBrainsMonoBundled" },
];

function splitFontFamilies(stack: string): string[] {
  const families: string[] = [];
  let quote: string | undefined;
  let escaped = false;
  let start = 0;

  for (let index = 0; index < stack.length; index += 1) {
    const character = stack[index];
    if (escaped) {
      escaped = false;
      continue;
    }
    if (quote && character === "\\") {
      escaped = true;
      continue;
    }
    if (quote) {
      if (character === quote) quote = undefined;
      continue;
    }
    if (character === '"' || character === "'") {
      quote = character;
    } else if (character === ",") {
      families.push(stack.slice(start, index).trim());
      start = index + 1;
    }
  }

  families.push(stack.slice(start).trim());
  return families;
}

function bundledFontFor(family: string): string | undefined {
  const trimmed = family.trim();
  const quote = trimmed[0];
  const unquoted =
    (quote === '"' || quote === "'") && trimmed.at(-1) === quote ? trimmed.slice(1, -1) : trimmed;
  const name = unquoted.replace(/\s+/g, " ").toLowerCase();
  return BUNDLED_FONTS.find(({ aliases }) => aliases.some((alias) => alias.toLowerCase() === name))
    ?.bundled;
}

/** Puts delivered faces behind the supported installed names, so installed fonts win. */
function withBundledFont(stack: string): string {
  const families = splitFontFamilies(stack);
  const font = bundledFontFor(families[0] ?? "");
  if (!font) return stack;
  let insertionIndex = 1;
  while (bundledFontFor(families[insertionIndex] ?? "") === font) insertionIndex += 1;
  families.splice(insertionIndex, 0, `"${font}"`, '"NerdFontTerminalGlyphs"');
  return families.join(", ");
}

export function buildTerminalFontFamily(selected: string | null): string {
  if (!selected) return DEFAULT_FONT_FAMILY;
  return withBundledFont(selected);
}
