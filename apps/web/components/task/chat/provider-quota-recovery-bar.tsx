"use client";

import { useTranslation } from "react-i18next";
import { IconAlertTriangle, IconClock } from "@tabler/icons-react";
import { useSetupRecoveryProfileId } from "../environment-setup/setup-recovery-action";
import { executorProfileSettingsPath } from "@/lib/settings/executor-settings-routes";
import { pendingRecoveryLabel, type RecoveryChoice } from "../recovery-actions";
import { RemediationLink } from "../remediation-link";
import { SessionErrorDetails } from "../session-error-details";
import { useNow } from "@/hooks/use-now";
import type { ActiveSessionRecovery } from "@/lib/active-session-recovery";
import type { SessionRecoveryActions } from "@/hooks/domains/session/use-session-recovery-actions";
import { storageCauseFromError } from "@/lib/session-delivery-storage";
import { formatDateTime, formatTime } from "@/lib/i18n/formats";
import { providerQuotaReset, type ProviderQuotaReset } from "@/lib/provider-quota-reset";
import type { RecoveryActionKind } from "@/lib/session-recovery-actions";
import { RecoveryHandoff, useSessionTaskId } from "./recovery-handoff";
import { RecoveryNotice, NoticeChoiceButton, NoticeMenuItem } from "./recovery-notice";
import type { ProviderQuotaOutcome } from "./provider-quota-outcome";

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
  onSelectHandoffProfile: (profileId: string) => void;
};

/** Compact composer-position notice for a session stopped at a provider usage limit. */
export function ProviderQuotaRecoveryBar(props: Props) {
  const { model, busy, busyAction, outcome } = props;
  const choices = quotaChoices(props.choices, outcome);
  const { t } = useTranslation();
  const now = useNow(RESET_REFRESH_MS);
  const taskId = useSessionTaskId(model.sessionId);
  const setupProfileId = useSetupRecoveryProfileId(taskId);
  const reset = providerQuotaReset(model.metadata?.reset_at, now);
  const resume = choices.find((choice) => choice.kind === "resume");
  const resetLine = resetText(reset, t);
  const slots = quotaSlots({
    props,
    choices,
    resume,
    resumeFirst: reset.state === "passed",
    taskId,
    t,
  });
  const reason = quotaReason(busy, outcome);
  const StateIcon = quotaStateIcon(outcome);
  const setupSlot = setupProfileId ? (
    <NoticeChoiceButton
      choice={{
        kind: "setup_profile",
        label: t("task:environmentSetupOpenProfile"),
        href: executorProfileSettingsPath(setupProfileId),
        testId: "setup-recovery-open-profile",
      }}
      primary
      recommended={false}
      disabled={false}
    />
  ) : null;
  return (
    <RecoveryNotice
      testId="provider-quota-bar"
      busy={busy}
      titleLive={Boolean(outcome?.title)}
      reasonAnnounced={Boolean(reason)}
      icon={
        <StateIcon
          className="size-4 shrink-0 text-amber-600 dark:text-amber-400"
          aria-hidden="true"
        />
      }
      title={outcome?.title ?? props.title}
      reason={reason}
      reasonTestId="session-recovery-error"
      busyLabel={busyLabelFor(busy, busyAction, t)}
      meta={
        <QuotaMeta
          busy={busy}
          choices={choices}
          profileExists={props.profileExists}
          outcome={outcome}
          resume={resume}
          resetLine={resetLine}
        />
      }
      body={
        <RemediationLink url={model.metadata?.remediation_url ?? model.error?.remediationUrl} />
      }
      main={setupSlot ?? slots.main}
      second={setupSlot ? null : slots.second}
      menu={setupSlot ? null : slots.menu}
      menuTestId="quota-more-actions"
      details={quotaDetails(props, outcome, resetLine)}
      detailsTestId="quota-technical-details"
    />
  );
}

function quotaChoices(choices: RecoveryChoice[], outcome: ProviderQuotaOutcome | null) {
  return outcome?.blocked ? [] : choices;
}

function quotaReason(busy: boolean, outcome: ProviderQuotaOutcome | null) {
  return busy ? null : outcome?.reason;
}

function quotaStateIcon(outcome: ProviderQuotaOutcome | null) {
  return outcome?.title ? IconAlertTriangle : IconClock;
}

function quotaDetails(props: Props, outcome: ProviderQuotaOutcome | null, resetLine: string) {
  const hasDetails = Boolean(outcome || props.details || props.model.metadata?.model_id);
  return hasDetails ? <QuotaDetails {...props} resetLine={resetLine} /> : null;
}

/** The resume action leads once the reset has passed; otherwise the handoff leads. */
function quotaSlots({
  props,
  choices,
  resume,
  resumeFirst,
  taskId,
  t,
}: {
  props: Props;
  choices: RecoveryChoice[];
  resume: RecoveryChoice | undefined;
  resumeFirst: boolean;
  taskId: string | null | undefined;
  t: ReturnType<typeof useTranslation>["t"];
}) {
  const { model, busy, outcome, onSelectHandoffProfile } = props;
  const handoff = taskId ? (
    <RecoveryHandoff
      mode="button"
      taskId={taskId}
      sessionId={model.sessionId}
      disabled={busy}
      primary={!resumeFirst}
      testId="quota-use-another-agent"
      onSelectProfile={onSelectHandoffProfile}
    />
  ) : null;
  const resumeNode = resume ? (
    <NoticeChoiceButton
      choice={{
        ...resume,
        label: outcome?.retryResume ? t("task:tryAgain") : t("task:resume"),
      }}
      primary={resumeFirst}
      disabled={busy}
    />
  ) : null;
  const menuItems = choices
    .filter((choice) => choice !== resume)
    .map((choice) => <NoticeMenuItem key={choice.kind} choice={choice} disabled={busy} />);
  return {
    main: resume ? resumeNode : handoff,
    second: resume ? handoff : null,
    menu: menuItems.length > 0 ? menuItems : null,
  };
}

function busyLabelFor(
  busy: boolean,
  busyAction: RecoveryActionKind | null,
  t: ReturnType<typeof useTranslation>["t"],
) {
  if (!busy) return null;
  return busyAction ? pendingRecoveryLabel(busyAction, t) : t("task:workflowMovePreviewChecking");
}

function QuotaMeta({
  busy,
  choices,
  profileExists,
  outcome,
  resume,
  resetLine,
}: {
  busy: boolean;
  choices: RecoveryChoice[];
  profileExists: boolean;
  outcome: Props["outcome"];
  resume?: RecoveryChoice;
  resetLine: string;
}) {
  const { t } = useTranslation();
  const reason = busy ? null : outcome?.reason;
  return (
    <>
      {!busy && !reason && (
        <p className="wrap-anywhere text-xs text-muted-foreground" data-testid="quota-reset">
          {resetLine}
        </p>
      )}
      {!profileExists && choices.length > 0 && (
        <p className="mt-1 text-xs text-muted-foreground">{t("task:agentProfileNoLongerExists")}</p>
      )}
      {resume?.disclosure && (
        <p className="mt-1 text-xs text-muted-foreground">{resume.disclosure}</p>
      )}
    </>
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
    <div className="min-w-0 text-xs text-muted-foreground">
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
