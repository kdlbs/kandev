import type { DynamicAgentCandidate, DynamicAgentSelection } from "@/lib/types/agent-profile";

type TierPolicy = NonNullable<DynamicAgentSelection["tier"]>;
type Tier = { number: number; policy: TierPolicy };
type TierRow = { candidate: DynamicAgentCandidate; tier: Tier };
const defaultTier = (): TierPolicy => ({ mode: "order", on_failure: "same_tier_next" });

export function joinsPrevious(row: DynamicAgentCandidate): boolean {
  return row.policies.selection?.join_previous === true;
}

function groupTierRows(rows: DynamicAgentCandidate[]): TierRow[] {
  let tier: Tier = { number: 0, policy: defaultTier() };
  return rows.map((candidate, index) => {
    if (index === 0 || !joinsPrevious(candidate)) {
      tier = {
        number: tier.number + 1,
        policy: candidate.policies.selection?.tier ?? defaultTier(),
      };
    }
    return { candidate, tier };
  });
}

export function tierNumbers(rows: DynamicAgentCandidate[]): number[] {
  return groupTierRows(rows).map(({ tier }) => tier.number);
}

function withOwnership(
  row: DynamicAgentCandidate,
  position: number,
  joined: boolean,
  policy: TierPolicy,
): DynamicAgentCandidate {
  const selection: DynamicAgentSelection = { ...row.policies.selection, join_previous: joined };
  if (joined) delete selection.tier;
  else selection.tier = { ...policy };
  return { ...row, position, policies: { ...row.policies, selection } };
}

function rebuild(rows: TierRow[]): DynamicAgentCandidate[] {
  return rows.map(({ candidate, tier }, index) =>
    withOwnership(candidate, index, rows[index - 1]?.tier === tier, tier.policy),
  );
}

export function moveTierCandidate(
  rows: DynamicAgentCandidate[],
  index: number,
  direction: -1 | 1,
): DynamicAgentCandidate[] {
  const target = index + direction;
  if (index < 0 || index >= rows.length || target < 0 || target >= rows.length) return rows;
  const moved = groupTierRows(rows);
  [moved[index], moved[target]] = [moved[target], moved[index]];
  return rebuild(moved);
}

export function removeTierCandidate(
  rows: DynamicAgentCandidate[],
  index: number,
): DynamicAgentCandidate[] {
  return rebuild(groupTierRows(rows).filter((_, position) => position !== index));
}

export function toggleTierJoin(
  rows: DynamicAgentCandidate[],
  position: number,
): DynamicAgentCandidate[] {
  if (position <= 0 || position >= rows.length) return rows;
  const original = groupTierRows(rows);
  const joining = !joinsPrevious(rows[position]);
  const upper = original[position - 1].tier;
  const changed = original[position].tier;
  return original.map(({ candidate, tier }, index) => {
    const policy = joining && tier === changed ? upper.policy : tier.policy;
    return withOwnership(
      candidate,
      index,
      index === position ? joining : index > 0 && joinsPrevious(candidate),
      policy,
    );
  });
}
