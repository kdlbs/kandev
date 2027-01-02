import { USAGE_COLORS, NEUTRAL_USAGE_COLOR } from "@/components/task/usage/usage-colors";

const MAX_USAGE_COLORS = USAGE_COLORS.length;

/** A slot is never shared or reassigned. Entries past the last slot are neutral. */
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
      assigned.set(key, MAX_USAGE_COLORS);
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

export function entriesWithOwnColor(colors: ReadonlyMap<string, number>): Set<string> {
  return new Set([...colors].filter(([, slot]) => slot < MAX_USAGE_COLORS).map(([key]) => key));
}
