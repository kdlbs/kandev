"use client";

import { useId } from "react";
import { useTranslation } from "react-i18next";
import { IconAlertTriangle } from "@tabler/icons-react";
import { Switch } from "@kandev/ui/switch";
import {
  PERMISSION_APPLY_AGENTCTL_AUTO_APPROVE,
  PERMISSION_KEYS,
  readPermissionValue,
} from "@/lib/agent-permissions";
import {
  SettingsFieldDescription,
  SettingsFieldLabel,
} from "@/components/settings/settings-typography";
import type { PermissionSetting, PassthroughConfig } from "@/lib/types/http";
import type { ProfileFormData } from "@/components/settings/profile-form-fields";

export type PermissionToggleProps = {
  agentName?: string;
  profile: ProfileFormData;
  baselineProfile?: ProfileFormData;
  onChange: (patch: Partial<ProfileFormData>) => void;
  permissionSettings: Record<string, PermissionSetting>;
  passthroughConfig: PassthroughConfig | null;
  variant: "default" | "compact";
  lockPassthrough?: boolean;
  /** The profile page places terminal mode with its other launch options. */
  hidePassthrough?: boolean;
};

function permissionToggleWrapperClass(isDanger: boolean, compact: boolean): string {
  if (isDanger && compact) {
    return "flex items-center justify-between gap-3 rounded-md border border-destructive/40 bg-destructive/5 p-3";
  }
  if (compact) {
    return "flex items-center justify-between gap-2";
  }
  return "flex items-center justify-between gap-3 py-3";
}

function PermissionToggleRow({
  settingKey,
  setting,
  checked,
  onCheckedChange,
  compact,
  isDirty,
}: {
  settingKey: string;
  setting: PermissionSetting;
  checked: boolean;
  onCheckedChange: (checked: boolean) => void;
  compact: boolean;
  isDirty: boolean;
}) {
  const { t } = useTranslation();
  const isDanger = setting.apply_method === PERMISSION_APPLY_AGENTCTL_AUTO_APPROVE;
  const switchSize = compact ? ("sm" as const) : ("default" as const);
  const labelCls = compact ? "text-xs" : undefined;
  const wrapperCls = permissionToggleWrapperClass(isDanger, compact);
  const instanceId = useId();
  const switchId = `${instanceId}-permission-toggle-${settingKey}`;

  return (
    <div
      key={settingKey}
      className={wrapperCls}
      data-settings-dirty={isDirty}
      data-settings-dirty-level="container"
      data-testid={isDanger ? "permission-auto-approve-danger" : `permission-toggle-${settingKey}`}
    >
      <div className={`flex-1 min-w-0 ${compact && !isDanger ? "space-y-0.5" : "space-y-1"}`}>
        <div className="flex flex-wrap items-center gap-1.5">
          <SettingsFieldLabel
            htmlFor={switchId}
            className={`flex items-center gap-1.5 ${labelCls ?? ""}`}
          >
            {isDanger && (
              <IconAlertTriangle
                aria-hidden="true"
                className={
                  compact
                    ? "size-4 shrink-0 text-destructive"
                    : "size-4 shrink-0 text-amber-700 dark:text-amber-300"
                }
              />
            )}
            {setting.label}
          </SettingsFieldLabel>
          {isDanger && checked && !compact && (
            <span className="rounded bg-amber-500/10 px-1.5 py-0.5 text-xs font-medium text-amber-800 dark:text-amber-300">
              {t("agents:highRisk")}
            </span>
          )}
        </div>
        <SettingsFieldDescription id={`${switchId}-description`}>
          {setting.description}
        </SettingsFieldDescription>
      </div>
      <Switch
        id={switchId}
        aria-describedby={`${switchId}-description`}
        size={switchSize}
        checked={checked}
        onCheckedChange={onCheckedChange}
      />
    </div>
  );
}

function usePassthroughCopy(
  agentName: string | undefined,
  passthroughConfig: PassthroughConfig | null,
) {
  const { t } = useTranslation();
  if (agentName === "minimax-acp") {
    return {
      label: t("agents:minimaxPassthroughLabel"),
      description: t("agents:minimaxPassthroughDescription"),
    };
  }
  return { label: passthroughConfig?.label, description: passthroughConfig?.description };
}

export function PassthroughToggle({
  agentName,
  profile,
  onChange,
  passthroughConfig,
  lockPassthrough,
}: Pick<
  PermissionToggleProps,
  "agentName" | "profile" | "onChange" | "passthroughConfig" | "lockPassthrough"
>) {
  const { label, description } = usePassthroughCopy(agentName, passthroughConfig);
  if (!passthroughConfig?.supported) return null;
  return (
    <div
      className="flex items-center justify-between gap-3 py-3"
      data-testid="cli-passthrough-toggle"
    >
      <div className="space-y-1">
        <SettingsFieldLabel>{label}</SettingsFieldLabel>
        <SettingsFieldDescription>{description}</SettingsFieldDescription>
      </div>
      <Switch
        size="default"
        aria-label={label}
        checked={profile.cli_passthrough}
        disabled={lockPassthrough}
        onCheckedChange={(checked) => onChange({ cli_passthrough: checked })}
      />
    </div>
  );
}

export function PermissionToggles({
  agentName,
  profile,
  onChange,
  permissionSettings,
  passthroughConfig,
  variant,
  lockPassthrough,
  baselineProfile,
  hidePassthrough,
}: PermissionToggleProps) {
  const { label: passthroughLabel, description: passthroughDescription } = usePassthroughCopy(
    agentName,
    passthroughConfig,
  );
  const isCompact = variant === "compact";
  if (isCompact) {
    return (
      <>
        {PERMISSION_KEYS.map((key) => {
          const setting = permissionSettings[key];
          if (!setting?.supported) return null;
          if (setting.apply_method === "cli_flag") return null;
          const checked = readPermissionValue(profile, key, permissionSettings);
          return (
            <PermissionToggleRow
              key={key}
              settingKey={key}
              setting={setting}
              checked={checked}
              onCheckedChange={(checked) => onChange({ [key]: checked })}
              compact
              isDirty={
                Boolean(baselineProfile) &&
                checked !== readPermissionValue(baselineProfile!, key, permissionSettings)
              }
            />
          );
        })}
        {passthroughConfig?.supported && (
          <div className="flex items-center justify-between gap-2">
            <div className="space-y-0.5">
              <SettingsFieldLabel className="text-xs">{passthroughLabel}</SettingsFieldLabel>
              <SettingsFieldDescription>{passthroughDescription}</SettingsFieldDescription>
            </div>
            <Switch
              size="sm"
              checked={profile.cli_passthrough}
              disabled={lockPassthrough}
              onCheckedChange={(checked) => onChange({ cli_passthrough: checked })}
            />
          </div>
        )}
      </>
    );
  }
  return (
    <>
      {PERMISSION_KEYS.map((key) => {
        const setting = permissionSettings[key];
        if (!setting?.supported) return null;
        if (setting.apply_method === "cli_flag") return null;
        const checked = readPermissionValue(profile, key, permissionSettings);
        return (
          <PermissionToggleRow
            key={key}
            settingKey={key}
            setting={setting}
            checked={checked}
            onCheckedChange={(checked) => onChange({ [key]: checked })}
            compact={false}
            isDirty={
              Boolean(baselineProfile) &&
              checked !== readPermissionValue(baselineProfile!, key, permissionSettings)
            }
          />
        );
      })}

      {!hidePassthrough && (
        <PassthroughToggle
          agentName={agentName}
          profile={profile}
          onChange={onChange}
          passthroughConfig={passthroughConfig}
          lockPassthrough={lockPassthrough}
        />
      )}
    </>
  );
}
