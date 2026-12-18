"use client";

import { useTranslation } from "react-i18next";
import { Input } from "@kandev/ui/input";
import { Label } from "@kandev/ui/label";
import { Switch } from "@kandev/ui/switch";
import type { DynamicFailedRouteAutoRetryDraft } from "@/components/settings/dynamic-agent-profile-routing-settings";

type Props = {
  draft: DynamicFailedRouteAutoRetryDraft;
  maxValid: boolean;
  onChange: (patch: Partial<DynamicFailedRouteAutoRetryDraft>) => void;
};

/**
 * Opt-in automatic Retry of a dynamic route a provider-capacity failure left
 * in recovery. Off by default and independent of mid-turn failover.
 */
export function DynamicFailedRouteAutoRetryField({ draft, maxValid, onChange }: Props) {
  const { t } = useTranslation();
  return (
    <div
      className="space-y-3 rounded-md border p-3"
      data-testid="dynamic-profile-failed-route-auto-retry"
    >
      <div className="flex items-start justify-between gap-4">
        <div className="min-w-0 space-y-1">
          <Label
            htmlFor="dynamic-profile-failed-route-auto-retry-switch"
            className="text-sm font-medium"
          >
            {t("agents:dynamicFailedRouteAutoRetryEnabled")}
          </Label>
          <p className="text-xs leading-relaxed text-muted-foreground">
            {t("agents:dynamicFailedRouteAutoRetryDescription")}
          </p>
        </div>
        <Switch
          id="dynamic-profile-failed-route-auto-retry-switch"
          checked={draft.enabled}
          onCheckedChange={(enabled) => onChange({ enabled })}
          className="shrink-0"
          data-testid="dynamic-profile-failed-route-auto-retry-switch"
        />
      </div>
      <div className="grid gap-2 sm:grid-cols-[minmax(0,1fr)_8rem] sm:items-center sm:gap-4">
        <Label htmlFor="dynamic-profile-failed-route-auto-retry-max" className="text-sm">
          {t("agents:dynamicFailedRouteAutoRetryMax")}
        </Label>
        <Input
          id="dynamic-profile-failed-route-auto-retry-max"
          type="number"
          min={1}
          max={3}
          step={1}
          value={draft.max}
          disabled={!draft.enabled}
          aria-invalid={!maxValid}
          aria-describedby={
            maxValid ? undefined : "dynamic-profile-failed-route-auto-retry-max-error"
          }
          data-testid="dynamic-profile-failed-route-auto-retry-max"
          onChange={(event) => onChange({ max: event.target.value })}
        />
        {!maxValid && (
          <p
            id="dynamic-profile-failed-route-auto-retry-max-error"
            role="alert"
            className="text-sm text-destructive sm:col-start-2"
            data-testid="dynamic-profile-failed-route-auto-retry-max-error"
          >
            {t("agents:dynamicFailedRouteAutoRetryMaxRange")}
          </p>
        )}
      </div>
    </div>
  );
}
