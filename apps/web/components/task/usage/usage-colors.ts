/** Categorical slots in fixed order, validated for color vision on both themes. */
export const USAGE_COLORS = [
  "bg-[#257de0] dark:bg-[#338ced]",
  "bg-[#f47230] dark:bg-[#e76624]",
  "bg-[#00b894] dark:bg-[#00a888]",
  "bg-[#f2a600] dark:bg-[#d28e05]",
  "bg-[#ee7fac] dark:bg-[#e24d8b]",
  "bg-[#008a17] dark:bg-[#0aac23]",
  "bg-[#6a4ce2] dark:bg-[#9887ef]",
  "bg-[#ec4647] dark:bg-[#eb6263]",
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
