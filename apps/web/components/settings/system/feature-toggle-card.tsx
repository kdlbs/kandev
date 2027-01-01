"use client";

import { useTranslation } from "react-i18next";
import type { ReactNode } from "react";
import { Badge } from "@kandev/ui/badge";
import { Button } from "@kandev/ui/button";
import { Switch } from "@kandev/ui/switch";
import { Tooltip, TooltipContent, TooltipTrigger } from "@kandev/ui/tooltip";
import { IconAlertTriangle, IconFlask, IconLock, IconRefresh } from "@tabler/icons-react";
import type { TFunction } from "i18next";
import type { RuntimeFlagState } from "@/lib/types/runtime-flags";
import { runtimeFlagRunningValue } from "./runtime-flag-groups";
import { SettingsDisclosureRow } from "@/components/settings/settings-disclosure-row";
import { settingsActionClassName } from "@/components/settings/settings-control";

type FeatureToggleCardProps = {
  flag: RuntimeFlagState;
  /** Last persisted server state used to derive the running value while editing. */
  persistedFlag?: RuntimeFlagState;
  isDirty?: boolean;
  saving: boolean;
  error?: ReactNode;
  onChange: (next: boolean) => void;
  onReset: () => void;
  action?: ReactNode;
  notice?: ReactNode;
};

export function FeatureToggleCard({
  flag,
  persistedFlag,
  isDirty = false,
  saving,
  error,
  onChange,
  onReset,
  action,
  notice,
}: FeatureToggleCardProps) {
  const { t } = useTranslation();
  const unavailable = flag.availability?.available === false;
  const disabled = saving || flag.env_locked || !flag.mutable || unavailable;
  const description = (
    <span className="block space-y-1">
      <span className="block text-xs text-muted-foreground">{flag.description}</span>
      {notice && (
        <span
          className="flex items-start gap-2 break-words text-xs leading-5 text-amber-700"
          data-testid="feature-toggle-dependency-notice"
        >
          <IconAlertTriangle className="mt-0.5 size-3.5 shrink-0" aria-hidden="true" />
          <span className="min-w-0">{notice}</span>
        </span>
      )}
    </span>
  );
  return (
    <SettingsDisclosureRow
      label={
        <span className="flex flex-wrap items-center gap-2">
          {flag.label}
          <FlagBadges flag={flag} />
        </span>
      }
      description={description}
      summary={<ClosedStatus flag={flag} error={error} />}
      isDirty={isDirty}
      hasError={Boolean(error)}
      testId={`feature-toggle-${flag.key}`}
      control={
        <FeatureToggleSwitch
          flag={flag}
          disabled={disabled}
          isDirty={isDirty}
          onChange={onChange}
        />
      }
    >
      <div className="space-y-3 pt-1">
        {flag.risk_description && (
          <p className="text-sm leading-6 text-muted-foreground">{flag.risk_description}</p>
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
            <IconRefresh className="mr-1 size-3.5" />
            {t("system:featureToggleUseDefault")}
          </Button>
          {action}
        </div>
      </div>
    </SettingsDisclosureRow>
  );
}

function ClosedStatus({ flag, error }: { flag: RuntimeFlagState; error?: ReactNode }) {
  const { t } = useTranslation();
  return (
    <>
      {flag.env_locked && (
        <span className="inline-flex items-center gap-1">
          <IconLock className="size-3.5 shrink-0" aria-hidden="true" />
          {t("system:featureToggleEnvControlled")}
        </span>
      )}
      {flag.requires_restart_to_apply && <span>{t("system:featureToggleRestartNeeded")}</span>}
      {error && <span className="text-destructive">{error}</span>}
    </>
  );
}

function FlagBadges({ flag }: { flag: RuntimeFlagState }) {
  const { t } = useTranslation();
  return (
    <>
      {flag.stability === "experimental" && (
        <Badge variant="secondary" className="gap-1">
          <IconFlask className="size-3" />
          {t("system:featureToggleExperimental")}
        </Badge>
      )}
      {flag.kind === "debug" && <Badge variant="outline">{t("system:featureToggleDebug")}</Badge>}
      {flag.availability?.available === false && (
        <Badge variant="outline" className="gap-1 text-muted-foreground">
          <IconAlertTriangle className="size-3" />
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
      aria-label={t("system:featureToggleSwitchLabel", { label: flag.label })}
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
      <IconAlertTriangle className="mt-0.5 size-4 shrink-0" aria-hidden="true" />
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
