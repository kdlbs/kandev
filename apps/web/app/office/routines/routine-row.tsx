"use client";

import { Badge } from "@kandev/ui/badge";
import { Button } from "@kandev/ui/button";
import { Switch } from "@kandev/ui/switch";
import {
  DropdownMenu,
  DropdownMenuContent,
  DropdownMenuItem,
  DropdownMenuTrigger,
} from "@kandev/ui/dropdown-menu";
import {
  IconDots,
  IconPlayerPlay,
  IconTrash,
  IconPencil,
  IconChevronDown,
} from "@tabler/icons-react";
import Link from "@/components/routing/app-link";
import { Tooltip, TooltipContent, TooltipTrigger } from "@kandev/ui/tooltip";
import type { Routine, AgentProfile, RoutineTrigger } from "@/lib/state/slices/office/types";
import { timeAgo } from "@/lib/utils/time";
import { formatCompactDuration } from "@/lib/i18n/formats";
import type { TFunction } from "i18next";
import { useTranslation } from "react-i18next";
import { CONCURRENCY_POLICY_LABEL_KEYS } from "../lib/label-keys";
import { isRoutineFiring } from "../lib/routine-status";
import { ScheduleStateBadge, UnarmedScheduleHint } from "./schedule-state-badge";

/**
 * A routine's concurrency policy is a wire value; only its label is copy.
 * `?? policy` keeps an unknown value visible rather than blank.
 */
function concurrencyLabel(t: TFunction, policy: string): string {
  const key = CONCURRENCY_POLICY_LABEL_KEYS[policy];
  return key ? t(key) : policy;
}

/** A declared variable's wire value is `{ default: string }`; a bare string passes through unchanged. */
export function formatVariableValue(value: unknown): string {
  if (typeof value === "string") return value;
  if (value && typeof value === "object" && "default" in value) {
    const declaredDefault = (value as { default?: unknown }).default;
    if (typeof declaredDefault === "string") return declaredDefault;
  }
  return "";
}

/**
 * `task_template` is an unvalidated wire string decoded to `Record<string, unknown>`
 * (`parseOptionalJSONObject`); a non-string `title`/`description` must not reach a JSX
 * text node, so this coerces anything else to "" instead of casting.
 */
export function templateText(value: unknown): string {
  return typeof value === "string" ? value : "";
}

type RoutineRowProps = {
  routine: Routine;
  agents: AgentProfile[];
  triggers: RoutineTrigger[];
  expanded: boolean;
  onToggle: (id: string, active: boolean) => void;
  onRunNow: (id: string) => void;
  onDelete: (id: string) => void;
  onClick: (id: string) => void;
};

// nextFireText returns a human "next fire in <relative>" string for the
// closest cron trigger, or "" when no cron trigger has a known next
// fire (manual routines, disabled triggers, fresh-create with no
// next_run_at yet). Empty string lets the caller skip rendering.
function nextFireText(t: TFunction, triggers: RoutineTrigger[]): string {
  const cron = triggers
    .filter((t) => t.kind === "cron" && t.enabled && t.nextRunAt)
    .map((t) => new Date(t.nextRunAt as string).getTime())
    .filter((ms) => !Number.isNaN(ms))
    .sort((a, b) => a - b);
  if (cron.length === 0) return "";
  const ms = cron[0] - Date.now();
  if (ms <= 0) return t("office:firesNow");
  if (ms < 60_000) return `<${formatCompactDuration(1, "minute")}`;
  if (ms < 3_600_000) return formatCompactDuration(Math.round(ms / 60_000), "minute");
  if (ms < 86_400_000) return formatCompactDuration(Math.round(ms / 3_600_000), "hour");
  return formatCompactDuration(Math.round(ms / 86_400_000), "day");
}

export function RoutineRow({
  routine,
  agents,
  triggers,
  expanded,
  onToggle,
  onRunNow,
  onDelete,
  onClick,
}: RoutineRowProps) {
  const { t } = useTranslation();
  const assignee = agents.find((a) => a.id === routine.assigneeAgentProfileId);
  const isActive = isRoutineFiring(routine.status);
  const rawTemplate = routine.taskTemplate as Record<string, unknown> | undefined;
  const template = {
    title: templateText(rawTemplate?.title),
    description: templateText(rawTemplate?.description),
  };
  const cronTrigger = triggers.find((t) => t.kind === "cron");
  const nextFire = isActive ? nextFireText(t, triggers) : "";

  return (
    <div>
      <div
        data-testid={`routine-row-${routine.id}`}
        className="flex flex-col gap-3 px-4 py-2.5 hover:bg-accent/50 transition-colors cursor-pointer sm:flex-row sm:items-start"
        onClick={() => onClick(routine.id)}
      >
        <IconChevronDown
          className={`h-4 w-4 text-muted-foreground shrink-0 transition-transform ${expanded ? "" : "-rotate-90"}`}
        />
        <div className="flex min-w-0 flex-1 flex-col">
          <Link
            href={`/office/routines/${routine.id}`}
            className="block break-words text-sm font-medium cursor-pointer hover:underline sm:truncate"
            onClick={(e) => e.stopPropagation()}
          >
            {routine.name}
          </Link>
          <div className="flex flex-wrap items-center gap-x-2 gap-y-0.5 mt-0.5 text-xs text-muted-foreground">
            {assignee && <span>{assignee.name}</span>}
            {cronTrigger?.cronExpression && (
              <span className="break-all font-mono">{cronTrigger.cronExpression}</span>
            )}
            {nextFire && <span>{t("office:nextIn", { when: nextFire })}</span>}
            <span>{routine.lastRunAt ? timeAgo(routine.lastRunAt) : t("office:neverRun")}</span>
            <span>{concurrencyLabel(t, routine.concurrencyPolicy)}</span>
          </div>
          <div className="flex flex-wrap items-center gap-2 mt-1">
            <Badge variant={isActive ? "default" : "secondary"}>
              {isActive ? t("office:on") : t("office:off")}
            </Badge>
            <ScheduleStateBadge routine={routine} />
            <UnarmedScheduleHint routine={routine} />
          </div>
        </div>
        <div className="flex shrink-0 items-center gap-3 pt-0.5">
          <Switch
            checked={isActive}
            onCheckedChange={(checked) => {
              onToggle(routine.id, checked);
            }}
            onClick={(e) => e.stopPropagation()}
            className="cursor-pointer max-md:min-h-11 max-md:min-w-11"
            aria-label={t("office:toggleRoutine", { name: routine.name })}
          />
          <Tooltip>
            <TooltipTrigger asChild>
              <Button
                asChild
                variant="ghost"
                size="icon"
                className="cursor-pointer max-md:min-h-11 max-md:min-w-11"
                onClick={(e) => e.stopPropagation()}
                aria-label={t("office:editRoutine")}
              >
                <Link href={`/office/routines/${routine.id}`}>
                  <IconPencil className="h-4 w-4" aria-hidden="true" />
                </Link>
              </Button>
            </TooltipTrigger>
            <TooltipContent>{t("office:editRoutine")}</TooltipContent>
          </Tooltip>
          <RoutineActions
            onRunNow={() => onRunNow(routine.id)}
            onDelete={() => onDelete(routine.id)}
          />
        </div>
      </div>
      {expanded && (
        <RoutineExpandedDetail routine={routine} assignee={assignee} template={template} />
      )}
    </div>
  );
}

function RoutineActions({ onRunNow, onDelete }: { onRunNow: () => void; onDelete: () => void }) {
  const { t } = useTranslation();
  return (
    <DropdownMenu>
      <Tooltip>
        <TooltipTrigger asChild>
          <DropdownMenuTrigger asChild>
            <Button
              variant="ghost"
              size="icon"
              className="cursor-pointer max-md:min-h-11 max-md:min-w-11"
              onClick={(e) => e.stopPropagation()}
              aria-label={t("office:actions")}
            >
              <IconDots className="h-4 w-4" aria-hidden="true" />
            </Button>
          </DropdownMenuTrigger>
        </TooltipTrigger>
        <TooltipContent>{t("office:actions")}</TooltipContent>
      </Tooltip>
      <DropdownMenuContent align="end">
        <DropdownMenuItem
          data-testid="routine-run-now"
          className="cursor-pointer"
          onClick={(e) => {
            e.stopPropagation();
            onRunNow();
          }}
        >
          <IconPlayerPlay className="h-4 w-4 mr-2" /> {t("office:runNowTitleCase")}
        </DropdownMenuItem>
        <DropdownMenuItem
          className="text-red-600 cursor-pointer"
          onClick={(e) => {
            e.stopPropagation();
            onDelete();
          }}
        >
          <IconTrash className="h-4 w-4 mr-2" /> {t("office:delete")}
        </DropdownMenuItem>
      </DropdownMenuContent>
    </DropdownMenu>
  );
}

function RoutineExpandedDetail({
  routine,
  assignee,
  template,
}: {
  routine: Routine;
  assignee: AgentProfile | undefined;
  template: { title: string; description: string };
}) {
  const { t } = useTranslation();
  return (
    <div className="px-4 pb-3 pt-1 ml-7 border-t border-border/50 space-y-2 text-sm">
      {routine.description && (
        <DetailField label={t("office:description")} value={routine.description} />
      )}
      {template.title && <DetailField label={t("office:taskTitle")} value={template.title} />}
      {template.description && (
        <DetailField label={t("office:taskDescription")} value={template.description} />
      )}
      <DetailField label={t("office:assignee")} value={assignee?.name ?? t("office:unassigned")} />
      <DetailField
        label={t("office:lastRun")}
        value={routine.lastRunAt ? timeAgo(routine.lastRunAt) : t("office:lastRunNever")}
      />
      <DetailField
        label={t("office:concurrency")}
        value={concurrencyLabel(t, routine.concurrencyPolicy)}
      />
      {routine.variables && Object.keys(routine.variables).length > 0 && (
        <div>
          <span className="text-xs font-medium text-muted-foreground">{t("office:variables")}</span>
          <div className="mt-1 space-y-0.5">
            {Object.entries(routine.variables).map(([key, val]) => (
              <div key={key} className="text-xs font-mono text-muted-foreground">
                {key}: {formatVariableValue(val)}
              </div>
            ))}
          </div>
        </div>
      )}
    </div>
  );
}

function DetailField({ label, value }: { label: string; value: string }) {
  return (
    <div className="flex gap-2">
      <span className="text-xs font-medium text-muted-foreground w-28 shrink-0">{label}</span>
      <span className="text-xs">{value}</span>
    </div>
  );
}
