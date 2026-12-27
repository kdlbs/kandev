"use client";

import { useCallback, useRef, useState, type Dispatch, type SetStateAction } from "react";
import { useResponsiveBreakpoint } from "@/hooks/use-responsive-breakpoint";
import { useRouter } from "@/lib/routing/client-router";
import { IconPlayerPlay, IconDeviceFloppy } from "@tabler/icons-react";
import { Button } from "@kandev/ui/button";
import { Input } from "@kandev/ui/input";
import { Card, CardContent, CardHeader, CardTitle } from "@kandev/ui/card";
import { Select, SelectContent, SelectItem, SelectTrigger, SelectValue } from "@kandev/ui/select";
import { toast } from "@/lib/toast/sonner";
import { useAppStore } from "@/components/state-provider";
import { selectOfficeAgentProfiles } from "@/lib/state/slices/office/selectors";
import { updateRoutine, runRoutine } from "@/lib/api/domains/office-api";
import type {
  Routine,
  RoutineStatus,
  RoutineTrigger,
  UpdateRoutinePatch,
} from "@/lib/state/slices/office/types";
import { timeAgo } from "@/lib/utils/time";
import { useOfficeTopbar } from "../../components/office-topbar-context";
import { isRoutineFiring } from "../../lib/routine-status";
import { routineNotFiringMessage } from "../../lib/routine-not-firing";
import { ScheduleStateBadge, UnarmedScheduleHint } from "../schedule-state-badge";
import { coerceCatchUpMax } from "../../lib/catch-up-max";
import { DetailGeneralCard, DetailRunBehaviorCard, Field } from "./routine-detail-general-card";
import type { DraftState } from "./routine-detail-types";
import { useTranslation } from "react-i18next";
import type { TFunction } from "i18next";
import {
  reconcileCronTrigger,
  retainedCronSchedule,
  validateScheduleDraft,
  type CronReconcileOutcome,
  type ScheduleDraftIssue,
} from "./cron-reconcile";

// Lift the form state out of the component so the file stays under the
// 100-line per-function ceiling and the helpers can render typed slices
// of the draft without re-deriving every field on each call.
const ROUTINE_STATUSES: RoutineStatus[] = ["active", "paused", "archived"];

function normalizeDraftStatus(status: string): RoutineStatus | undefined {
  return (ROUTINE_STATUSES as string[]).includes(status) ? (status as RoutineStatus) : undefined;
}

function pickTriggerKind(triggers: RoutineTrigger[]): "cron" | "webhook" {
  const cron = triggers.find((t) => t.kind === "cron");
  if (cron) return "cron";
  const webhook = triggers.find((t) => t.kind === "webhook");
  if (webhook) return "webhook";
  return "cron";
}

function buildDraft(routine: Routine, triggers: RoutineTrigger[]): DraftState {
  const cron = triggers.find((t) => t.kind === "cron");
  const triggerKind = pickTriggerKind(triggers);
  return {
    name: routine.name,
    description: routine.description ?? "",
    status: normalizeDraftStatus(routine.status),
    assigneeAgentProfileId: routine.assigneeAgentProfileId ?? "",
    concurrencyPolicy: routine.concurrencyPolicy ?? "coalesce_if_active",
    catchUpPolicy: routine.catchUpPolicy ?? "summarize_missed",
    catchUpMax: String(coerceCatchUpMax(routine.catchUpMax)),
    triggerKind,
    cronExpression: cron?.cronExpression ?? "",
    timezone: cron?.timezone ?? "UTC",
  };
}

function buildUpdatePatch(draft: DraftState): UpdateRoutinePatch {
  return {
    name: draft.name,
    description: draft.description,
    status: draft.status,
    assigneeAgentProfileId: draft.assigneeAgentProfileId,
    concurrencyPolicy: draft.concurrencyPolicy,
    catchUpPolicy: draft.catchUpPolicy,
    catchUpMax: coerceCatchUpMax(draft.catchUpMax),
  };
}

function describeCronOutcome(
  outcome: CronReconcileOutcome,
  t: TFunction,
): { toastKind: "success" | "error"; message: string; refresh: boolean } {
  if (outcome.kind === "invalid") {
    return { toastKind: "error", message: t("office:routineScheduleNotSaved"), refresh: false };
  }
  if (outcome.kind === "unchanged") {
    return { toastKind: "success", message: t("office:routineSaved"), refresh: true };
  }
  if (outcome.kind === "success") {
    return outcome.triggers === null
      ? {
          toastKind: "success",
          message: t("office:routineSavedScheduleMayBeStale"),
          refresh: false,
        }
      : { toastKind: "success", message: t("office:routineSaved"), refresh: true };
  }
  if (outcome.triggers === null) {
    return { toastKind: "error", message: t("office:routineScheduleFateUnknown"), refresh: false };
  }
  if (outcome.kind === "create-failed") {
    return {
      toastKind: "error",
      message: t("office:routineSavedScheduleChangeFailed", { error: outcome.message }),
      refresh: false,
    };
  }
  const count = outcome.triggers.filter((trigger) => trigger.kind === "cron").length;
  return {
    toastKind: "error",
    message: t("office:routineSavedScheduleDeleteFailed", { error: outcome.message, count }),
    refresh: false,
  };
}

type RoutineDetailActionsArgs = {
  routine: Routine;
  draft: DraftState;
  triggers: RoutineTrigger[] | null;
  setDraft: Dispatch<SetStateAction<DraftState>>;
  setTriggers: Dispatch<SetStateAction<RoutineTrigger[] | null>>;
  setSaving: Dispatch<SetStateAction<boolean>>;
  setScheduleIssue: Dispatch<SetStateAction<ScheduleDraftIssue | null>>;
  router: ReturnType<typeof useRouter>;
  t: TFunction;
};

function useRoutineDetailActions({
  routine,
  draft,
  triggers,
  setDraft,
  setTriggers,
  setSaving,
  setScheduleIssue,
  router,
  t,
}: RoutineDetailActionsArgs) {
  const pendingRef = useRef(false);
  const handleSave = useCallback(async () => {
    if (pendingRef.current) return;
    if (triggers === null) {
      toast.error(t("office:routineScheduleFateUnknown"));
      return;
    }
    const issue = validateScheduleDraft(draft, triggers);
    if (issue) {
      setScheduleIssue(issue);
      toast.error(t("office:routineScheduleNotSaved"));
      return;
    }
    setScheduleIssue(null);
    pendingRef.current = true;
    setSaving(true);
    try {
      await updateRoutine(routine.id, buildUpdatePatch(draft));
    } catch (err) {
      toast.error(err instanceof Error ? err.message : t("office:failedToSaveRoutine"));
      setSaving(false);
      return;
    }

    try {
      const outcome = await reconcileCronTrigger(routine.id, draft, triggers);
      if (
        outcome.kind === "success" ||
        outcome.kind === "create-failed" ||
        outcome.kind === "delete-failed"
      ) {
        setTriggers(outcome.triggers);
      }
      const result = describeCronOutcome(outcome, t);
      if (result.toastKind === "success") {
        toast.success(result.message);
      } else {
        toast.error(result.message);
      }
      if (result.refresh) router.refresh();
    } catch (err) {
      // reconcileCronTrigger is designed to always resolve (every internal
      // call is its own try/catch) rather than throw, but nothing enforces
      // that contract. Catching here — not just the `finally` below — keeps
      // a future violation from becoming an unhandled rejection out of an
      // unawaited click handler on top of a stuck Save button.
      toast.error(err instanceof Error ? err.message : t("office:failedToSaveRoutine"));
    } finally {
      pendingRef.current = false;
      setSaving(false);
    }
  }, [routine.id, draft, triggers, router, t]);

  const handlePause = useCallback(async () => {
    if (pendingRef.current) return;
    pendingRef.current = true;
    setSaving(true);
    try {
      await updateRoutine(routine.id, { status: "paused" });
      setDraft((current) => ({ ...current, status: "paused" }));
      setScheduleIssue(null);
      toast.success(t("office:routinePaused"));
    } catch (err) {
      toast.error(err instanceof Error ? err.message : t("office:failedToSaveRoutine"));
    } finally {
      pendingRef.current = false;
      setSaving(false);
    }
  }, [routine.id, t]);

  return { handleSave, handlePause };
}

type RoutineDetailViewProps = {
  initialRoutine: Routine;
  initialTriggers: RoutineTrigger[];
};

function getRoutineNextRun(status: string, trigger: RoutineTrigger | undefined) {
  return isRoutineFiring(status) ? (trigger?.nextRunAt ?? null) : null;
}

export function RoutineDetailView({ initialRoutine, initialTriggers }: RoutineDetailViewProps) {
  const { t } = useTranslation();
  const router = useRouter();
  const agents = useAppStore(selectOfficeAgentProfiles);
  const { isMobile } = useResponsiveBreakpoint();
  const [routine] = useState(initialRoutine);
  const [triggers, setTriggers] = useState<RoutineTrigger[] | null>(initialTriggers);
  const [draft, setDraft] = useState<DraftState>(buildDraft(initialRoutine, initialTriggers));
  const [saving, setSaving] = useState(false);
  const [scheduleIssue, setScheduleIssue] = useState<ScheduleDraftIssue | null>(null);
  const update = useCallback((patch: Partial<DraftState>) => {
    setDraft((d) => ({ ...d, ...patch }));
    if (
      patch.triggerKind !== undefined ||
      patch.cronExpression !== undefined ||
      patch.timezone !== undefined
    ) {
      setScheduleIssue(null);
    }
  }, []);

  const cronTrigger = triggers?.find((t) => t.kind === "cron");
  const lastFired = cronTrigger?.lastFiredAt ?? null;
  const nextRunAt = getRoutineNextRun(draft.status ?? routine.status, cronTrigger);

  const { handleSave, handlePause } = useRoutineDetailActions({
    routine,
    draft,
    triggers,
    setDraft,
    setTriggers,
    setSaving,
    setScheduleIssue,
    router,
    t,
  });

  const handleRunNow = useCallback(async () => {
    try {
      await runRoutine(routine.id);
      toast.success(t("office:routineFired"));
    } catch (err) {
      toast.error(routineNotFiringMessage(err, t, "office:failedToRunRoutine"));
    }
  }, [routine.id]);

  const actions = <RoutineActions onRun={handleRunNow} onSave={handleSave} saving={saving} />;
  useOfficeTopbar({
    title: draft.name,
    parents: [{ label: t("office:routines"), href: "/office/routines" }],
    actions: isMobile ? undefined : actions,
  });

  return (
    <div className="p-6 space-y-6 max-w-3xl max-md:p-4">
      {isMobile && (
        <div className="flex flex-wrap gap-2 [&>button]:min-h-11 [&>button]:flex-1">{actions}</div>
      )}
      {scheduleIssue && (
        <ScheduleIssueBanner
          issue={scheduleIssue}
          retainedSchedule={triggers ? retainedCronSchedule(triggers) : null}
          paused={draft.status === "paused"}
          pauseDisabled={saving}
          onPause={handlePause}
        />
      )}
      <RoutineSavedOverview
        routine={routine}
        triggers={triggers}
        agents={agents}
        nextRunAt={nextRunAt}
      />
      <DetailGeneralCard draft={draft} update={update} agents={agents} />
      <DetailRunBehaviorCard draft={draft} update={update} />
      <DetailTriggerCard
        draft={draft}
        update={update}
        hasExistingWebhook={Boolean(triggers?.some((trigger) => trigger.kind === "webhook"))}
      />
      <DetailReadOnlyCard
        routine={routine}
        lastFiredAt={lastFired}
        nextRunAt={nextRunAt}
        onPause={handlePause}
        pauseDisabled={saving}
      />
    </div>
  );
}

function RoutineActions({
  onRun,
  onSave,
  saving,
}: {
  onRun: () => void;
  onSave: () => void;
  saving: boolean;
}) {
  const { t } = useTranslation();
  return (
    <>
      <Button
        size="sm"
        variant="outline"
        onClick={onRun}
        className="cursor-pointer md:max-lg:size-11 md:max-lg:p-0"
        title={t("office:runNow")}
      >
        <IconPlayerPlay className="size-4" />{" "}
        <span className="md:max-lg:sr-only">{t("office:runNow")}</span>
      </Button>
      <Button
        size="sm"
        onClick={onSave}
        disabled={saving}
        className="cursor-pointer md:max-lg:size-11 md:max-lg:p-0"
        title={t("common:save")}
      >
        <IconDeviceFloppy className="size-4" />
        <span className="md:max-lg:sr-only">
          {saving ? t("office:savingEllipsis") : t("common:save")}
        </span>
      </Button>
    </>
  );
}

function RoutineSavedOverview({
  routine,
  triggers,
  agents,
  nextRunAt,
}: {
  routine: Routine;
  triggers: RoutineTrigger[] | null;
  agents: Array<{ id: string; name: string }>;
  nextRunAt: string | null;
}) {
  const { t } = useTranslation();
  const assignee =
    agents.find((agent) => agent.id === routine.assigneeAgentProfileId)?.name ??
    t("office:unassigned");
  const status = savedRoutineStatus(routine.status, t);
  const schedule = savedRoutineSchedule(triggers, t);
  return (
    <div
      data-testid="routine-saved-overview"
      className="min-w-0 break-words rounded-lg border border-border bg-muted/20 p-3 text-sm leading-relaxed"
    >
      <div>{t("office:routineSavedOverview", { assignee, status, schedule })}</div>
      <div className="text-muted-foreground">
        {t("office:routineNextRun", {
          when: nextRunAt ? new Date(nextRunAt).toLocaleString() : "-",
        })}
      </div>
    </div>
  );
}

function savedRoutineStatus(status: string, t: TFunction): string {
  if (isRoutineFiring(status)) return t("office:routineEnabled");
  if (status === "paused") return t("office:routineStatusPaused");
  if (status === "archived") return t("office:routineStatusArchived");
  return status || t("common:unknown");
}

function savedRoutineSchedule(triggers: RoutineTrigger[] | null, t: TFunction): string {
  if (triggers === null) return t("common:unknown");
  const cron = triggers.find((trigger) => trigger.kind === "cron");
  if (cron) {
    if (!cron.cronExpression) return t("office:scheduleStateBroken");
    return `${cron.cronExpression} (${cron.timezone || "UTC"})`;
  }
  if (triggers.some((trigger) => trigger.kind === "webhook")) return t("office:webhook");
  return t("office:scheduleStateNoSchedule");
}

function ScheduleIssueBanner({
  issue,
  retainedSchedule,
  paused,
  pauseDisabled,
  onPause,
}: {
  issue: ScheduleDraftIssue;
  retainedSchedule: string | null;
  paused: boolean;
  pauseDisabled: boolean;
  onPause: () => void;
}) {
  const { t } = useTranslation();
  return (
    <div
      role="alert"
      data-testid="routine-schedule-retained"
      className="rounded-lg border border-amber-500/50 bg-amber-500/10 p-4 text-sm"
    >
      <p className="font-medium">
        {issue === "unsupported-kind"
          ? t("office:unsupportedTriggerKind")
          : t("office:scheduleExpressionRequired")}
      </p>
      {paused ? (
        <p className="mt-1 text-muted-foreground">{t("office:routineStatusPaused")}</p>
      ) : (
        retainedSchedule && (
          <p className="mt-1 text-muted-foreground">
            {t("office:scheduleStillActive", { schedule: retainedSchedule })}
          </p>
        )
      )}
      {!paused && (
        <Button
          size="sm"
          variant="outline"
          className="mt-3 cursor-pointer"
          disabled={pauseDisabled}
          onClick={onPause}
        >
          {t("office:pauseRoutine")}
        </Button>
      )}
    </div>
  );
}

function DetailTriggerCard({
  draft,
  update,
  hasExistingWebhook,
}: {
  draft: DraftState;
  update: (patch: Partial<DraftState>) => void;
  hasExistingWebhook: boolean;
}) {
  const { t } = useTranslation();
  return (
    <Card>
      <CardHeader>
        <CardTitle className="text-sm font-medium">{t("office:trigger")}</CardTitle>
      </CardHeader>
      <CardContent className="space-y-4">
        <div className="grid grid-cols-1 gap-4 sm:grid-cols-2">
          <Field label={t("office:kind")}>
            <Select
              value={draft.triggerKind}
              onValueChange={(v) => update({ triggerKind: v as DraftState["triggerKind"] })}
            >
              <SelectTrigger className="cursor-pointer" aria-label={t("office:triggerType")}>
                <SelectValue />
              </SelectTrigger>
              <SelectContent>
                <SelectItem value="cron" className="cursor-pointer">
                  {t("office:cron")}
                </SelectItem>
                <SelectItem
                  value="webhook"
                  className="cursor-pointer"
                  disabled={!hasExistingWebhook}
                >
                  {t("office:webhook")}
                </SelectItem>
              </SelectContent>
            </Select>
          </Field>
          {draft.triggerKind === "cron" && (
            <Field label={t("office:cronExpression")}>
              <Input
                value={draft.cronExpression}
                onChange={(e) => update({ cronExpression: e.target.value })}
                placeholder="*/5 * * * *"
                aria-label={t("office:cronExpression")}
              />
            </Field>
          )}
        </div>
        {draft.triggerKind === "cron" && (
          <Field label={t("office:timezone")}>
            <Input
              value={draft.timezone}
              onChange={(e) => update({ timezone: e.target.value })}
              placeholder="UTC"
              aria-label={t("office:timezone")}
            />
          </Field>
        )}
      </CardContent>
    </Card>
  );
}

function DetailReadOnlyCard({
  routine,
  lastFiredAt,
  nextRunAt,
  onPause,
  pauseDisabled,
}: {
  routine: Routine;
  lastFiredAt: string | null;
  nextRunAt: string | null;
  onPause: () => void;
  pauseDisabled: boolean;
}) {
  const { t } = useTranslation();
  const firing = Boolean(nextRunAt);
  return (
    <Card>
      <CardHeader>
        <CardTitle className="text-sm font-medium">{t("office:schedule")}</CardTitle>
      </CardHeader>
      <CardContent className="text-sm text-muted-foreground space-y-3">
        <div className="flex flex-wrap items-center gap-2">
          <ScheduleStateBadge routine={routine} />
          <UnarmedScheduleHint routine={routine} />
          {firing && (
            <Button
              size="sm"
              variant="outline"
              className="cursor-pointer max-md:min-h-11"
              disabled={pauseDisabled}
              onClick={onPause}
            >
              {t("office:pauseRoutine")}
            </Button>
          )}
        </div>
        {/* `{{when}}` carries a formatted timestamp, not a translated label. */}
        <div>
          {t("office:lastFired", { when: lastFiredAt ? timeAgo(lastFiredAt) : t("office:never") })}
        </div>
        <div>
          {t("office:nextFire", {
            when: nextRunAt ? new Date(nextRunAt).toLocaleString() : "-",
          })}
        </div>
      </CardContent>
    </Card>
  );
}
