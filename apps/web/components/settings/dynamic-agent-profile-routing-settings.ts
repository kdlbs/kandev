import type { DynamicAgentProfile } from "@/lib/types/agent-profile";
import type { AgentProfile } from "@/lib/types/http";

/**
 * Draft of a dynamic profile's route recovery settings. The retry limit stays
 * the raw input text so an out-of-range value can be shown and rejected.
 */
export type DynamicRoutingSettingsDraft = {
  midTurnFailoverEnabled: boolean;
  failedRouteAutoRetryEnabled: boolean;
  failedRouteAutoRetryMax: string;
};

export const DEFAULT_FAILED_ROUTE_AUTO_RETRY_MAX = 1;

/** Accepted automatic failed-route retry limits: a whole number from 1 to 3. */
export function isValidFailedRouteAutoRetryMax(value: string): boolean {
  return /^[1-3]$/.test(value.trim());
}

export function routingSettingsFromProfile(profile: AgentProfile): DynamicRoutingSettingsDraft {
  return {
    midTurnFailoverEnabled: profile.dynamic?.midTurnFailoverEnabled === true,
    failedRouteAutoRetryEnabled: profile.dynamic?.failedRouteAutoRetryEnabled === true,
    failedRouteAutoRetryMax: String(
      profile.dynamic?.failedRouteAutoRetryMax ?? DEFAULT_FAILED_ROUTE_AUTO_RETRY_MAX,
    ),
  };
}

/** The settings as they belong in the profile's dynamic document. */
export function routingSettingsDocument(
  settings: DynamicRoutingSettingsDraft,
): Pick<
  DynamicAgentProfile,
  "midTurnFailoverEnabled" | "failedRouteAutoRetryEnabled" | "failedRouteAutoRetryMax"
> {
  return {
    midTurnFailoverEnabled: settings.midTurnFailoverEnabled,
    failedRouteAutoRetryEnabled: settings.failedRouteAutoRetryEnabled,
    failedRouteAutoRetryMax: Number(settings.failedRouteAutoRetryMax.trim()),
  };
}

/**
 * Applies a settings edit. Turning the retry off drops an invalid limit draft,
 * so it cannot block saving a setting the user no longer edits.
 */
export function applyRoutingSettingsPatch(
  current: DynamicRoutingSettingsDraft,
  patch: Partial<DynamicRoutingSettingsDraft>,
  saved: DynamicRoutingSettingsDraft,
): DynamicRoutingSettingsDraft {
  const next = { ...current, ...patch };
  if (
    patch.failedRouteAutoRetryEnabled === false &&
    !isValidFailedRouteAutoRetryMax(next.failedRouteAutoRetryMax)
  ) {
    next.failedRouteAutoRetryMax = saved.failedRouteAutoRetryMax;
  }
  return next;
}
