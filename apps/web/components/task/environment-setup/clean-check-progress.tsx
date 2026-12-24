"use client";

import { useState } from "react";
import { useTranslation } from "react-i18next";
import { Badge } from "@kandev/ui/badge";
import { Button } from "@kandev/ui/button";
import {
  IconAlertTriangle,
  IconCheck,
  IconChevronDown,
  IconCircleDot,
  IconLoader2,
  IconMinus,
  IconPlayerStop,
  IconRefresh,
  IconTrash,
} from "@tabler/icons-react";
import { cn } from "@/lib/utils";
import type {
  EnvironmentSetupCheck,
  EnvironmentSetupCheckStep,
} from "@/lib/api/domains/environment-setup-api";
import { RequestChangesControl } from "./proposal-review";

type StepIconProps = { status: EnvironmentSetupCheckStep["status"] };
function StepIcon({ status }: StepIconProps) {
  if (status === "passed") return <IconCheck className="size-3.5 shrink-0 text-emerald-600" />;
  if (status === "failed")
    return <IconAlertTriangle className="size-3.5 shrink-0 text-destructive" />;
  if (status === "running")
    return <IconLoader2 className="size-3.5 shrink-0 animate-spin text-primary" />;
  if (status === "skipped")
    return <IconMinus className="size-3.5 shrink-0 text-muted-foreground" />;
  return <IconCircleDot className="size-3.5 shrink-0 text-muted-foreground" />;
}

function stepLabelKey(status: EnvironmentSetupCheckStep["status"]): string {
  switch (status) {
    case "passed":
      return "task:environmentSetupStatePassed";
    case "failed":
      return "task:environmentSetupStateFailed";
    case "running":
      return "task:environmentSetupStateRunning";
    case "skipped":
      return "task:environmentSetupStateSkipped";
    default:
      return "task:environmentSetupStatePending";
  }
}

function stepMeta(step: EnvironmentSetupCheckStep): string {
  const bits: string[] = [];
  if (typeof step.exit_code === "number") bits.push(`exit ${step.exit_code}`);
  if (typeof step.duration_ms === "number" && step.duration_ms > 0) {
    bits.push(`${(step.duration_ms / 1000).toFixed(1)}s`);
  }
  return bits.join(" · ");
}

function distinctStepError(step: EnvironmentSetupCheckStep): string {
  const error = (step.error ?? "").trim();
  if (!error) return "";
  const output = (step.output ?? "").trim();
  if (output && output.includes(error)) return "";
  if (typeof step.exit_code === "number") {
    const normalized = error.toLowerCase();
    if (
      normalized === `exit status ${step.exit_code}` ||
      normalized === `exit code ${step.exit_code}`
    ) {
      return "";
    }
  }
  return error;
}

function CheckStepRow({
  step,
  defaultOpen = false,
  compact = false,
}: {
  step: EnvironmentSetupCheckStep;
  defaultOpen?: boolean;
  compact?: boolean;
}) {
  const { t } = useTranslation();
  const [open, setOpen] = useState(defaultOpen);
  const errorText = distinctStepError(step);
  const hasOutput = Boolean(step.output || errorText);
  const meta = stepMeta(step);
  return (
    <li className="min-w-0" data-testid="environment-setup-check-step">
      <div className="flex min-w-0 items-start gap-2 py-2">
        <span className="mt-0.5">
          <StepIcon status={step.status} />
        </span>
        <div className="min-w-0 flex-1">
          <div className="flex min-w-0 flex-wrap items-center gap-x-2 gap-y-0.5">
            <span
              className={cn(
                "min-w-0 break-words text-xs font-medium",
                step.status === "failed" && "text-destructive",
              )}
            >
              {step.name}
            </span>
            {step.command && !compact && (
              <span className="min-w-0 break-all font-mono text-[11px] text-muted-foreground">
                {step.command}
              </span>
            )}
          </div>
          <div className="flex flex-wrap items-center gap-x-2 text-[11px] text-muted-foreground">
            <span>{t(stepLabelKey(step.status))}</span>
            {meta && <span>{meta}</span>}
          </div>
        </div>
        {hasOutput && (
          <Button
            type="button"
            variant="ghost"
            size="sm"
            className="h-8 shrink-0 cursor-pointer px-2 text-xs max-md:min-h-11"
            aria-expanded={open}
            onClick={() => setOpen((value) => !value)}
            data-testid="environment-setup-step-output-toggle"
          >
            {open ? t("task:environmentSetupHideOutput") : t("task:environmentSetupShowOutput")}
          </Button>
        )}
      </div>
      {open && hasOutput && (
        <div
          className="mb-2 space-y-1 rounded-md border border-border/70 bg-muted/30 px-2.5 py-2"
          data-testid="environment-setup-step-output"
        >
          {errorText && <div className="break-words text-[11px] text-destructive">{errorText}</div>}
          {step.output && (
            <pre className="max-h-60 overflow-auto font-mono text-[11px] whitespace-pre-wrap break-words">
              {step.output}
            </pre>
          )}
        </div>
      )}
    </li>
  );
}

function checkTitleKey(check: EnvironmentSetupCheck): string {
  if (check.status === "running") return "task:environmentSetupChecking";
  if (check.status === "passed") return "task:environmentSetupCheckPassed";
  if (check.status === "failed") {
    return check.kind === "verify"
      ? "task:environmentSetupVerifyFailedTitle"
      : "task:environmentSetupCheckFailedTitle";
  }
  return "task:environmentSetupCheckStopped";
}

function checkBadgeVariant(check: EnvironmentSetupCheck): "destructive" | "secondary" | "outline" {
  if (check.status === "failed") return "destructive";
  if (check.status === "passed") return "secondary";
  return "outline";
}

function checkBadgeKey(check: EnvironmentSetupCheck): string {
  if (check.status === "running") return "task:environmentSetupStateRunning";
  if (check.status === "passed") return "task:environmentSetupStatePassed";
  if (check.status === "failed") return "task:environmentSetupStateFailed";
  return "task:environmentSetupCheckStopped";
}

function failedDescriptionKey(check: EnvironmentSetupCheck): string {
  if (check.kind === "verify") return "task:environmentSetupVerifyFailedDescription";
  return "task:environmentSetupSavedUnchangedDescription";
}

function CheckProgressHeader({ check }: { check: EnvironmentSetupCheck }) {
  const { t } = useTranslation();
  const failed = check.status === "failed";
  const stopped = check.status === "cancelled" || check.status === "interrupted";
  return (
    <div className="flex flex-wrap items-start justify-between gap-2">
      <div className="min-w-0">
        <h4 className="font-medium">{t(checkTitleKey(check))}</h4>
        {failed && (
          <p className="text-xs text-muted-foreground">{t(failedDescriptionKey(check))}</p>
        )}
        {stopped && (
          <p className="text-xs text-muted-foreground">
            {t("task:environmentSetupStoppedDescription")}
          </p>
        )}
      </div>
      <Badge variant={checkBadgeVariant(check)}>{t(checkBadgeKey(check))}</Badge>
    </div>
  );
}

function FailedStepsList({
  check,
  steps,
}: {
  check: EnvironmentSetupCheck;
  steps: EnvironmentSetupCheckStep[];
}) {
  if (steps.length === 0) return null;
  return (
    <ul className="divide-y divide-border/70" data-testid="environment-setup-failed-steps">
      {steps.map((step, index) => (
        <CheckStepRow
          key={`${check.id}-failed-${step.kind}-${step.name}-${index}`}
          step={step}
          defaultOpen
        />
      ))}
    </ul>
  );
}

function PassedStepsCollapsible({
  check,
  steps,
}: {
  check: EnvironmentSetupCheck;
  steps: EnvironmentSetupCheckStep[];
}) {
  const { t } = useTranslation();
  const [showPassed, setShowPassed] = useState(false);
  return (
    <div>
      <Button
        type="button"
        variant="ghost"
        size="sm"
        className="h-8 cursor-pointer px-2 text-xs text-muted-foreground max-md:min-h-11"
        aria-expanded={showPassed}
        onClick={() => setShowPassed((value) => !value)}
        data-testid="environment-setup-passed-steps-toggle"
      >
        <IconChevronDown
          className={cn("mr-1 size-3.5 transition-transform", showPassed && "rotate-180")}
        />
        {showPassed
          ? t("task:environmentSetupHidePassedSteps")
          : t("task:environmentSetupShowPassedSteps", { count: steps.length })}
      </Button>
      {showPassed && (
        <ul className="divide-y divide-border/70" data-testid="environment-setup-passed-steps">
          {steps.map((step, index) => (
            <CheckStepRow
              key={`${check.id}-passed-${step.kind}-${step.name}-${index}`}
              step={step}
              compact
            />
          ))}
        </ul>
      )}
    </div>
  );
}

function PassedStepsList({
  check,
  steps,
  testId = "environment-setup-check-steps",
}: {
  check: EnvironmentSetupCheck;
  steps: EnvironmentSetupCheckStep[];
  testId?: string;
}) {
  if (steps.length === 0) return null;
  return (
    <ul className="divide-y divide-border/70" data-testid={testId}>
      {steps.map((step, index) => (
        <CheckStepRow key={`${check.id}-${step.kind}-${step.name}-${index}`} step={step} />
      ))}
    </ul>
  );
}

function CleanupErrorNotice({
  check,
  busy,
  onRetryCleanup,
}: {
  check: EnvironmentSetupCheck;
  busy: boolean;
  onRetryCleanup?: (checkId: string) => void | Promise<unknown>;
}) {
  const { t } = useTranslation();
  if (!check.cleanup_error) return null;
  return (
    <div
      role="alert"
      className="flex flex-wrap items-center justify-between gap-2 rounded-md border border-amber-500/40 bg-amber-500/10 px-2.5 py-2 text-xs"
      data-testid="environment-setup-cleanup-error"
    >
      <span className="flex min-w-0 items-start gap-2">
        <IconTrash className="mt-0.5 size-3.5 shrink-0" />
        <span className="break-words">
          {t("task:environmentSetupCleanupFailed", { message: check.cleanup_error })}
        </span>
      </span>
      {onRetryCleanup && (
        <Button
          type="button"
          size="sm"
          variant="outline"
          className="h-8 cursor-pointer max-md:min-h-11"
          disabled={busy}
          onClick={() => void onRetryCleanup(check.id)}
          data-testid="environment-setup-retry-cleanup"
        >
          <IconRefresh className="mr-1 size-3.5" />
          {t("task:environmentSetupRetryCleanup")}
        </Button>
      )}
    </div>
  );
}

function CheckActionsFooter({
  check,
  busy,
  onCancel,
  onCheckAgain,
  onRequestChanges,
}: {
  check: EnvironmentSetupCheck;
  busy: boolean;
  onCancel?: () => void | Promise<unknown>;
  onCheckAgain?: () => void | Promise<unknown>;
  onRequestChanges?: (message: string) => Promise<void>;
}) {
  const { t } = useTranslation();
  const running = check.status === "running";
  const retryable = check.status !== "running" && check.status !== "passed";
  const showCancel = running && Boolean(onCancel);
  const showAgain = retryable && Boolean(onCheckAgain);
  const showRequestChanges = retryable && Boolean(onRequestChanges);
  if (!showCancel && !showAgain && !showRequestChanges) return null;
  return (
    <div className="sticky bottom-0 z-10 flex flex-wrap items-center justify-end gap-2 border-t border-border/70 bg-background/95 pt-3 pb-[max(0.5rem,env(safe-area-inset-bottom))] backdrop-blur">
      {showRequestChanges && (
        <RequestChangesControl onRequestChanges={onRequestChanges} disabled={busy} />
      )}
      {showAgain && onCheckAgain && (
        <Button
          type="button"
          size="sm"
          className="cursor-pointer max-md:min-h-11"
          disabled={busy}
          onClick={() => void onCheckAgain()}
          data-testid="environment-setup-check-again"
        >
          <IconRefresh className="mr-1 size-3.5" />
          {t("task:environmentSetupCheckAgain")}
        </Button>
      )}
      {showCancel && onCancel && (
        <Button
          type="button"
          size="sm"
          variant="outline"
          className="cursor-pointer max-md:min-h-11"
          disabled={busy}
          onClick={() => void onCancel()}
          data-testid="environment-setup-stop-check"
        >
          <IconPlayerStop className="mr-1 size-3.5" />
          {t("task:environmentSetupStopCheck")}
        </Button>
      )}
    </div>
  );
}

type RunCheckAction = (action: () => void | Promise<unknown>) => Promise<void>;

function buildCheckHandlers(
  checkId: string,
  onCancel: ((checkId: string) => void | Promise<unknown>) | undefined,
  onRetryCleanup: ((checkId: string) => void | Promise<unknown>) | undefined,
  onCheckAgain: (() => void | Promise<unknown>) | undefined,
  runAction: RunCheckAction,
) {
  return {
    retryCleanup: onRetryCleanup ? () => runAction(() => onRetryCleanup(checkId)) : undefined,
    cancel: onCancel ? () => runAction(() => onCancel(checkId)) : undefined,
    checkAgain: onCheckAgain ? () => runAction(onCheckAgain) : undefined,
  };
}

type CleanCheckProgressProps = {
  check: EnvironmentSetupCheck;
  onCancel?: (checkId: string) => void | Promise<unknown>;
  onRetryCleanup?: (checkId: string) => void | Promise<unknown>;
  onCheckAgain?: () => void | Promise<unknown>;
  onRequestChanges?: (message: string) => Promise<void>;
  agentNotified?: boolean;
  compact?: boolean;
};

export function CleanCheckProgress({
  check,
  onCancel,
  onRetryCleanup,
  onCheckAgain,
  onRequestChanges,
  agentNotified = false,
  compact = false,
}: CleanCheckProgressProps) {
  const { t } = useTranslation();
  const [busy, setBusy] = useState(false);
  const failed = check.status === "failed";
  const failedSteps = check.steps.filter((step) => step.status === "failed");
  const runningSteps = check.steps.filter(
    (step) => step.status === "running" || step.status === "pending",
  );
  const passedSteps = check.steps.filter(
    (step) => step.status === "passed" || step.status === "skipped",
  );
  const hasFailed = failedSteps.length > 0;
  const hasPassed = passedSteps.length > 0;
  const showCheckError = Boolean(check.error_message) && !hasFailed;
  const runAction: RunCheckAction = async (action) => {
    setBusy(true);
    try {
      await action();
    } finally {
      setBusy(false);
    }
  };
  const handlers = buildCheckHandlers(check.id, onCancel, onRetryCleanup, onCheckAgain, runAction);

  return (
    <section
      className={cn("min-w-0 space-y-3", compact ? "text-xs" : "text-sm")}
      aria-live="polite"
      data-testid="environment-setup-check-progress"
      data-check-status={check.status}
    >
      <CheckProgressHeader check={check} />
      {showCheckError && (
        <div
          role="alert"
          className="rounded-md border border-destructive/40 bg-destructive/5 px-2.5 py-2 text-xs text-destructive"
        >
          {check.error_message}
        </div>
      )}
      {hasFailed ? (
        <>
          <FailedStepsList check={check} steps={failedSteps} />
          <PassedStepsList
            check={check}
            steps={runningSteps}
            testId="environment-setup-running-steps"
          />
          {hasPassed && <PassedStepsCollapsible key={check.id} check={check} steps={passedSteps} />}
        </>
      ) : (
        <PassedStepsList check={check} steps={check.steps} />
      )}
      {failed && hasFailed && agentNotified && (
        <p className="text-xs text-muted-foreground">
          {t("task:environmentSetupAgentReceivedError")}
        </p>
      )}
      <CleanupErrorNotice check={check} busy={busy} onRetryCleanup={handlers.retryCleanup} />
      <CheckActionsFooter
        check={check}
        busy={busy}
        onCancel={handlers.cancel}
        onCheckAgain={handlers.checkAgain}
        onRequestChanges={onRequestChanges}
      />
    </section>
  );
}
