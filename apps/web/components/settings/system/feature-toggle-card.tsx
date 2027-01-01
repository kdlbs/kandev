"use client";

import { useTranslation } from "react-i18next";
import type { ReactNode } from "react";
import { Badge } from "@kandev/ui/badge";
import { Button } from "@kandev/ui/button";
import { CardContent, CardHeader, CardTitle } from "@kandev/ui/card";
import { Switch } from "@kandev/ui/switch";
import { Tooltip, TooltipContent, TooltipTrigger } from "@kandev/ui/tooltip";
import { IconAlertTriangle, IconFlask, IconLock, IconRefresh } from "@tabler/icons-react";
import type { TFunction } from "i18next";
import type { RuntimeFlagState } from "@/lib/types/runtime-flags";
import { runtimeFlagRunningValue } from "./runtime-flag-groups";
import { SettingsCard } from "@/components/settings/settings-card";
import { settingsActionClassName } from "@/components/settings/settings-control";

type FeatureToggleCardProps = {
  flag: RuntimeFlagState;
  /** Last persisted server state used to derive the running value while editing. */
  persistedFlag?: RuntimeFlagState;
  isDirty?: boolean;
  saving: boolean;
  onChange: (next: boolean) => void;
  onReset: () => void;
  action?: ReactNode;
  notice?: ReactNode;
};

export function FeatureToggleCard({
  flag: definition,
  persistedFlag,
  isDirty = false,
  saving,
  onChange,
  onReset,
  action,
  notice,
}: FeatureToggleCardProps) {
  const { t } = useTranslation();
  const flag = definition;
  const unavailable = flag.availability?.available === false;
  const disabled = saving || flag.env_locked || !flag.mutable || unavailable;
  return (
    <SettingsCard isDirty={isDirty} data-testid={`feature-toggle-${flag.key}`}>
      <CardHeader className="gap-3 sm:flex-row sm:items-start sm:justify-between">
        <div className="min-w-0 space-y-2">
          <CardTitle className="flex flex-wrap items-center gap-2 text-base">
            {flagLabel(flag, t)}
            <FlagBadges flag={flag} />
          </CardTitle>
          <p className="text-sm text-muted-foreground">{flagDescription(flag, t)}</p>
        </div>
        <FeatureToggleSwitch
          flag={flag}
          disabled={disabled}
          isDirty={isDirty}
          onChange={onChange}
        />
      </CardHeader>
      <CardContent className="space-y-3">
        {notice && (
          <p
            className="flex items-start gap-2 break-words text-sm leading-6 text-amber-700"
            data-testid="feature-toggle-dependency-notice"
          >
            <IconAlertTriangle className="mt-0.5 h-4 w-4 shrink-0" />
            <span className="min-w-0">{notice}</span>
          </p>
        )}
        {flag.risk_description && (
          <p className="text-sm leading-6 text-muted-foreground">{flagRiskDescription(flag, t)}</p>
        )}
        {unavailable && <UnavailableNotice flag={flag} />}
        <FlagValues flag={flag} persistedFlag={persistedFlag} />
        <FlagMetadata flag={flag} />
        <div className="flex flex-col gap-2 sm:flex-row sm:items-center">
          <Button
            variant="outline"
            disabled={saving || flag.env_locked || !flag.mutable || flag.override_value == null}
            onClick={onReset}
            className={settingsActionClassName("disabled:cursor-not-allowed")}
          >
            <IconRefresh className="mr-1 h-3.5 w-3.5" />
            {t("system:featureToggleUseDefault")}
          </Button>
          {action}
          {flag.env_locked && (
            <span className="inline-flex items-center gap-1 text-xs text-muted-foreground">
              <IconLock className="h-3.5 w-3.5" />
              {t("system:featureToggleEnvControlled")}
            </span>
          )}
        </div>
      </CardContent>
    </SettingsCard>
  );
}

function FlagBadges({ flag }: { flag: RuntimeFlagState }) {
  const { t } = useTranslation();
  return (
    <>
      {flag.stability === "experimental" && (
        <Badge variant="secondary" className="gap-1">
          <IconFlask className="h-3 w-3" />
          {t("system:featureToggleExperimental")}
        </Badge>
      )}
      {flag.kind === "debug" && <Badge variant="outline">{t("system:featureToggleDebug")}</Badge>}
      {flag.availability?.available === false && (
        <Badge variant="outline" className="gap-1 text-muted-foreground">
          <IconAlertTriangle className="h-3 w-3" />
          {t("system:featureToggleUnavailable")}
        </Badge>
      )}
    </>
  );
}

function FeatureToggleSwitch({
  flag,
  disabled,
  isDirty,
  onChange,
}: {
  flag: RuntimeFlagState;
  disabled: boolean;
  isDirty: boolean;
  onChange: (next: boolean) => void;
}) {
  const { t } = useTranslation();
  const unavailable = flag.availability?.available === false;
  const switchEl = (
    <Switch
      checked={flag.effective_value}
      data-settings-dirty={isDirty}
      disabled={disabled}
      onCheckedChange={onChange}
      aria-label={t("system:featureToggleSwitchLabel", { label: flagLabel(flag, t) })}
      className="cursor-pointer disabled:cursor-not-allowed"
    />
  );
  if (!unavailable) return switchEl;
  return (
    <Tooltip>
      <TooltipTrigger asChild>
        <span tabIndex={0} className="inline-flex">
          {switchEl}
        </span>
      </TooltipTrigger>
      <TooltipContent side="left" className="max-w-xs text-xs leading-relaxed">
        {unavailableReasonMessage(flag.availability?.reason_code, t)}
      </TooltipContent>
    </Tooltip>
  );
}

function UnavailableNotice({ flag }: { flag: RuntimeFlagState }) {
  const { t } = useTranslation();
  return (
    <p className="flex items-start gap-2 text-sm leading-6 text-amber-700">
      <IconAlertTriangle className="mt-0.5 h-4 w-4 shrink-0" />
      {unavailableReasonMessage(flag.availability?.reason_code, t)}
    </p>
  );
}

/** reason_code is a stable identifier the backend defines; unknown/future
    codes fall back to a generic unavailable message rather than showing
    nothing or a raw code to the user. */
function unavailableReasonMessage(reasonCode: string | undefined, t: TFunction): string {
  if (reasonCode === "platform_unsupported") {
    return t("system:featureToggleUnavailablePlatform");
  }
  return t("system:featureToggleUnavailableGeneric");
}

function FlagValues({
  flag,
  persistedFlag,
}: {
  flag: RuntimeFlagState;
  persistedFlag?: RuntimeFlagState;
}) {
  const { t } = useTranslation();
  const valueLabel = (enabled: boolean) =>
    t(enabled ? "system:featureToggleValueOn" : "system:featureToggleValueOff");
  return (
    <p className="flex flex-wrap gap-x-3 gap-y-1 text-sm text-muted-foreground">
      <span data-testid="feature-toggle-running">
        {t("system:featureToggleRunning", {
          value: valueLabel(runtimeFlagRunningValue(flag, persistedFlag)),
        })}
      </span>
      <span data-testid="feature-toggle-requested">
        {t("system:featureToggleRequested", {
          value: valueLabel(flag.effective_value),
        })}
      </span>
    </p>
  );
}

function FlagMetadata({ flag }: { flag: RuntimeFlagState }) {
  const { t } = useTranslation();
  return (
    <div className="flex flex-col gap-2 text-xs text-muted-foreground sm:flex-row sm:flex-wrap sm:items-center">
      <span>{t("system:featureToggleSource", { source: sourceLabel(flag, t) })}</span>
      {/* `env_var` is the process environment variable name — an identifier. */}
      <span>{t("system:featureToggleEnv", { envVar: flag.env_var })}</span>
      {flag.restart_required && <span>{t("system:featureToggleRequiresRestart")}</span>}
      {flag.requires_restart_to_apply && (
        <span className="font-medium text-amber-700">
          {t("system:featureTogglePendingRestart")}
        </span>
      )}
    </div>
  );
}

/** `source` is a wire enum; only its label is copy. */
function sourceLabel(flag: RuntimeFlagState, t: TFunction): string {
  if (flag.source === "env") return t("system:featureToggleSourceEnv");
  if (flag.source === "override") return t("system:featureToggleSourceOverride");
  return t("system:featureToggleSourceDefault");
}

/** The flag's label/description/risk text is authored in Go (registry.go) as
    English source copy. The catalog is a translation layer keyed by flag key;
    `defaultValue` keeps the backend string for any locale without an entry, so
    an untranslated or future flag still renders its English text. */
function flagLabel(flag: RuntimeFlagState, t: TFunction): string {
  return t(`system:featureToggleFlag.${flag.key}.label`, { defaultValue: flag.label });
}

function flagDescription(flag: RuntimeFlagState, t: TFunction): string {
  return t(`system:featureToggleFlag.${flag.key}.description`, { defaultValue: flag.description });
}

function flagRiskDescription(flag: RuntimeFlagState, t: TFunction): string {
  return t(`system:featureToggleFlag.${flag.key}.riskDescription`, {
    defaultValue: flag.risk_description,
  });
}
