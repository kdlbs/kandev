"use client";

import { useState } from "react";
import type { TFunction } from "i18next";
import { Trans, useTranslation } from "react-i18next";
import { Alert, AlertDescription } from "@kandev/ui/alert";
import { Badge } from "@kandev/ui/badge";
import { Button } from "@kandev/ui/button";
import { CardContent, CardHeader, CardTitle } from "@kandev/ui/card";
import { Slider } from "@kandev/ui/slider";
import { Spinner } from "@kandev/ui/spinner";
import { Switch } from "@kandev/ui/switch";
import { IconAlertCircle, IconAlertTriangle, IconCopy } from "@tabler/icons-react";
import { SettingsCard } from "@/components/settings/settings-card";
import { settingsActionClassName } from "@/components/settings/settings-control";
import { SettingsRow } from "../settings-group";
import { SettingsInfo } from "../settings-info";
import { copyToClipboard } from "@/lib/utils/copy-to-clipboard";
import type {
  TaskMemoryReason,
  TaskMemorySettingsResponse,
  TaskMemoryState as ServerTaskMemoryState,
} from "@/lib/types/system-task-memory";
import { taskMemoryGigabytesLabel, useTaskMemorySettings } from "./use-task-memory-settings";

type TaskMemorySettingsState = ReturnType<typeof useTaskMemorySettings>;

const BADGE_TONE: Partial<Record<ServerTaskMemoryState, string>> = {
  active: "border-success/40 bg-success/10 text-success",
  paused: "border-warning/40 bg-warning/10 text-warning",
  restart_required: "border-warning/40 bg-warning/10 text-warning",
  unavailable: "border-warning/40 bg-warning/10 text-warning",
};

function TaskMemoryLoadError({
  onRetry,
  withinGroup = false,
}: {
  onRetry: () => void;
  withinGroup?: boolean;
}) {
  const { t } = useTranslation();
  const content = (
    <div className="space-y-3 py-6">
      <Alert variant="destructive">
        <IconAlertCircle className="size-4" />
        <AlertDescription>{t("system:taskMemoryLoadFailed")}</AlertDescription>
      </Alert>
      <Button
        variant="outline"
        className={settingsActionClassName("cursor-pointer")}
        onClick={onRetry}
      >
        {t("system:taskMemoryRetry")}
      </Button>
    </div>
  );
  if (withinGroup) return <div data-testid="task-memory-settings">{content}</div>;
  return (
    <SettingsCard data-testid="task-memory-settings">
      <CardContent>{content}</CardContent>
    </SettingsCard>
  );
}

function TaskMemoryLoadingState({ withinGroup }: { withinGroup: boolean }) {
  const { t } = useTranslation();
  const content = (
    <div className="flex items-center gap-2 py-6 text-sm text-muted-foreground">
      <Spinner className="size-4" />
      {t("system:taskMemoryLoading")}
    </div>
  );
  if (withinGroup) return <div data-testid="task-memory-settings">{content}</div>;
  return (
    <SettingsCard data-testid="task-memory-settings">
      <CardContent>{content}</CardContent>
    </SettingsCard>
  );
}

const REMOTE_INFO_KEYS = [
  "system:taskMemoryInfoRemoteSsh",
  "system:taskMemoryInfoRemoteContainers",
  "system:taskMemoryInfoRemoteWindows",
  "system:taskMemoryInfoRemoteChanges",
] as const;

function TaskMemoryInfoContent() {
  const { t } = useTranslation();
  return (
    <div className="space-y-4">
      <section className="space-y-2">
        <h5 className="font-semibold">{t("system:taskMemoryInfoLocalTitle")}</h5>
        <p>{t("system:taskMemoryInfoLocalShare")}</p>
        <p>{t("system:taskMemoryInfoLocalLimit")}</p>
        <p>{t("system:taskMemoryInfoLocalPause")}</p>
      </section>
      <section className="space-y-2">
        <h5 className="font-semibold">{t("system:taskMemoryInfoRemoteTitle")}</h5>
        <p>{t("system:taskMemoryInfoRemoteSwitch")}</p>
        {REMOTE_INFO_KEYS.map((key) => (
          <p key={key}>
            <Trans i18nKey={key} components={{ strong: <strong className="font-semibold" /> }} />
          </p>
        ))}
      </section>
    </div>
  );
}

function TaskMemoryLocalSwitch({ state }: { state: TaskMemorySettingsState }) {
  const { t } = useTranslation();
  const label = t("system:taskMemoryLocalLabel");
  const description = t(
    state.unsupportedPlatform
      ? "system:taskMemoryUnsupportedDescription"
      : "system:taskMemoryLocalDescription",
  );
  const info = (
    <>
      <SettingsInfo label={label} testId="task-memory-info">
        <TaskMemoryInfoContent />
      </SettingsInfo>
      {state.unsupportedPlatform && (
        <Badge variant="secondary" data-testid="task-memory-linux-only">
          {t("system:taskMemoryLinuxOnly")}
        </Badge>
      )}
    </>
  );
  return (
    <SettingsRow
      data-testid="task-memory-local-row"
      className="max-md:flex-row max-md:items-center max-md:justify-between"
      label={label}
      description={description}
      controlId="task-memory-local-enabled"
      touchTarget="switch"
      controlWrapperTestId="task-memory-local-enabled-touch-target"
      controlWrapperClassName="max-md:w-auto"
      info={info}
      control={
        <Switch
          id="task-memory-local-enabled"
          data-testid="task-memory-local-enabled"
          checked={state.localEnabled}
          disabled={!state.isAdmin || state.unsupportedPlatform}
          onCheckedChange={state.setLocalEnabled}
          aria-label={label}
          className="cursor-pointer disabled:cursor-not-allowed"
        />
      }
    />
  );
}

function TaskMemoryRemoteSwitch({ state }: { state: TaskMemorySettingsState }) {
  const { t } = useTranslation();
  const label = t("system:taskMemoryRemoteLabel");
  return (
    <SettingsRow
      data-testid="task-memory-remote-row"
      className="border-t border-border/70 pt-5 first:pt-5 max-md:flex-row max-md:items-center max-md:justify-between"
      label={label}
      description={t("system:taskMemoryRemoteDescription")}
      controlId="task-memory-remote-enabled"
      touchTarget="switch"
      controlWrapperTestId="task-memory-remote-enabled-touch-target"
      controlWrapperClassName="max-md:w-auto"
      control={
        <Switch
          id="task-memory-remote-enabled"
          data-testid="task-memory-remote-enabled"
          checked={state.remoteDraft}
          disabled={!state.isAdmin}
          onCheckedChange={state.setRemoteDraft}
          aria-label={label}
          className="cursor-pointer disabled:cursor-not-allowed"
        />
      }
    />
  );
}

function TaskMemorySliderSection({ state }: { state: TaskMemorySettingsState }) {
  const { t } = useTranslation();
  const draftBytes = state.draftBytes ?? 0;
  const keptFreeBytes = state.keptFreeBytes ?? 0;
  return (
    <div className="min-w-0 space-y-2" data-testid="task-memory-slider-section">
      <Slider
        data-testid="task-memory-slider"
        aria-label={t("system:taskMemorySliderLabel")}
        aria-valuetext={taskMemoryGigabytesLabel(t, draftBytes)}
        min={1}
        max={Math.max(1, state.maxCustomGiB)}
        step={1}
        value={[state.sliderValue]}
        disabled={!state.isAdmin || state.maxCustomGiB < 1}
        onValueChange={([value]) => {
          if (value !== undefined) state.selectCustomSize(value);
        }}
        className="min-h-6 cursor-pointer max-md:min-h-11 pointer-coarse:min-h-11"
      />
      <div className="flex min-w-0 flex-wrap items-center justify-between gap-x-4 gap-y-1 text-xs text-muted-foreground">
        <span className="font-medium text-foreground" data-testid="task-memory-for-tasks">
          {t("system:taskMemoryForTasks", {
            size: taskMemoryGigabytesLabel(t, draftBytes),
          })}
        </span>
        <span data-testid="task-memory-kept-free">
          {t("system:taskMemoryKeptFree", {
            size: taskMemoryGigabytesLabel(t, keptFreeBytes),
          })}
        </span>
      </div>
    </div>
  );
}

function stateLabel(
  t: TFunction,
  snapshot: TaskMemorySettingsResponse,
  draftBytes: number | null,
): string {
  if (snapshot.state === "active") {
    const activeBytes = snapshot.effective_bytes;
    if (draftBytes !== null && activeBytes !== null && draftBytes !== activeBytes) {
      return t("system:taskMemoryActiveAt", {
        size: taskMemoryGigabytesLabel(t, activeBytes),
      });
    }
    return t("system:taskMemoryStateActive");
  }
  if (snapshot.state === "paused") return t("system:taskMemoryStatePaused");
  if (snapshot.state === "restart_required") return t("system:taskMemoryStateRestart");
  if (snapshot.state === "inherited") return t("system:taskMemoryStateInherited");
  return t("system:taskMemoryStateUnavailable");
}

function unavailableReasonKey(reason: TaskMemoryReason): string {
  if (reason === "cgroup_v2_missing") return "system:taskMemoryReasonCgroupV2";
  if (reason === "user_manager_missing") return "system:taskMemoryReasonUserManager";
  if (reason === "setup_failed") return "system:taskMemoryReasonSetupFailed";
  return "system:taskMemoryReasonUnavailable";
}

function statusDescriptionKey(state: ServerTaskMemoryState): string | undefined {
  if (state === "paused") return "system:taskMemoryPausedDescription";
  if (state === "restart_required") return "system:taskMemoryRestartDescription";
  if (state === "inherited") return "system:taskMemoryInheritedDescription";
  return undefined;
}

function TaskMemoryEnableCommand({ command }: { command: string }) {
  const { t } = useTranslation();
  const [copied, setCopied] = useState<boolean | null>(null);
  return (
    <div className="flex min-w-0 flex-col gap-2 md:flex-row md:flex-wrap md:items-center">
      <code
        data-testid="task-memory-enable-command"
        className="block w-full break-all rounded-md border border-border/70 bg-muted/40 px-2 py-1.5 font-mono text-xs whitespace-pre-wrap md:w-auto"
      >
        {command}
      </code>
      <Button
        type="button"
        variant="outline"
        data-testid="task-memory-copy-command"
        className={settingsActionClassName("w-full cursor-pointer md:w-auto")}
        onClick={() => {
          void copyToClipboard(command).then(setCopied);
        }}
      >
        <IconCopy className="size-3.5" aria-hidden="true" />
        {t("system:taskMemoryCopyCommand")}
      </Button>
      {copied !== null && (
        <span role="status" className="text-xs text-muted-foreground">
          {t(copied ? "system:taskMemoryCopied" : "system:taskMemoryCopyFailed")}
        </span>
      )}
    </div>
  );
}

function TaskMemoryStatusDetails({ state }: { state: TaskMemorySettingsState }) {
  const { t } = useTranslation();
  const snapshot = state.snapshot;
  if (!snapshot) return null;
  if (snapshot.state === "unavailable") {
    if (snapshot.reason === "linger_disabled" && snapshot.enable_command) {
      return (
        <div className="min-w-0 space-y-1.5">
          <p className="text-xs text-muted-foreground" data-testid="task-memory-state-description">
            {t("system:taskMemoryLingerDescription")}
          </p>
          <TaskMemoryEnableCommand command={snapshot.enable_command} />
        </div>
      );
    }
    return (
      <p className="text-xs text-muted-foreground" data-testid="task-memory-state-description">
        {t(unavailableReasonKey(snapshot.reason))}
      </p>
    );
  }
  const descriptionKey = statusDescriptionKey(snapshot.state);
  if (!descriptionKey) return null;
  return (
    <p className="text-xs text-muted-foreground" data-testid="task-memory-state-description">
      {t(descriptionKey)}
    </p>
  );
}

function TaskMemoryStatusAction({ state }: { state: TaskMemorySettingsState }) {
  const { t } = useTranslation();
  const snapshot = state.snapshot;
  if (!snapshot) return null;
  const disabled = !state.isAdmin || state.actionPending;
  if (snapshot.state === "active") {
    return (
      <Button
        type="button"
        variant="outline"
        data-testid="task-memory-pause"
        className={settingsActionClassName("w-full cursor-pointer md:w-auto")}
        disabled={disabled}
        onClick={() => void state.setPaused(true)}
      >
        {t("system:taskMemoryPauseLimit")}
      </Button>
    );
  }
  if (snapshot.state === "paused") {
    return (
      <Button
        type="button"
        variant="outline"
        data-testid="task-memory-resume"
        className={settingsActionClassName("w-full cursor-pointer md:w-auto")}
        disabled={disabled}
        onClick={() => void state.setPaused(false)}
      >
        {t("system:taskMemoryResume")}
      </Button>
    );
  }
  return null;
}

function TaskMemoryStatusLine({ state }: { state: TaskMemorySettingsState }) {
  const { t } = useTranslation();
  const snapshot = state.snapshot;
  if (!snapshot) return null;
  return (
    <div
      className="flex min-w-0 flex-col gap-3 md:flex-row md:items-center md:justify-between"
      data-testid="task-memory-status"
    >
      <div className="min-w-0 flex-1 space-y-2">
        <div className="flex flex-wrap items-center gap-2">
          <Badge variant="secondary" data-testid="task-memory-mode-badge">
            {t(
              state.modeDraft === "custom"
                ? "system:taskMemoryModeCustom"
                : "system:taskMemoryModeAutomatic",
            )}
          </Badge>
          {state.modeDraft === "custom" && (
            <Button
              type="button"
              variant="link"
              size="sm"
              data-testid="task-memory-use-automatic"
              disabled={!state.isAdmin}
              onClick={state.useAutomatic}
              className="h-auto cursor-pointer px-0 text-xs max-md:min-h-11 pointer-coarse:min-h-11 disabled:cursor-not-allowed"
            >
              {t("system:taskMemoryUseAutomatic")}
            </Button>
          )}
          {snapshot.state !== "off" && (
            <Badge
              variant="outline"
              className={BADGE_TONE[snapshot.state]}
              data-testid="task-memory-state-badge"
            >
              {stateLabel(t, snapshot, state.draftBytes)}
            </Badge>
          )}
          {snapshot.state === "active" && snapshot.kill_count !== null && (
            <span className="text-xs text-muted-foreground" data-testid="task-memory-kill-count">
              {t("system:taskMemoryKillCount", { count: snapshot.kill_count })}
            </span>
          )}
        </div>
        <TaskMemoryStatusDetails state={state} />
      </div>
      <TaskMemoryStatusAction state={state} />
    </div>
  );
}

function TaskMemorySettingsReady({
  state,
  withinGroup,
}: {
  state: TaskMemorySettingsState;
  withinGroup: boolean;
}) {
  const { t } = useTranslation();
  const content = (
    <>
      {withinGroup ? (
        <div className="space-y-1 pb-3">
          <h4 className="text-sm font-semibold">{t("system:taskMemoryTitle")}</h4>
        </div>
      ) : (
        <CardHeader>
          <CardTitle className="text-base">{t("system:taskMemoryTitle")}</CardTitle>
        </CardHeader>
      )}
      <CardContent className={withinGroup ? "min-w-0 space-y-5 px-0" : "min-w-0 space-y-5"}>
        <TaskMemoryLocalSwitch state={state} />
        {state.localEnabled && (
          <>
            <TaskMemorySliderSection state={state} />
            <TaskMemoryStatusLine state={state} />
          </>
        )}
        <TaskMemoryRemoteSwitch state={state} />
        {state.remoteDirty && (
          <Alert
            className="border-warning/40 bg-warning/10 text-warning"
            data-testid="task-memory-remote-warning"
          >
            <IconAlertTriangle className="size-4" aria-hidden="true" />
            <AlertDescription className="text-foreground">
              {t("system:taskMemoryRemoteWarning")}
            </AlertDescription>
          </Alert>
        )}
        {!state.isAdmin && (
          <p className="text-sm text-muted-foreground">{t("system:taskMemoryAdminOnly")}</p>
        )}
        {state.saveFailed && (
          <Alert variant="destructive" data-testid="task-memory-save-error">
            <IconAlertCircle className="size-4" />
            <AlertDescription>{t("system:taskMemorySaveFailed")}</AlertDescription>
          </Alert>
        )}
        {state.actionFailed && (
          <Alert variant="destructive" data-testid="task-memory-action-error">
            <IconAlertCircle className="size-4" />
            <AlertDescription>{t("system:taskMemoryActionFailed")}</AlertDescription>
          </Alert>
        )}
      </CardContent>
    </>
  );

  if (withinGroup) {
    return (
      <div className="min-w-0 py-3" data-testid="task-memory-settings">
        {content}
      </div>
    );
  }

  return (
    <SettingsCard
      isDirty={state.isDirty}
      className="min-w-0 w-full"
      data-testid="task-memory-settings"
    >
      {content}
    </SettingsCard>
  );
}

export function TaskMemorySettings() {
  const state = useTaskMemorySettings();
  return <TaskMemorySettingsContent state={state} />;
}

export function TaskMemorySettingsContent({
  state,
  withinGroup = false,
}: {
  state: TaskMemorySettingsState;
  withinGroup?: boolean;
}) {
  if (state.loading && !state.snapshot) {
    return <TaskMemoryLoadingState withinGroup={withinGroup} />;
  }
  if (state.loadFailed && !state.snapshot) {
    return <TaskMemoryLoadError onRetry={() => void state.reload()} withinGroup={withinGroup} />;
  }
  if (!state.snapshot) return null;
  return <TaskMemorySettingsReady state={state} withinGroup={withinGroup} />;
}
