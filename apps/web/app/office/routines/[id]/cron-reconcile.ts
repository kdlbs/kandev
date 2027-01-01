import {
  createRoutineTrigger,
  deleteRoutineTrigger,
  listRoutineTriggers,
} from "@/lib/api/domains/office-api";
import type { RoutineTrigger } from "@/lib/state/slices/office/types";

export type CronDraft = {
  triggerKind: string;
  cronExpression: string;
  timezone: string;
};

export type CronReconcileOutcome =
  | { kind: "unchanged" }
  | { kind: "invalid" }
  | { kind: "success"; triggers: RoutineTrigger[] | null }
  | { kind: "create-failed"; message: string; triggers: RoutineTrigger[] | null }
  | { kind: "delete-failed"; message: string; triggers: RoutineTrigger[] | null };

function effectiveTimezone(timezone: string | undefined): string {
  const trimmed = timezone?.trim();
  return trimmed ? trimmed : "UTC";
}

function cronMatches(existing: RoutineTrigger, cronExpression: string, timezone: string): boolean {
  return (
    existing.cronExpression === cronExpression &&
    effectiveTimezone(existing.timezone) === effectiveTimezone(timezone)
  );
}

async function relistOrNull(routineId: string): Promise<RoutineTrigger[] | null> {
  try {
    const res = await listRoutineTriggers(routineId);
    return res.triggers;
  } catch {
    return null;
  }
}

function errorMessage(err: unknown): string {
  return err instanceof Error ? err.message : String(err);
}

/**
 * Reconciles the routine's cron trigger with the draft's expression, timezone,
 * and kind. Creates the replacement trigger before deleting the old one, and
 * always re-lists from the server afterward rather than splicing the local
 * array, per docs/specs/office/system-design/routine-wire-contract.md.
 */
export async function reconcileCronTrigger(
  routineId: string,
  draft: CronDraft,
  triggers: RoutineTrigger[],
): Promise<CronReconcileOutcome> {
  const existing = triggers.find((t) => t.kind === "cron") ?? null;
  if (draft.triggerKind !== "cron") {
    return existing ? { kind: "invalid" } : { kind: "unchanged" };
  }
  const cronExpression = draft.cronExpression.trim();
  if (!cronExpression) {
    return existing ? { kind: "invalid" } : { kind: "unchanged" };
  }
  if (existing && cronMatches(existing, cronExpression, draft.timezone)) {
    return { kind: "unchanged" };
  }

  try {
    await createRoutineTrigger(routineId, {
      kind: "cron",
      cronExpression,
      timezone: draft.timezone,
    });
  } catch (err) {
    return {
      kind: "create-failed",
      message: errorMessage(err),
      triggers: await relistOrNull(routineId),
    };
  }

  if (existing) {
    try {
      await deleteRoutineTrigger(existing.id);
    } catch (err) {
      return {
        kind: "delete-failed",
        message: errorMessage(err),
        triggers: await relistOrNull(routineId),
      };
    }
  }

  return { kind: "success", triggers: await relistOrNull(routineId) };
}

export type ScheduleDraftIssue = "unsupported-kind" | "missing-expression";

/**
 * Validates the schedule intent before any routine or trigger mutation.
 * A blank expression is only invalid when it would replace an existing cron
 * schedule; a routine with no schedule may still save unrelated edits.
 */
export function validateScheduleDraft(
  draft: CronDraft,
  triggers: RoutineTrigger[],
): ScheduleDraftIssue | null {
  const existingCron = triggers.find((trigger) => trigger.kind === "cron") ?? null;
  const existingWebhook = triggers.find((trigger) => trigger.kind === "webhook") ?? null;

  if (existingCron && draft.triggerKind !== "cron") {
    return "unsupported-kind";
  }
  if (existingWebhook && !existingCron && draft.triggerKind !== "webhook") {
    return "unsupported-kind";
  }
  if (draft.triggerKind === "webhook" && !existingWebhook) {
    return "unsupported-kind";
  }
  if (
    draft.triggerKind === "cron" &&
    (existingCron || existingWebhook) &&
    !draft.cronExpression.trim()
  ) {
    return "missing-expression";
  }
  return null;
}

export function retainedCronSchedule(triggers: RoutineTrigger[]): string | null {
  const cron = triggers.find((trigger) => trigger.kind === "cron");
  if (!cron) return null;
  const timezone = effectiveTimezone(cron.timezone);
  return `${cron.cronExpression} (${timezone})`;
}
