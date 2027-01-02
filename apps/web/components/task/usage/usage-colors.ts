/** Categorical slots in fixed order, validated for color vision on both themes. */
export const USAGE_COLORS = [
  "bg-[var(--usage-entry-1)]",
  "bg-[var(--usage-entry-2)]",
  "bg-[var(--usage-entry-3)]",
  "bg-[var(--usage-entry-4)]",
  "bg-[var(--usage-entry-5)]",
  "bg-[var(--usage-entry-6)]",
  "bg-[var(--usage-entry-7)]",
  "bg-[var(--usage-entry-8)]",
];

export const NEUTRAL_USAGE_COLOR = "bg-muted-foreground/50";

/** Colors are never reused: entries past the last slot are neutral. */
export function usageColor(index: number): string {
  return USAGE_COLORS[index] ?? NEUTRAL_USAGE_COLOR;
}

/** One color per step, by its place in the report, so no metric or view changes it. */
export function stepColors(steps: { key: string; other?: boolean }[]): Map<string, string> {
  return new Map(
    steps.map((step, index) => [step.key, step.other ? NEUTRAL_USAGE_COLOR : usageColor(index)]),
  );
}
