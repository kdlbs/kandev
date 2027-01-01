"use client";

import { IconAlertTriangle } from "@tabler/icons-react";
import { useTranslation } from "react-i18next";
import type { TFunction } from "i18next";
import { isDynamicRouteRecoveryPending } from "@/lib/dynamic-route-recovery";
import type { TaskSession } from "@/lib/types/http";
import { useComposerActivity } from "./composer-disclosure";
import { RecoveryNotice, noticeSlots, type NoticeChoice } from "./recovery-notice";
import { recoveryNoticeActions } from "./recovery-notice-actions";
import { useDynamicRouteActions, type RouteAction } from "./use-dynamic-route-actions";

const ROUTE_REASON_KEYS: Record<string, string> = {
  candidate_order: "task:dynamicRouteReasonCandidateOrder",
  no_eligible_candidate: "task:dynamicRouteReasonNoEligibleCandidate",
  provider_unavailable: "task:dynamicRouteReasonProviderUnavailable",
  quota_limited: "task:dynamicRouteReasonQuotaLimited",
};

/** A route waiting for a timed decision, as opposed to one that needs the user. */
export function dynamicRouteIsWaiting(session: TaskSession) {
  return (
    session.route_state === "waiting" ||
    session.route_state === "waiting_for_reset" ||
    session.route_state === "retry_wait"
  );
}

/**
 * Title and reason for a pending route. A waiting route shows its deadline when
 * known. Otherwise the route reason is shown, then the failure summary.
 */
export function dynamicRouteCopy(
  session: TaskSession,
  fallbackSummary: string | null,
  t: TFunction,
) {
  const reasonKey = ROUTE_REASON_KEYS[session.route_reason ?? ""];
  const routeReason = reasonKey ? t(reasonKey) : null;
  if (dynamicRouteIsWaiting(session)) {
    return {
      title: t("chat:recoveryRouteWaitingTitle"),
      reason: dynamicRouteDeadlineText(session.route_deadline) ?? routeReason,
    };
  }
  return {
    title: t("chat:recoveryRouteNeedsDecisionTitle"),
    reason: routeReason ?? fallbackSummary,
  };
}

function dynamicRouteDeadlineText(value: string | undefined) {
  const deadline = value ? new Date(value) : null;
  if (!deadline || Number.isNaN(deadline.getTime())) return null;
  return new Intl.DateTimeFormat(undefined, { dateStyle: "medium", timeStyle: "short" }).format(
    deadline,
  );
}

export function dynamicRouteBusyLabel(pendingAction: RouteAction | null, t: TFunction) {
  if (pendingAction === "skip") return t("task:dynamicRouteSkipping");
  if (pendingAction === "retry") return t("task:dynamicRouteRetrying");
  return null;
}

/** Error class, code and tries, kept out of the visible notice. */
export function DynamicRouteTechnicalDetails({ session }: { session: TaskSession }) {
  const { t } = useTranslation("task");
  const deadline = dynamicRouteDeadlineText(session.route_deadline);
  return (
    <div className="flex min-w-0 flex-col gap-1">
      {session.route_error_class && (
        <p className="wrap-anywhere">
          {t("dynamicRouteErrorClass", { class: session.route_error_class })}
        </p>
      )}
      {session.route_error_code && (
        <p className="wrap-anywhere">
          {t("dynamicRouteErrorCode", { code: session.route_error_code })}
        </p>
      )}
      {session.route_retry_ordinal !== undefined && session.route_retry_ordinal > 0 && (
        <p className="wrap-anywhere">
          {t("dynamicRouteRetryOrdinal", { count: session.route_retry_ordinal })}
        </p>
      )}
      {deadline && <p className="wrap-anywhere">{t("dynamicRouteDeadline", { deadline })}</p>}
      {session.route_pending_outcome && (
        <p className="wrap-anywhere">
          {t("dynamicRoutePendingOutcome", { outcome: session.route_pending_outcome })}
        </p>
      )}
    </div>
  );
}

/**
 * Route actions for the pending route. The card renders them too when it has a
 * recovery model, so this notice mounts only when no card owns the route.
 */
export function DynamicRouteRecovery({
  session,
  ownedByCard = false,
}: {
  session: TaskSession | null;
  ownedByCard?: boolean;
}) {
  const visible = isDynamicRouteRecoveryPending(session);
  useComposerActivity({ required: visible });
  const { pendingAction, choices } = useDynamicRouteActions(session);
  if (!visible || !session || ownedByCard) return null;
  return <DynamicRouteNotice session={session} pendingAction={pendingAction} choices={choices} />;
}

function DynamicRouteNotice({
  session,
  pendingAction,
  choices,
}: {
  session: TaskSession;
  pendingAction: RouteAction | null;
  choices: NoticeChoice[];
}) {
  const { t } = useTranslation("task");
  const copy = dynamicRouteCopy(session, null, t);
  const busy = pendingAction !== null;
  const placement = recoveryNoticeActions(choices, {
    cause: "route",
    handoffPossible: false,
    routePending: true,
  });
  const slots = noticeSlots(placement, busy);
  return (
    <section
      className="mb-2 rounded-md border border-border bg-card"
      data-testid="dynamic-route-recovery"
    >
      <RecoveryNotice
        icon={
          <IconAlertTriangle
            className="size-4 shrink-0 text-amber-600 dark:text-amber-400"
            aria-hidden="true"
          />
        }
        title={copy.title}
        reason={copy.reason}
        busyLabel={dynamicRouteBusyLabel(pendingAction, t)}
        main={slots.main}
        second={slots.second}
        menu={slots.menu}
        menuTestId="dynamic-route-more-actions"
        details={<DynamicRouteTechnicalDetails session={session} />}
        detailsTestId="dynamic-route-technical-details"
      />
    </section>
  );
}
