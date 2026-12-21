"use client";

import { useTranslation } from "react-i18next";
import { IconLoader2 } from "@tabler/icons-react";
import { Button } from "@kandev/ui/button";
import { cn } from "@/lib/utils";
import type { EnvironmentReloadOutcome } from "@/lib/types/task-environment";
import type { EnvironmentReloadControl } from "@/hooks/domains/session/use-environment-reload";

const UNAVAILABLE_KEYS: Record<string, string> = {
  not_running: "task:envReloadUnavailableNotRunning",
  passthrough: "task:envReloadUnavailablePassthrough",
  unsupported_executor: "task:envReloadUnavailableUnsupportedExecutor",
  cannot_restore: "task:envReloadUnavailableCannotRestore",
  mcp_applied: "task:envReloadUnavailableMcpApplied",
};

const FAILURE_KEYS: Record<string, string> = {
  ...UNAVAILABLE_KEYS,
  busy: "task:envReloadFailedBusy",
  in_progress: "task:envReloadFailedInProgress",
  stale_view: "task:envReloadFailedStaleView",
  not_pending: "task:envReloadFailedNotPending",
  reset_active: "task:envReloadFailedResetActive",
  conflict: "task:envReloadFailedConflict",
  secret_unavailable: "task:envReloadFailedSecretUnavailable",
  auth_changed: "task:envReloadFailedAuthChanged",
  agentctl_upgrade_required: "task:envReloadFailedAgentctlUpgradeRequired",
  restart_failed: "task:envReloadFailedRestartFailed",
  restore_failed: "task:envReloadFailedRestoreFailed",
  record_failed: "task:envReloadFailedRecordFailed",
};

/** Localization key for why a session cannot reload in place. */
export function environmentReloadUnavailableKey(reason: string): string {
  return UNAVAILABLE_KEYS[reason] ?? UNAVAILABLE_KEYS.not_running;
}

const UNNAMED_FAILURE_KEYS: Record<string, string> = {
  conflict: "task:envReloadFailedConflictUnnamed",
  secret_unavailable: "task:envReloadFailedSecretUnavailableUnnamed",
};

/** Localization key for a refused or failed reload; keyed failures without a key use generic copy. */
export function environmentReloadFailureKey(failure: EnvironmentReloadOutcome): string {
  const code = failure.code ?? "";
  if (!failure.key && UNNAMED_FAILURE_KEYS[code]) return UNNAMED_FAILURE_KEYS[code];
  return FAILURE_KEYS[code] ?? "task:envReloadFailedUnknown";
}

/** Reload button with progress; phone and coarse pointers get 44px full-width targets. */
export function EnvironmentReloadButton({
  control,
  testId,
  className,
}: {
  control: EnvironmentReloadControl;
  testId: string;
  className?: string;
}) {
  const { t } = useTranslation();
  return (
    <Button
      type="button"
      variant="outline"
      size="sm"
      className={cn(
        "min-h-7 cursor-pointer gap-1.5 px-2 max-md:min-h-11 max-md:w-full pointer-coarse:min-h-11",
        className,
      )}
      disabled={control.disabled}
      aria-busy={control.reloading}
      data-testid={testId}
      data-state={control.reloading ? "running" : "idle"}
      onClick={() => void control.reload()}
    >
      {control.reloading && <IconLoader2 className="size-3.5 animate-spin" aria-hidden />}
      {t(control.reloading ? "task:envReloadRunning" : "task:envReloadAction")}
    </Button>
  );
}

/** Localized failure for the latest reload of the current execution. */
export function EnvironmentReloadFailure({ failure }: { failure?: EnvironmentReloadOutcome }) {
  const { t } = useTranslation();
  if (!failure) return null;
  return (
    <p
      role="alert"
      className="basis-full text-destructive"
      data-testid="env-reload-failure"
      data-code={failure.code}
    >
      {t(environmentReloadFailureKey(failure), { key: failure.key })}
    </p>
  );
}

/** Panel footer: the action when reload is available, otherwise the reason it is not. */
export function EnvironmentReloadPanelFooter({ control }: { control: EnvironmentReloadControl }) {
  const { t } = useTranslation();
  if (control.available) {
    return (
      <div className="flex flex-wrap items-center justify-end gap-2 pt-1">
        <EnvironmentReloadFailure failure={control.failure} />
        <EnvironmentReloadButton control={control} testId="env-apply-notice-reload" />
      </div>
    );
  }
  if (!control.unavailableReason) return null;
  return (
    <p className="text-muted-foreground" data-testid="env-apply-notice-reload-unavailable">
      {t(environmentReloadUnavailableKey(control.unavailableReason))}
    </p>
  );
}
