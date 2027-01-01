"use client";

import type { ReactNode } from "react";
import { useTranslation } from "react-i18next";
import { IconLoader2 } from "@tabler/icons-react";
import { Button } from "@kandev/ui/button";
import { Input } from "@kandev/ui/input";
import { Select, SelectContent, SelectItem, SelectTrigger, SelectValue } from "@kandev/ui/select";
import { useSprites } from "@/hooks/domains/settings/use-sprites";
import type { SecretListItem } from "@/lib/types/http-secrets";
import { settingsActionClassName, settingsControlClassName } from "../settings-control";
import { SettingsGroup, SettingsRow } from "../settings-group";
import { SettingsSegmentedControl } from "../settings-segmented-control";
import { SettingsStatusDot } from "../settings-status-dot";
import { InlineSecretSelect } from "./inline-secret-select";
import { TestResultDisplay, useSpritesConnectionTest } from "./sprites-api-key-card";
import {
  SPRITE_KEEP_RUNNING,
  SPRITES_2,
  spriteResourcesEqual,
  type SpriteResources,
} from "./sprite-resources";
import {
  CPU_OPTIONS,
  DEFAULT_VALUE,
  DISK_OPTIONS,
  formatDuration,
  gigabytes,
  IDLE_MODES,
  IDLE_TIMEOUT_OPTIONS,
  MAX_SUSPENDABLE_MEMORY_GB,
  MEMORY_OPTIONS,
  SPRITES_1,
  SUSPEND,
  VERSIONS,
  virtualCpus,
} from "./sprite-resources-card";

/** Identity settings every profile has. Executor-specific rows are the children. */
export function ProfileIdentityGroup({
  name,
  baselineName,
  onNameChange,
  discoveryTargetId,
  children,
}: {
  name: string;
  baselineName: string;
  onNameChange: (name: string) => void;
  discoveryTargetId: string;
  children?: ReactNode;
}) {
  const { t } = useTranslation();
  const isDirty = name.trim() !== baselineName.trim();
  return (
    <SettingsGroup title={t("executors:profileGroup")} data-testid="profile-identity-group">
      <SettingsRow
        label={t("executors:name")}
        controlId="profile-name"
        discoveryTargetId={discoveryTargetId}
        controlWrapperClassName="md:w-80"
        control={
          <Input
            id="profile-name"
            value={name}
            onChange={(event) => onNameChange(event.target.value)}
            data-settings-dirty={isDirty}
            className={settingsControlClassName("w-full")}
          />
        }
      />
      {children}
    </SettingsGroup>
  );
}

export function SpritesTokenRow({
  secretId,
  baselineSecretId,
  onSecretIdChange,
  secrets,
  discoveryTargetId,
}: {
  secretId: string | null;
  baselineSecretId: string | null;
  onSecretIdChange: (id: string | null) => void;
  secrets: SecretListItem[];
  discoveryTargetId: string;
}) {
  const { t } = useTranslation();
  const { testing, testResult, handleTest } = useSpritesConnectionTest(secretId);
  return (
    <div data-testid="sprites-api-key-card">
      <SettingsRow
        label={t("executors:spritesApiToken")}
        description={
          secretId ? (
            t("executors:spritesApiTokenDescription")
          ) : (
            <span className="text-destructive">{t("executors:spritesApiKeyIsRequired")}</span>
          )
        }
        discoveryTargetId={discoveryTargetId}
        controlWrapperClassName="md:w-80"
        control={
          <div className="flex w-full min-w-0 items-start gap-2">
            <div className="min-w-0 flex-1">
              <InlineSecretSelect
                secretId={secretId}
                onSecretIdChange={onSecretIdChange}
                secrets={secrets}
                ariaLabel={t("executors:spritesApiToken")}
                triggerId="profile-sprites-api-key"
                isDirty={secretId !== baselineSecretId}
              />
            </div>
            <Button
              type="button"
              variant="outline"
              onClick={() => void handleTest()}
              disabled={testing || !secretId}
              aria-label={t("executors:testConnection")}
              data-testid="sprites-test-connection"
              className={settingsActionClassName("shrink-0 cursor-pointer")}
            >
              {testing && <IconLoader2 className="size-3.5 animate-spin" aria-hidden="true" />}
              {t("executors:test")}
            </Button>
          </div>
        }
      />
      {testResult && (
        <div className="pb-3">
          <TestResultDisplay result={testResult} />
        </div>
      )}
    </div>
  );
}

/** Whether the saved token reaches Sprites.dev, shown under the profile name. */
export function SpritesConnectionStatus({ secretId }: { secretId: string | null }) {
  const { t } = useTranslation();
  const { status, loadFailed } = useSprites(secretId ?? undefined);
  if (!secretId) {
    return (
      <SettingsStatusDot tone="attention">
        {t("executors:spritesApiKeyIsRequired")}
      </SettingsStatusDot>
    );
  }
  if (status?.connected) {
    return (
      <SettingsStatusDot tone="success">
        {t("executors:spritesConnectedStatus", { count: status.instance_count ?? 0 })}
      </SettingsStatusDot>
    );
  }
  if (status?.token_configured || loadFailed) {
    return (
      <SettingsStatusDot tone="attention">
        {t("executors:tokenConfiguredButUnableToConnect")}
      </SettingsStatusDot>
    );
  }
  return <SettingsStatusDot tone="muted">{t("executors:verifyingConnection")}</SettingsStatusDot>;
}

export function SpritesSandboxGroup({
  value,
  baseline,
  onChange,
}: {
  value: SpriteResources;
  baseline: SpriteResources;
  onChange: (value: SpriteResources) => void;
}) {
  const { t } = useTranslation();
  const update = (patch: Partial<SpriteResources>) => onChange({ ...value, ...patch });
  const version = value.version === SPRITES_2 ? SPRITES_2 : SPRITES_1;
  const option = VERSIONS.find((item) => item.value === version);
  return (
    <SettingsGroup
      title={t("executors:sandboxGroup")}
      description={t("executors:sandboxGroupDescription")}
      isDirty={!spriteResourcesEqual(value, baseline)}
      data-testid="sprite-resources-card"
    >
      <SettingsRow
        label={t("executors:spriteVersion")}
        description={option && t(option.descriptionKey)}
        control={
          <SettingsSegmentedControl
            ariaLabel={t("executors:spriteVersion")}
            value={version}
            onChange={(next) => update({ version: next })}
            options={VERSIONS.map((item) => ({ value: item.value, label: t(item.labelKey) }))}
          />
        }
      />
      {version === SPRITES_2 && <SizeRow value={value} update={update} />}
      {version === SPRITES_2 && <IdleRow value={value} update={update} />}
    </SettingsGroup>
  );
}

type ResourceRowProps = {
  value: SpriteResources;
  update: (patch: Partial<SpriteResources>) => void;
};

function SizeRow({ value, update }: ResourceRowProps) {
  const { t } = useTranslation();
  return (
    <SettingsRow
      label={t("executors:spriteSize")}
      description={t("executors:spriteSizeDescription")}
      controlWrapperClassName="md:max-w-none"
      control={
        <div className="flex min-w-0 flex-wrap gap-2 md:flex-nowrap">
          <ResourceSelect
            label={t("executors:spriteCpu")}
            defaultLabel={t("executors:spriteDefaultCpu")}
            value={value.cpus}
            options={CPU_OPTIONS}
            format={virtualCpus}
            onChange={(cpus) => update({ cpus })}
          />
          <ResourceSelect
            label={t("executors:spriteMemory")}
            defaultLabel={t("executors:spriteDefaultMemory")}
            value={value.memoryGb}
            options={MEMORY_OPTIONS}
            format={gigabytes}
            onChange={(memoryGb) => update({ memoryGb })}
          />
          <ResourceSelect
            label={t("executors:spriteDisk")}
            defaultLabel={t("executors:spriteDefaultDisk")}
            value={value.diskGb}
            options={DISK_OPTIONS}
            format={gigabytes}
            onChange={(diskGb) => update({ diskGb })}
          />
        </div>
      }
    />
  );
}

function IdleRow({ value, update }: ResourceRowProps) {
  const { t, i18n } = useTranslation();
  const mode = value.autoIdle || DEFAULT_VALUE;
  const cannotSuspend =
    Number(value.memoryGb) > MAX_SUSPENDABLE_MEMORY_GB && value.autoIdle === SUSPEND;
  const selected = IDLE_MODES.find((item) => item.value === mode);
  return (
    <SettingsRow
      label={t("executors:spriteWhenIdle")}
      description={
        <>
          {selected && t(selected.descriptionKey)}
          {cannotSuspend && (
            <span role="status" className="block text-warning">
              {t("executors:spriteCannotSuspend")}
            </span>
          )}
        </>
      }
      controlWrapperClassName="md:max-w-none"
      control={
        <div className="flex min-w-0 flex-wrap items-center gap-2 md:flex-nowrap">
          <Select
            value={mode}
            onValueChange={(next) => update({ autoIdle: next === DEFAULT_VALUE ? "" : next })}
          >
            <SelectTrigger
              aria-label={t("executors:spriteWhenIdle")}
              className={settingsControlClassName("w-auto cursor-pointer")}
            >
              <SelectValue />
            </SelectTrigger>
            <SelectContent>
              {IDLE_MODES.map((item) => (
                <SelectItem key={item.value} value={item.value}>
                  {t(item.labelKey)}
                </SelectItem>
              ))}
            </SelectContent>
          </Select>
          {value.autoIdle !== SPRITE_KEEP_RUNNING && (
            <>
              <span aria-hidden="true" className="text-xs text-muted-foreground">
                {t("executors:spriteIdleAfterJoin")}
              </span>
              <ResourceSelect
                label={t("executors:spriteIdleAfter")}
                defaultLabel={t("executors:spriteDefaultTime")}
                value={value.idleTimeoutMs}
                options={IDLE_TIMEOUT_OPTIONS}
                format={(timeout) => formatDuration(timeout, i18n.language)}
                onChange={(idleTimeoutMs) => update({ idleTimeoutMs })}
              />
            </>
          )}
        </div>
      }
    />
  );
}

function ResourceSelect({
  label,
  defaultLabel,
  value,
  options,
  format,
  onChange,
}: {
  label: string;
  defaultLabel: string;
  value: string;
  options: string[];
  format: (value: string) => string;
  onChange: (value: string) => void;
}) {
  // A value saved through the API can fall outside the offered sizes.
  const choices = value && !options.includes(value) ? [value, ...options] : options;
  return (
    <Select
      value={value || DEFAULT_VALUE}
      onValueChange={(next) => onChange(next === DEFAULT_VALUE ? "" : next)}
    >
      <SelectTrigger
        aria-label={label}
        className={settingsControlClassName("w-auto cursor-pointer")}
      >
        <SelectValue />
      </SelectTrigger>
      <SelectContent>
        <SelectItem value={DEFAULT_VALUE}>{defaultLabel}</SelectItem>
        {choices.map((choice) => (
          <SelectItem key={choice} value={choice}>
            {format(choice)}
          </SelectItem>
        ))}
      </SelectContent>
    </Select>
  );
}
