"use client";

import { useEffect } from "react";
import { IconArrowsRightLeft } from "@tabler/icons-react";
import { useTranslation } from "react-i18next";
import { useAppStore, useAppStoreApi } from "@/components/state-provider";
import { listSessionRouteEvents } from "@/lib/api";
import type { SessionRouteEventRow } from "@/lib/types/session-runtime-payloads";

const ROUTE_REASON_KEYS: Record<string, string> = {
  candidate_order: "dynamicRouteReasonCandidateOrder",
  no_eligible_candidate: "dynamicRouteReasonNoEligibleCandidate",
  provider_unavailable: "dynamicRouteReasonProviderUnavailable",
  quota_limited: "dynamicRouteReasonQuotaLimited",
  retry_due: "dynamicRouteReasonRetryDue",
  launch_failed: "dynamicRouteReasonLaunchFailed",
  unclassified_manual_recovery: "dynamicRouteReasonUnclassifiedManualRecovery",
  manual_route_action: "dynamicRouteReasonManualRouteAction",
};

// The first selection of a session picks a profile without replacing one.
function isInitialSelection(event: SessionRouteEventRow): boolean {
  return event.route_generation === 1 && event.reason === "candidate_order";
}

function routeEventIdentity(event: SessionRouteEventRow): string {
  return `${event.execution_profile_id}:${event.route_generation}`;
}

function mergeRouteEvents(
  existing: SessionRouteEventRow[] | undefined,
  incoming: SessionRouteEventRow[],
): SessionRouteEventRow[] {
  const byIdentity = new Map<string, SessionRouteEventRow>();
  for (const event of existing ?? []) byIdentity.set(routeEventIdentity(event), event);
  for (const event of incoming) byIdentity.set(routeEventIdentity(event), event);
  return [...byIdentity.values()].sort((a, b) => {
    if (a.route_generation !== b.route_generation) {
      return a.route_generation - b.route_generation;
    }
    return a.created_at.localeCompare(b.created_at);
  });
}

function RouteEventRow({
  event,
  profileLabel,
}: {
  event: SessionRouteEventRow;
  profileLabel: string;
}) {
  const { t } = useTranslation("task");
  const reasonKey = ROUTE_REASON_KEYS[event.reason];
  return (
    <div
      className="mx-1 mb-1 flex min-w-0 items-center gap-2 rounded-md border border-border/60 bg-muted/20 px-2 py-1 text-xs text-muted-foreground"
      data-testid="route-event-row"
      data-route-generation={event.route_generation}
      data-execution-profile-id={event.execution_profile_id}
      data-route-reason={event.reason}
    >
      <IconArrowsRightLeft className="h-3.5 w-3.5 shrink-0" aria-hidden="true" />
      <span className="shrink-0">{t("dynamicRouteChanged")}</span>
      {profileLabel && (
        <span className="min-w-0 truncate font-medium text-foreground">
          {t("dynamicRouteChangedTo", { profile: profileLabel })}
        </span>
      )}
      {reasonKey && <span className="min-w-0 truncate">· {t(reasonKey)}</span>}
    </div>
  );
}

export function RouteEventHistory({ sessionId }: { sessionId?: string | null }) {
  const session = useAppStore((state) =>
    sessionId ? state.taskSessions.items[sessionId] : undefined,
  );
  const agentProfiles = useAppStore((state) => state.agentProfiles?.items ?? []);
  const dynamicRoutingEnabled = useAppStore(
    (state) => state.features?.dynamicAgentRouting ?? false,
  );
  const store = useAppStoreApi();
  const events = session?.route_events;
  const routeGeneration = session?.route_generation;
  const shouldLoadHistory =
    Boolean(sessionId) && dynamicRoutingEnabled && (routeGeneration ?? 0) > 0;

  useEffect(() => {
    if (!sessionId || !shouldLoadHistory) return;
    let active = true;
    void listSessionRouteEvents(sessionId)
      .then((response) => {
        if (!active) return;
        const state = store.getState();
        const current = state.taskSessions.items[sessionId];
        if (!current || (current.route_generation ?? 0) <= 0) return;
        state.setTaskSession({
          ...current,
          route_events: mergeRouteEvents(current.route_events, response.events ?? []),
        });
      })
      .catch(() => undefined);
    return () => {
      active = false;
    };
  }, [sessionId, shouldLoadHistory, store]);

  const changes = events?.filter((event) => !isInitialSelection(event));
  if (!sessionId || !changes?.length) return null;
  return (
    <div className="max-h-40 overflow-y-auto" data-testid="route-event-history">
      {changes.map((event) => {
        const profile = agentProfiles.find(
          (candidate) => candidate.id === event.execution_profile_id,
        );
        const label = profile?.label || profile?.model || "";
        return <RouteEventRow key={event.id} event={event} profileLabel={label} />;
      })}
    </div>
  );
}
