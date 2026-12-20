/** A toolbar count the panel can be filtered to. */
export type EnvironmentFilter = "pending" | "conflict" | "missing";

export const ENVIRONMENT_FILTERS: readonly EnvironmentFilter[] = ["pending", "conflict", "missing"];

export type EnvironmentStateCounts = Record<EnvironmentFilter, number>;

export type RowFlags = Partial<Record<EnvironmentFilter, boolean | undefined>>;

export type FilteredRows<T> = {
  rows: T[];
  total: number;
  /** True when a filter is active and nothing in the group matches it. */
  hidden: boolean;
};

/** Rows of one group under the active filter; a matching group header keeps every row. */
export function filterGroupRows<T>(
  rows: T[],
  flagsOf: (row: T) => RowFlags,
  filter: EnvironmentFilter | null,
  groupFlags?: RowFlags,
): FilteredRows<T> {
  if (!filter || groupFlags?.[filter]) return { rows, total: rows.length, hidden: false };
  const matched = rows.filter((row) => Boolean(flagsOf(row)[filter]));
  return { rows: matched, total: rows.length, hidden: matched.length === 0 };
}

export function countEnvironmentStates(input: {
  pendingKeys: number;
  conflictKeys: number;
  missingReferences: number;
}): EnvironmentStateCounts {
  return {
    pending: input.pendingKeys,
    conflict: input.conflictKeys,
    missing: input.missingReferences,
  };
}

/** A filter whose count dropped to zero no longer applies. */
export function activeFilter(
  filter: EnvironmentFilter | null,
  counts: EnvironmentStateCounts,
): EnvironmentFilter | null {
  return filter && counts[filter] > 0 ? filter : null;
}
