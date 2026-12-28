"use client";

import { useState } from "react";
import { IconChevronLeft, IconCopy, IconExternalLink, IconX } from "@tabler/icons-react";
import { Badge } from "@kandev/ui/badge";
import { Button } from "@kandev/ui/button";
import {
  Drawer,
  DrawerClose,
  DrawerContent,
  DrawerHeader,
  DrawerTitle,
  DrawerTrigger,
} from "@kandev/ui/drawer";
import { useTranslation } from "react-i18next";
import { useRouter } from "@/lib/routing/client-router";
import type { Task } from "@/app/office/tasks/[id]/types";
import type { TreeHold } from "@/lib/api/domains/tree-api";
import { normalizeTaskStatus } from "@/lib/api/domains/office-task-normalize";
import { copyToClipboard } from "@/lib/utils/copy-to-clipboard";
import { STATUS_LABEL_KEYS } from "@/app/office/lib/label-keys";
import { TaskProperties } from "./task-properties";
import { StatusIcon } from "@/app/office/tasks/[id]/status-icon";
import Link from "@/components/routing/app-link";
import { PendingApprovalBadge } from "./components/pending-approval-badge";
import { QuorumStatusBadge } from "./components/quorum-status-badge";

type OfficeTaskDetailHeaderProps = {
  task: Task;
  isMobile: boolean;
  touchSized: boolean;
  surface: "page" | "peek";
  onClose?: () => void;
};

export function OfficeTaskDetailHeader({
  task,
  isMobile,
  touchSized,
  surface,
  onClose,
}: OfficeTaskDetailHeaderProps) {
  const router = useRouter();
  const close = () => {
    if (onClose) onClose();
    else router.push("/office/tasks");
  };

  if (surface !== "peek" && !isMobile && !onClose) return null;

  return (
    <header className="min-w-0 shrink-0 bg-background px-4 py-2 md:px-6">
      {surface === "peek" ? (
        <PeekHeader task={task} onClose={close} touchSized={touchSized} />
      ) : (
        <BackToTasksHeader touchSized={touchSized} onClose={close} />
      )}
    </header>
  );
}

type OfficeTaskDetailMetadataProps = {
  task: Task;
  activeHold: TreeHold | null;
  isMobile: boolean;
  touchSized: boolean;
  surface: "page" | "peek";
};

export function OfficeTaskDetailMetadata({
  task,
  activeHold,
  isMobile,
  touchSized,
  surface,
}: OfficeTaskDetailMetadataProps) {
  const { t } = useTranslation();
  const compact = isMobile || surface === "peek";
  const identifier = surface === "page" ? task.identifier : "";

  if (!compact && !identifier && !activeHold) return null;

  return (
    <div className="mt-1 space-y-1" data-testid="office-task-status-summary">
      <div className="flex min-w-0 flex-wrap items-center gap-2">
        {compact && (
          <span className="inline-flex min-w-0 items-center gap-1.5 text-sm font-medium">
            <StatusIcon status={task.status} />
            {t(STATUS_LABEL_KEYS[normalizeTaskStatus(task.status)])}
          </span>
        )}
        {identifier && (
          <TaskIdentifier identifier={identifier} copy={!compact} touchSized={touchSized} />
        )}
        {compact && task.projectName && (
          <Badge variant="outline" className="max-w-[40%] truncate">
            {task.projectName}
          </Badge>
        )}
        {activeHold && (
          <ResponsiveBadge touchSized={touchSized}>
            {t(activeHold.mode === "pause" ? "task:paused" : "task:cancelledTree")}
          </ResponsiveBadge>
        )}
        {compact && <TaskPropertiesDrawer task={task} touchSized={touchSized} />}
      </div>
      {compact && (
        <div className="flex min-w-0 flex-wrap items-center gap-1 empty:hidden [&_[data-testid=pending-approval-badge]]:max-w-full [&_[data-testid=pending-approval-badge]]:whitespace-normal [&_[data-testid=quorum-status-badge]]:max-w-full [&_[data-testid=quorum-status-badge]]:whitespace-normal">
          <QuorumStatusBadge task={task} />
          <PendingApprovalBadge task={task} />
        </div>
      )}
    </div>
  );
}

function TaskIdentifier({
  identifier,
  copy,
  touchSized,
}: {
  identifier: string;
  copy: boolean;
  touchSized: boolean;
}) {
  const { t } = useTranslation();
  return (
    <span className="inline-flex shrink-0 items-center gap-1 font-mono text-xs text-muted-foreground">
      {identifier}
      {copy && (
        <Button
          type="button"
          variant="ghost"
          size="icon"
          className={touchSized ? "size-11 cursor-pointer" : "size-7 cursor-pointer"}
          aria-label={t("task:copyIdentifier")}
          onClick={() => void copyToClipboard(identifier)}
        >
          <IconCopy className="size-4" aria-hidden="true" />
        </Button>
      )}
    </span>
  );
}

function PeekHeader({
  task,
  onClose,
  touchSized,
}: {
  task: Task;
  onClose: () => void;
  touchSized: boolean;
}) {
  const { t } = useTranslation();
  return (
    <div
      className="mb-2 flex min-h-8 min-w-0 items-center justify-between gap-3"
      data-testid="office-task-peek-header"
    >
      <span className="min-w-0 flex-1 truncate font-mono text-xs text-muted-foreground">
        {task.identifier}
      </span>
      <div className="flex shrink-0 items-center gap-1">
        <Link
          href={`/office/tasks/${encodeURIComponent(task.id)}`}
          data-testid="office-task-open-full"
          className={`inline-flex cursor-pointer items-center gap-1 rounded text-xs text-muted-foreground hover:bg-muted hover:text-foreground ${touchSized ? "min-h-11 px-3" : "min-h-7 px-2"}`}
        >
          <IconExternalLink className="size-3.5" />
          {t("common:openFullPage")}
        </Link>
        <Button
          type="button"
          variant="ghost"
          size="icon"
          className={`${touchSized ? "size-11" : "size-7"} cursor-pointer`}
          aria-label={t("common:close")}
          data-testid="office-task-peek-close"
          onClick={onClose}
        >
          <IconX className="size-4" />
        </Button>
      </div>
    </div>
  );
}

function BackToTasksHeader({ touchSized, onClose }: { touchSized: boolean; onClose: () => void }) {
  const { t } = useTranslation();
  return (
    <div className="flex min-h-10 items-center" data-testid="office-task-page-header">
      <Button
        type="button"
        variant="ghost"
        className={`cursor-pointer px-2 ${touchSized ? "min-h-11" : ""}`}
        onClick={onClose}
      >
        <IconChevronLeft className="mr-1 size-4" />
        {t("office:backToTasks")}
      </Button>
    </div>
  );
}

function TaskPropertiesDrawer({ task, touchSized }: { task: Task; touchSized: boolean }) {
  const { t } = useTranslation();
  const [open, setOpen] = useState(false);
  return (
    <Drawer open={open} onOpenChange={setOpen}>
      <DrawerTrigger asChild>
        <Button
          type="button"
          variant="outline"
          className={`ml-auto shrink-0 cursor-pointer whitespace-nowrap px-3 ${touchSized ? "min-h-11" : "h-7 min-h-7 text-xs"}`}
          data-testid="office-task-properties-trigger"
        >
          {t("task:properties")}
        </Button>
      </DrawerTrigger>
      <DrawerContent
        aria-describedby={undefined}
        className="flex max-h-[85dvh] flex-col overflow-hidden pb-[max(1rem,env(safe-area-inset-bottom))]"
        data-testid="office-task-properties-sheet"
      >
        <DrawerHeader className="shrink-0 flex-row items-center justify-between px-4 py-2">
          <DrawerTitle>{t("task:properties")}</DrawerTitle>
          <DrawerClose asChild>
            <Button
              type="button"
              variant="ghost"
              size="icon"
              aria-label={t("common:close")}
              className={
                touchSized ? "size-11 shrink-0 cursor-pointer" : "size-7 shrink-0 cursor-pointer"
              }
            >
              <IconX className="size-4" aria-hidden="true" />
            </Button>
          </DrawerClose>
        </DrawerHeader>
        <div className="min-h-0 flex-1 overflow-y-auto overscroll-contain px-4">
          <TaskProperties task={task} touchSized />
        </div>
      </DrawerContent>
    </Drawer>
  );
}

function ResponsiveBadge({ touchSized, children }: { touchSized: boolean; children: string }) {
  return (
    <Badge
      variant="outline"
      className={touchSized ? "max-w-full whitespace-normal break-words" : ""}
    >
      {children}
    </Badge>
  );
}
