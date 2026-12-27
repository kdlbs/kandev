import type {
  CoordinatorLevel,
  CoordinatorLevelState,
  RuntimeFlagState,
} from "@/lib/types/runtime-flags";

export const COORDINATOR_FLAG_KEYS = [
  "features.coordinator",
  "features.coordinatorPhase2",
  "features.coordinatorPhase3",
  "features.coordinatorPhase31",
] as const;

export const COORDINATOR_LEVELS: readonly CoordinatorLevel[] = [
  "disabled",
  "proposals",
  "control",
  "autonomy",
  "measured",
] as const;

export function coordinatorLevelFromBits(bits: readonly boolean[]): CoordinatorLevel {
  let count = 0;
  for (const enabled of bits) {
    if (!enabled) break;
    count += 1;
  }
  return COORDINATOR_LEVELS[Math.min(count, COORDINATOR_LEVELS.length - 1)];
}

export function coordinatorLevelRank(level: CoordinatorLevel): number {
  return COORDINATOR_LEVELS.indexOf(level);
}

export function hasCoordinatorFlags(flags: RuntimeFlagState[]): boolean {
  const keys = new Set(flags.map((flag) => flag.key));
  return COORDINATOR_FLAG_KEYS.every((key) => keys.has(key));
}

export function coordinatorFlags(flags: RuntimeFlagState[]): RuntimeFlagState[] {
  const byKey = new Map(flags.map((flag) => [flag.key, flag]));
  return COORDINATOR_FLAG_KEYS.flatMap((key) => {
    const flag = byKey.get(key);
    return flag ? [flag] : [];
  });
}

/**
 * Derives the running and requested coordinator levels from the four
 * compatibility flag states. The two vectors are resolved separately so bits
 * from different snapshots are never combined.
 */
export function deriveCoordinatorLevelState(
  flags: RuntimeFlagState[],
): CoordinatorLevelState | null {
  if (!hasCoordinatorFlags(flags)) return null;
  const states = coordinatorFlags(flags);
  const requestedBits = states.map((flag) => flag.effective_value);
  const runningBits = states.map((flag) =>
    flag.restart_required && flag.requires_restart_to_apply
      ? !flag.effective_value
      : flag.effective_value,
  );
  const lockingEnvVars = states
    .filter((flag) => flag.env_locked)
    .map((flag) => flag.env_var)
    .filter((envVar) => envVar.length > 0);
  const running = coordinatorLevelFromBits(runningBits);
  const requested = coordinatorLevelFromBits(requestedBits);
  return {
    running,
    requested,
    env_locked: lockingEnvVars.length > 0 || states.some((flag) => flag.env_locked),
    locking_env_vars: Array.from(new Set(lockingEnvVars)),
    requires_restart_to_apply: running !== requested,
  };
}

export function defaultCoordinatorLevel(flags: RuntimeFlagState[]): CoordinatorLevel {
  if (!hasCoordinatorFlags(flags)) return "disabled";
  return coordinatorLevelFromBits(coordinatorFlags(flags).map((flag) => flag.default_value));
}

export function hasCoordinatorOverride(flags: RuntimeFlagState[]): boolean {
  return coordinatorFlags(flags).some((flag) => flag.override_value !== null);
}

export function requiresCoordinatorConfirmation(
  from: CoordinatorLevel,
  to: CoordinatorLevel,
): boolean {
  return (
    (to === "autonomy" || to === "measured") &&
    coordinatorLevelRank(to) > coordinatorLevelRank(from)
  );
}
