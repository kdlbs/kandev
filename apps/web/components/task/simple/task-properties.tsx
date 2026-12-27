"use client";

import { useEffect, useRef, useState } from "react";
import { Separator } from "@kandev/ui/separator";
import { formatRelativeTime } from "@/lib/utils";
import { getTreeCostSummary, type TreeCostSummary } from "@/lib/api/domains/tree-api";
import type { Task } from "@/app/office/tasks/[id]/types";
import { PropertyRow } from "./components/property-row";
import { StatusPicker } from "./components/status-picker";
import { PriorityPicker } from "./components/priority-picker";
import { LabelsPicker } from "./components/labels-picker";
import { AssigneePicker } from "./components/assignee-picker";
import { HumanAssigneePicker } from "./components/human-assignee-picker";
import { ProjectPicker } from "./components/project-picker";
import { ParentPicker } from "./components/parent-picker";
import { BlockersPicker } from "./components/blockers-picker";
import { ReviewersPicker } from "./components/reviewers-picker";
import { ApproversPicker } from "./components/approvers-picker";
import { PendingApprovalBadge } from "./components/pending-approval-badge";
import { QuorumStatusBadge } from "./components/quorum-status-badge";
import { useTranslation } from "react-i18next";
import { useAppStore } from "@/components/state-provider";
import { canShowHumanAssignee } from "@/lib/auth/human-assignee";
import { cn } from "@/lib/utils";
import { useTaskAssignees } from "@/hooks/domains/users/use-task-assignees";
import { useRestoreFocusWhenPickerHides } from "@/hooks/use-restore-focus-when-picker-hides";
import { shouldShowHumanAssignee } from "@/components/task/human-assignee-options";

type TaskPropertiesProps = {
  task: Task;
  touchSized?: boolean;
};

function formatDate(dateStr: string): string {
  return new Date(dateStr).toLocaleDateString(undefined, {
    month: "short",
    day: "numeric",
    year: "numeric",
  });
}

// formatCurrency converts subcents (hundredths of a cent — the office
// cost storage unit per docs/specs/office/requirements/costs.md) to a USD string.
function formatCurrency(subcents: number): string {
  return new Intl.NumberFormat(undefined, {
    style: "currency",
    currency: "USD",
  }).format(subcents / 10000);
}

function formatNumber(value: number): string {
  return new Intl.NumberFormat().format(value);
}

// A component rather than a module-level constant: `t()` at module scope
// resolves at import, before a locale is active, and never updates on a
// locale switch. See `check-module-scope-t.mjs`.
function NoneLabel() {
  const { t } = useTranslation();
  return <span className="text-muted-foreground">{t("task:none")}</span>;
}

// The human assignee row is only meaningful when there is an identity to
// assign to: with authentication disabled every visitor is the same anonymous
// user, so the control would offer a choice that cannot mean anything.
function HumanAssigneeRow({ task }: { task: Task }) {
  const { t } = useTranslation();
  const showHumanAssignee = useAppStore((s) => canShowHumanAssignee(s.auth));
  const currentUser = useAppStore((s) => s.auth.user);
  const { people, ready, nameFor, refresh } = useTaskAssignees(task.workspaceId, {
    enabled: showHumanAssignee,
    taskId: task.id,
  });
  const triggerRef = useRef<HTMLButtonElement | null>(null);
  const assignee = task.assigneeUserId ?? "";
  const show =
    showHumanAssignee &&
    Boolean(currentUser) &&
    shouldShowHumanAssignee({ assignee, ready, people, viewerId: currentUser?.id });
  useRestoreFocusWhenPickerHides(show, triggerRef);
  if (!show || !currentUser) return null;
  return (
    <PropertyRow label={t("task:assignedTo")} valueClassName="ml-auto">
      <HumanAssigneePicker
        task={task}
        people={people}
        ready={ready}
        nameFor={nameFor}
        refresh={refresh}
        triggerRef={triggerRef}
      />
    </PropertyRow>
  );
}

function IdentitySection({ task }: { task: Task }) {
  const { t } = useTranslation();
  return (
    <>
      <PropertyRow label={t("common:status")} alignStart>
        <div className="flex min-w-0 flex-col items-end gap-1">
          <StatusPicker task={task} />
          <QuorumStatusBadge task={task} />
          <PendingApprovalBadge task={task} />
        </div>
      </PropertyRow>
      <PropertyRow label={t("task:priority")} valueClassName="ml-auto">
        <PriorityPicker task={task} />
      </PropertyRow>
      <PropertyRow label={t("task:labels")} valueClassName="ml-auto" alignStart>
        <LabelsPicker task={task} />
      </PropertyRow>
      <PropertyRow label={t("task:assignee")} valueClassName="ml-auto">
        <AssigneePicker task={task} />
      </PropertyRow>
      <HumanAssigneeRow task={task} />
      <PropertyRow label={t("task:project")} valueClassName="ml-auto">
        <ProjectPicker task={task} />
      </PropertyRow>
      <PropertyRow label={t("task:parent")} valueClassName="ml-auto">
        <ParentPicker task={task} />
      </PropertyRow>
    </>
  );
}

function DependenciesSection({ task }: { task: Task }) {
  const { t } = useTranslation();
  return (
    <>
      <PropertyRow label={t("task:relatedBlockedBy")} valueClassName="ml-auto" alignStart>
        <BlockersPicker task={task} />
      </PropertyRow>
      <PropertyRow label={t("task:blocking")}>
        {task.blocking.length > 0 ? task.blocking.join(", ") : <NoneLabel />}
      </PropertyRow>
    </>
  );
}

function ReviewSection({ task }: { task: Task }) {
  const { t } = useTranslation();
  return (
    <>
      <PropertyRow label={t("task:reviewers")} valueClassName="ml-auto" alignStart>
        <ReviewersPicker task={task} />
      </PropertyRow>
      <PropertyRow label={t("task:approvers")} valueClassName="ml-auto" alignStart>
        <ApproversPicker task={task} />
      </PropertyRow>
      {task.requiresHumanApproval && <HumanApprovalRow task={task} />}
    </>
  );
}

function HumanApprovalRow({ task }: { task: Task }) {
  const { t } = useTranslation();
  const approved = task.decisions.some(
    (d) => d.deciderType === "user" && d.role === "approver" && d.decision === "approved",
  );
  return (
    <PropertyRow label={t("task:humanApproval")} valueClassName="ml-auto" alignStart>
      <span data-testid="human-approval-status">
        {t("task:you")} - {approved ? t("task:approvedLowercase") : t("task:pendingApproval")}
      </span>
    </PropertyRow>
  );
}

function TimelineSection({ task }: { task: Task }) {
  const { t } = useTranslation();
  const dateOrDash = (d?: string | null) =>
    d ? formatDate(d) : <span className="text-muted-foreground">--</span>;
  const orDash = (v?: string | null) => (v ? v : <span className="text-muted-foreground">--</span>);
  return (
    <>
      <PropertyRow label={t("task:createdBy")} testId="created-by-row">
        {orDash(task.createdBy)}
      </PropertyRow>
      <PropertyRow label={t("task:started")} testId="started-row">
        {dateOrDash(task.startedAt)}
      </PropertyRow>
      <PropertyRow label={t("task:completed")} testId="completed-row">
        {dateOrDash(task.completedAt)}
      </PropertyRow>
      <PropertyRow label={t("task:created")}>{formatDate(task.createdAt)}</PropertyRow>
      <PropertyRow label={t("task:updated")}>{formatRelativeTime(task.updatedAt)}</PropertyRow>
    </>
  );
}

function TreeCostSection({ task }: { task: Task }) {
  const { t } = useTranslation();
  const [summary, setSummary] = useState<TreeCostSummary | null>(null);

  useEffect(() => {
    let cancelled = false;
    if (task.children.length === 0) {
      return;
    }
    getTreeCostSummary(task.id)
      .then((res) => {
        if (!cancelled) setSummary(res);
      })
      .catch(() => {
        if (!cancelled) setSummary(null);
      });
    return () => {
      cancelled = true;
    };
  }, [task.id, task.children.length]);

  if (task.children.length === 0 || !summary) return null;

  return (
    <>
      <Separator className="my-2" />
      <PropertyRow label={t("task:treeCost")}>{formatCurrency(summary.cost_subcents)}</PropertyRow>
      <PropertyRow label={t("task:treeTasks")}>{summary.task_count}</PropertyRow>
      <PropertyRow label={t("task:inputTokens")}>{formatNumber(summary.tokens_in)}</PropertyRow>
      <PropertyRow label={t("task:cachedInput")}>
        {formatNumber(summary.tokens_cached_in)}
      </PropertyRow>
      <PropertyRow label={t("task:outputTokens")}>{formatNumber(summary.tokens_out)}</PropertyRow>
    </>
  );
}

export function TaskProperties({ task, touchSized = false }: TaskPropertiesProps) {
  return (
    <div
      className={cn(
        "space-y-0",
        touchSized &&
          "[&_button[data-testid$='picker-trigger']]:min-h-[44px] [&_button[role='option']]:min-h-[44px] [&_button[data-testid$='add-button']]:min-h-[44px]",
      )}
      data-office-task-properties=""
      data-testid="task-properties"
    >
      <IdentitySection task={task} />
      <Separator className="my-2" />
      <DependenciesSection task={task} />
      <Separator className="my-2" />
      <ReviewSection task={task} />
      <Separator className="my-2" />
      <TimelineSection task={task} />
      <TreeCostSection task={task} />
    </div>
  );
}
