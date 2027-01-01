import type { BackendContext } from "../fixtures/backend";

/**
 * Explicit Coordinator parent levels for E2E fixtures.
 *
 * - `default` leaves the environment untouched so the unmodified E2E profile
 *   (Autonomy) is exercised.
 * - `proposals` turns on only the parent Coordinator capability.
 * - `disabled` writes all four compatibility bits false.
 */
export type CoordinatorParentLevel = "default" | "proposals" | "disabled";

export const COORDINATOR_PARENT_ENV: Record<
  Exclude<CoordinatorParentLevel, "default">,
  Record<string, string>
> = {
  disabled: {
    KANDEV_FEATURES_COORDINATOR: "false",
    KANDEV_FEATURES_COORDINATOR_PHASE2: "false",
    KANDEV_FEATURES_COORDINATOR_PHASE3: "false",
    KANDEV_FEATURES_COORDINATOR_PHASE31: "false",
  },
  proposals: {
    KANDEV_FEATURES_COORDINATOR: "true",
    KANDEV_FEATURES_COORDINATOR_PHASE2: "false",
    KANDEV_FEATURES_COORDINATOR_PHASE3: "false",
    KANDEV_FEATURES_COORDINATOR_PHASE31: "false",
  },
};

export async function useCoordinatorParentLevel(
  backend: BackendContext,
  level: CoordinatorParentLevel,
  extraEnv: Record<string, string> = {},
): Promise<() => Promise<void>> {
  const overrides =
    level === "default" ? extraEnv : { ...COORDINATOR_PARENT_ENV[level], ...extraEnv };
  if (Object.keys(overrides).length === 0) return async () => {};
  return backend.useEnv(overrides);
}
