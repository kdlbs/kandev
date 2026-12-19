import type { AgentProfile } from "@/lib/types/http";

/**
 * Draft of a dynamic profile's automatic failed-route retry. The retry limit
 * stays the raw input text so an out-of-range value can be shown and rejected.
 */
export type DynamicFailedRouteAutoRetryDraft = {
  enabled: boolean;
  max: string;
};

export const DEFAULT_FAILED_ROUTE_AUTO_RETRY_MAX = 1;

/** Accepted automatic failed-route retry limits: a whole number from 1 to 3. */
export function isValidFailedRouteAutoRetryMax(value: string): boolean {
  return /^[1-3]$/.test(value.trim());
}

export function failedRouteAutoRetryFromProfile(
  profile: AgentProfile,
): DynamicFailedRouteAutoRetryDraft {
  return {
    enabled: profile.dynamic?.failedRouteAutoRetryEnabled === true,
    max: String(profile.dynamic?.failedRouteAutoRetryMax ?? DEFAULT_FAILED_ROUTE_AUTO_RETRY_MAX),
  };
}

export function failedRouteAutoRetryMaxNumber(draft: DynamicFailedRouteAutoRetryDraft): number {
  return Number(draft.max.trim());
}

/**
 * Numeric dynamic-document value for a draft that may still be incomplete.
 * Invalid text stays invalid (NaN) so a parent save boundary never mistakes
 * "2.0" or an empty field for an accepted limit.
 */
export function failedRouteAutoRetryMaxDraftValue(draft: DynamicFailedRouteAutoRetryDraft): number {
  return isValidFailedRouteAutoRetryMax(draft.max) ? Number(draft.max.trim()) : Number.NaN;
}

/**
 * Applies an edit. Turning the retry off drops an invalid limit draft, so it
 * cannot block saving a setting the user no longer edits.
 */
export function applyFailedRouteAutoRetryPatch(
  current: DynamicFailedRouteAutoRetryDraft,
  patch: Partial<DynamicFailedRouteAutoRetryDraft>,
  saved: DynamicFailedRouteAutoRetryDraft,
): DynamicFailedRouteAutoRetryDraft {
  const next = { ...current, ...patch };
  if (patch.enabled === false && !isValidFailedRouteAutoRetryMax(next.max)) {
    next.max = isValidFailedRouteAutoRetryMax(saved.max)
      ? saved.max
      : String(DEFAULT_FAILED_ROUTE_AUTO_RETRY_MAX);
  }
  return next;
}
