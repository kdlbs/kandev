import { USAGE_COLORS, NEUTRAL_USAGE_COLOR } from "@/components/task/usage/usage-colors";

const MAX_USAGE_COLORS = USAGE_COLORS.length;

export function assignUsageEntryColors(
  keys: string[],
  previous: ReadonlyMap<string, number> = new Map(),
): Map<string, number> {
  const assigned = new Map(previous);
  const occupied = new Set(assigned.values());
  for (const key of keys) {
    if (assigned.has(key)) continue;
    let slot = 0;
    while (occupied.has(slot)) slot++;
    if (slot >= MAX_USAGE_COLORS) {
      assigned.set(key, stableColorIndex(key));
      continue;
    }
    assigned.set(key, slot);
    occupied.add(slot);
  }
  return assigned;
}

export function usageEntryColor(index: number): string {
  return index >= 0 && index < MAX_USAGE_COLORS
    ? `var(--usage-entry-${index + 1})`
    : "var(--muted-foreground)";
}

export function usageEntryColorClass(index: number): string {
  return index >= 0 && index < MAX_USAGE_COLORS
    ? `bg-[var(--usage-entry-${index + 1})]`
    : NEUTRAL_USAGE_COLOR;
}

function stableColorIndex(key: string): number {
  let hash = 2166136261;
  for (const character of key) {
    hash ^= character.codePointAt(0) ?? 0;
    hash = Math.imul(hash, 16777619);
  }
  return (hash >>> 0) % MAX_USAGE_COLORS;
}
