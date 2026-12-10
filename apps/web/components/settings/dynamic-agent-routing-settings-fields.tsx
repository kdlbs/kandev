"use client";

import { useTranslation } from "react-i18next";
import { Input } from "@kandev/ui/input";
import { Label } from "@kandev/ui/label";
import { Switch } from "@kandev/ui/switch";
import type { DynamicRoutingSettingsDraft } from "@/components/settings/dynamic-agent-profile-routing-settings";

type Props = {
  settings: DynamicRoutingSettingsDraft;
  maxValid: boolean;
  onChange: (patch: Partial<DynamicRoutingSettingsDraft>) => void;
};

/**
 * Route recovery opt-ins of a dynamic profile. Mid-turn failover tries the
 * next candidate after a provider limit stops a turn; failed-route retry
 * retries a route left waiting once its providers recover. Both are off by
 * default and independent.
 */
export function DynamicRoutingSettingsFields({ settings, maxValid, onChange }: Props) {
  return (
    <div className="space-y-3">
      <DynamicMidTurnFailoverSetting
        enabled={settings.midTurnFailoverEnabled}
        onChange={(enabled) => onChange({ midTurnFailoverEnabled: enabled })}
      />
      <DynamicFailedRouteAutoRetrySetting
        settings={settings}
        maxValid={maxValid}
        onChange={onChange}
      />
    </div>
  );
}

function DynamicMidTurnFailoverSetting({
  enabled,
  onChange,
}: {
  enabled: boolean;
  onChange: (enabled: boolean) => void;
}) {
  const { t } = useTranslation();
  return (
    <div
      className="flex items-start justify-between gap-4 rounded-md border p-3"
      data-testid="dynamic-profile-midturn-failover"
    >
      <div className="min-w-0 space-y-1">
        <Label htmlFor="dynamic-profile-midturn-failover-switch" className="text-sm font-medium">
          {t("agents:dynamicMidTurnFailoverEnabled")}
        </Label>
        <p className="text-xs leading-relaxed text-muted-foreground">
          {t("agents:dynamicMidTurnFailoverDescription")}
        </p>
      </div>
      <Switch
        id="dynamic-profile-midturn-failover-switch"
        checked={enabled}
        onCheckedChange={onChange}
        className="shrink-0"
        data-testid="dynamic-profile-midturn-failover-switch"
      />
    </div>
  );
}

function DynamicFailedRouteAutoRetrySetting({ settings, maxValid, onChange }: Props) {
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
          checked={settings.failedRouteAutoRetryEnabled}
          onCheckedChange={(enabled) => onChange({ failedRouteAutoRetryEnabled: enabled })}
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
          value={settings.failedRouteAutoRetryMax}
          disabled={!settings.failedRouteAutoRetryEnabled}
          aria-invalid={!maxValid}
          aria-describedby={
            maxValid ? undefined : "dynamic-profile-failed-route-auto-retry-max-error"
          }
          data-testid="dynamic-profile-failed-route-auto-retry-max"
          onChange={(event) => onChange({ failedRouteAutoRetryMax: event.target.value })}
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
