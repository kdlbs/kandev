"use client";

import { useState } from "react";
import { useTranslation } from "react-i18next";
import { IconAlertTriangle, IconClock, IconDots } from "@tabler/icons-react";
import { Button } from "@kandev/ui/button";
import { controlSizingClassName } from "@kandev/ui/control-sizing";
import {
  DropdownMenu,
  DropdownMenuContent,
  DropdownMenuItem,
  DropdownMenuTrigger,
} from "@kandev/ui/dropdown-menu";
import { useAppStore } from "@/components/state-provider";
import { useNow } from "@/hooks/use-now";
import type { ActiveSessionRecovery } from "@/lib/active-session-recovery";
import type { SessionRecoveryActions } from "@/hooks/domains/session/use-session-recovery-actions";
import { storageCauseFromError } from "@/lib/session-delivery-storage";
import { formatDateTime, formatTime } from "@/lib/i18n/formats";
import { providerQuotaReset, type ProviderQuotaReset } from "@/lib/provider-quota-reset";
import type { RecoveryActionKind } from "@/lib/session-recovery-actions";
import { SetupRecoveryAction } from "../environment-setup/setup-recovery-action";
import { HandoffProfileMenuItems } from "../handoff-profile-menu-items";
import { NewSessionDialog } from "../new-session-dialog";
import { RecoveryBusyStatus, type RecoveryChoice } from "../recovery-actions";
import type { ProviderQuotaOutcome } from "./provider-quota-outcome";
import { RemediationLink } from "../remediation-link";
import { SessionErrorDetails } from "../session-error-details";

const RESET_REFRESH_MS = 30_000;

type Props = {
  model: ActiveSessionRecovery;
  title: string;
  choices: RecoveryChoice[];
  busy: boolean;
  busyAction: RecoveryActionKind | null;
  profileExists: boolean;
  prerequisite: string | null | undefined;
  details: string;
  outcome: ProviderQuotaOutcome | null;
};

/** Compact composer-position notice for a session stopped at a provider usage limit. */
export function ProviderQuotaRecoveryBar(props: Props) {
  const { model, busy, outcome } = props;
  const choices = outcome?.blocked ? [] : props.choices;
  const { t } = useTranslation();
  const now = useNow(RESET_REFRESH_MS);
  const [detailsOpen, setDetailsOpen] = useState(false);
  const reset = providerQuotaReset(model.metadata?.reset_at, now);
  const resume = choices.find((choice) => choice.kind === "resume");
  const resetLine = resetText(reset, t);
  const secondary = choices.filter((choice) => choice !== resume);
  const hasDetails = Boolean(outcome || props.details || model.metadata?.model_id);
  const StateIcon = outcome?.title ? IconAlertTriangle : IconClock;
  return (
    <div className="p-3" data-testid="provider-quota-bar">
      <div className="flex min-w-0 flex-wrap items-center gap-x-3 gap-y-2">
        <StateIcon
          className="size-4 shrink-0 text-amber-600 dark:text-amber-400"
          aria-hidden="true"
        />
        <QuotaMessage {...props} choices={choices} resume={resume} resetLine={resetLine} />
        <QuotaBarActions
          sessionId={model.sessionId}
          resume={resume}
          resumeLabel={outcome?.retryResume ? t("task:tryAgain") : t("task:resume")}
          secondary={secondary}
          busy={busy}
          resumeFirst={reset.state === "passed"}
          hasDetails={hasDetails}
          detailsOpen={detailsOpen}
          onToggleDetails={() => setDetailsOpen((open) => !open)}
        />
      </div>
      {detailsOpen && hasDetails && <QuotaDetails {...props} resetLine={resetLine} />}
    </div>
  );
}

function QuotaMessage({
  model,
  title,
  choices,
  busy,
  busyAction,
  profileExists,
  outcome,
  resume,
  resetLine,
}: Props & { resume?: RecoveryChoice; resetLine: string }) {
  const { t } = useTranslation();
  const reason = busy ? null : outcome?.reason;
  return (
    <div className="min-w-0 flex-1 basis-48">
      <div role="status">
        <h3 className="wrap-anywhere text-sm font-medium">{outcome?.title ?? title}</h3>
        {reason && (
          <p
            className="wrap-anywhere text-xs text-muted-foreground"
            data-testid="session-recovery-error"
          >
            {reason}
          </p>
        )}
      </div>
      {!busy && !reason && (
        <p className="wrap-anywhere text-xs text-muted-foreground" data-testid="quota-reset">
          {resetLine}
        </p>
      )}
      <RecoveryBusyStatus busy={busy} busyAction={busyAction} />
      {!profileExists && choices.length > 0 && (
        <p className="text-xs text-muted-foreground">{t("task:agentProfileNoLongerExists")}</p>
      )}
      {resume?.disclosure && <p className="text-xs text-muted-foreground">{resume.disclosure}</p>}
      <RemediationLink url={model.metadata?.remediation_url ?? model.error?.remediationUrl} />
    </div>
  );
}

function resetText(reset: ProviderQuotaReset, t: ReturnType<typeof useTranslation>["t"]) {
  if (reset.state === "unknown") return t("chat:quotaResetUnknown");
  if (reset.state === "passed") return t("chat:quotaResetPassed");
  if (reset.today) {
    return t("chat:quotaResetToday", { time: formatTime(reset.at), remaining: reset.remaining });
  }
  return t("chat:quotaResetLater", {
    resetAt: formatDateTime(reset.at),
    remaining: reset.remaining,
  });
}

function QuotaBarActions({
  sessionId,
  resume,
  resumeLabel,
  secondary,
  busy,
  resumeFirst,
  hasDetails,
  detailsOpen,
  onToggleDetails,
}: {
  sessionId: string;
  resume?: RecoveryChoice;
  resumeLabel: string;
  secondary: RecoveryChoice[];
  busy: boolean;
  resumeFirst: boolean;
  hasDetails: boolean;
  detailsOpen: boolean;
  onToggleDetails: () => void;
}) {
  const { t } = useTranslation();
  const taskId = useAppStore((state) => state.taskSessions.items[sessionId]?.task_id);
  const buttonClass = controlSizingClassName("standard", "cursor-pointer max-md:flex-1");
  return (
    <SetupRecoveryAction taskId={taskId}>
      <div className="flex min-w-0 items-center gap-2 max-md:w-full">
        {resume && (
          <Button
            type="button"
            variant={resumeFirst ? "default" : "outline"}
            className={buttonClass}
            disabled={busy || resume.disabled}
            title={resume.tooltip}
            onClick={resume.onClick}
            data-testid={resume.testId}
          >
            {resumeLabel}
          </Button>
        )}
        {taskId && (
          <UseAnotherAgent
            taskId={taskId}
            sessionId={sessionId}
            primary={!resumeFirst}
            disabled={busy}
            className={buttonClass}
          />
        )}
        {(secondary.length > 0 || hasDetails) && (
          <DropdownMenu>
            <DropdownMenuTrigger asChild>
              <Button
                type="button"
                variant="ghost"
                className={controlSizingClassName("icon", "shrink-0 cursor-pointer p-0")}
                aria-label={t("task:moreActions")}
                data-testid="quota-more-actions"
              >
                <IconDots className="size-4" aria-hidden="true" />
              </Button>
            </DropdownMenuTrigger>
            <DropdownMenuContent align="end" className="w-auto">
              {secondary.map((choice) => (
                <DropdownMenuItem
                  key={choice.kind}
                  className={MENU_ITEM_CLASS}
                  disabled={busy || choice.disabled}
                  title={choice.tooltip}
                  onSelect={choice.onClick}
                  data-testid={choice.testId}
                >
                  {choice.label}
                </DropdownMenuItem>
              ))}
              {hasDetails && (
                <DropdownMenuItem
                  className={MENU_ITEM_CLASS}
                  onSelect={onToggleDetails}
                  data-testid="quota-technical-details"
                >
                  {detailsOpen ? t("task:hideDetails") : t("chat:technicalDetails")}
                </DropdownMenuItem>
              )}
            </DropdownMenuContent>
          </DropdownMenu>
        )}
      </div>
    </SetupRecoveryAction>
  );
}

const MENU_ITEM_CLASS =
  "cursor-pointer whitespace-nowrap max-md:min-h-11 [@media(pointer:coarse)]:min-h-11";

function UseAnotherAgent({
  taskId,
  sessionId,
  primary,
  disabled,
  className,
}: {
  taskId: string;
  sessionId: string;
  primary: boolean;
  disabled: boolean;
  className: string;
}) {
  const { t } = useTranslation();
  const [targetProfileId, setTargetProfileId] = useState<string | null>(null);
  const currentProfileId = useAppStore((state) => {
    const session = state.taskSessions.items[sessionId];
    return session?.execution_profile_id || session?.agent_profile_id;
  });
  return (
    <>
      <DropdownMenu>
        <DropdownMenuTrigger asChild>
          <Button
            type="button"
            variant={primary ? "default" : "outline"}
            className={className}
            disabled={disabled}
            data-testid="quota-use-another-agent"
          >
            {t("chat:quotaUseAnotherAgent")}
          </Button>
        </DropdownMenuTrigger>
        <DropdownMenuContent align="end" className="w-auto max-w-[calc(100vw-2rem)]">
          <HandoffProfileMenuItems
            taskId={taskId}
            excludeProfileId={currentProfileId}
            onSelectProfile={setTargetProfileId}
            itemClassName="max-md:min-h-11 [@media(pointer:coarse)]:min-h-11"
          />
        </DropdownMenuContent>
      </DropdownMenu>
      {targetProfileId && (
        <NewSessionDialog
          open
          onOpenChange={(open) => {
            if (!open) setTargetProfileId(null);
          }}
          taskId={taskId}
          handoff={{ sourceSessionId: sessionId, targetProfileId }}
        />
      )}
    </>
  );
}

function QuotaDetails({
  model,
  title,
  prerequisite,
  details,
  outcome,
  resetLine,
}: Props & { resetLine: string }) {
  const { t } = useTranslation();
  return (
    <div className="mt-2 min-w-0 border-t border-border pt-2 text-xs text-muted-foreground">
      {outcome && (
        <>
          {outcome.title && <p className="wrap-anywhere">{title}</p>}
          {outcome.reason && <p className="wrap-anywhere">{resetLine}</p>}
        </>
      )}
      {model.metadata?.model_id && (
        <p className="wrap-anywhere">
          {t("chat:providerQuotaModel", { model: model.metadata.model_id })}
        </p>
      )}
      {prerequisite && <p className="wrap-anywhere">{prerequisite}</p>}
      <SessionErrorDetails defaultOpen>{details}</SessionErrorDetails>
    </div>
  );
}

/**
 * The bar covers waiting for a usage limit and failed attempts to continue.
 * Storage, branch and workspace recovery need the full card.
 */
export function showsProviderQuotaBar(
  model: ActiveSessionRecovery,
  actions: SessionRecoveryActions,
  choices: RecoveryChoice[],
) {
  return (
    model.kind === "provider_quota_limited" &&
    !storageCauseFromError(model.error) &&
    !actions.branchDetails &&
    (actions.workspaceRecoveryStatusCheck ?? "idle") === "idle" &&
    choices.every((choice) => BAR_CHOICES.has(choice.kind))
  );
}

const BAR_CHOICES: ReadonlySet<RecoveryActionKind> = new Set(["resume", "fresh_start", "restore"]);
