import type { RuntimeFlagState } from "@/lib/types/runtime-flags";
import { COORDINATOR_FLAG_KEYS } from "@/lib/runtime-flags/coordinator-level";

export const AUTH_FLAG_KEY = "features.auth";
export const ORGANIZATIONS_FLAG_KEY = "features.multiTenancy";
export const INSTALLATION_CONTROLS_HREF = "/settings/system/installation-controls";
export const FEATURE_TOGGLES_HREF = "/settings/system/feature-toggles";

/** Stable feature rows are permanent installation controls, not experiments. */
export function isInstallationControlFlag(flag: RuntimeFlagState): boolean {
  return flag.kind === "feature" && flag.stability === "stable";
}

export function isCoordinatorFlag(flag: RuntimeFlagState): boolean {
  return (COORDINATOR_FLAG_KEYS as readonly string[]).includes(flag.key);
}

export function isFeatureToggleFlag(flag: RuntimeFlagState): boolean {
  return !isCoordinatorFlag(flag) && !isInstallationControlFlag(flag);
}

export function runtimeFlagRunningValue(
  flag: RuntimeFlagState,
  persistedFlag: RuntimeFlagState = flag,
): boolean {
  return persistedFlag.restart_required && persistedFlag.requires_restart_to_apply
    ? !persistedFlag.effective_value
    : persistedFlag.effective_value;
}

/** Merge server snapshots for hidden controls while preserving visible drafts. */
export function mergePersistedHiddenFlags(
  current: RuntimeFlagState[],
  persisted: RuntimeFlagState[],
  isVisible: (flag: RuntimeFlagState) => boolean,
): RuntimeFlagState[] {
  const persistedByKey = new Map(persisted.map((flag) => [flag.key, flag]));
  let changed = false;
  const merged = current.map((item) => {
    if (isVisible(item)) return item;
    const saved = persistedByKey.get(item.key);
    if (!saved) return item;
    if (
      saved.effective_value === item.effective_value &&
      saved.override_value === item.override_value &&
      saved.source === item.source &&
      saved.requires_restart_to_apply === item.requires_restart_to_apply
    ) {
      return item;
    }
    changed = true;
    return saved;
  });
  if (!changed) return current;
  const present = new Set(current.map((flag) => flag.key));
  const additions = persisted.filter((flag) => !isVisible(flag) && !present.has(flag.key));
  return additions.length > 0 ? [...merged, ...additions] : merged;
}

export function organizationDependencyMissing(flags: RuntimeFlagState[]): boolean {
  const auth = flags.find((flag) => flag.key === AUTH_FLAG_KEY);
  const organizations = flags.find((flag) => flag.key === ORGANIZATIONS_FLAG_KEY);
  return organizations?.effective_value === true && auth?.effective_value !== true;
}
