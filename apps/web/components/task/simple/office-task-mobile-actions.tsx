"use client";

import { IconDots } from "@tabler/icons-react";
import { Button } from "@kandev/ui/button";
import {
  DropdownMenu,
  DropdownMenuContent,
  DropdownMenuItem,
  DropdownMenuTrigger,
} from "@kandev/ui/dropdown-menu";
import TaskLink from "@/components/routing/task-link";
import { useTranslation } from "react-i18next";

export function OfficeTaskMobileActions({
  taskId,
  onToggleAdvanced,
}: {
  taskId: string;
  onToggleAdvanced?: () => void;
}) {
  const { t } = useTranslation();
  return (
    <DropdownMenu>
      <DropdownMenuTrigger asChild>
        <Button
          type="button"
          variant="ghost"
          size="icon"
          className="size-11 cursor-pointer"
          aria-label={t("common:showMoreActions")}
          data-testid="office-task-advanced-actions"
        >
          <IconDots className="size-4" />
        </Button>
      </DropdownMenuTrigger>
      <DropdownMenuContent align="end">
        {onToggleAdvanced && (
          <DropdownMenuItem className="min-h-11 cursor-pointer" onSelect={onToggleAdvanced}>
            {t("office:advanced")}
          </DropdownMenuItem>
        )}
        <DropdownMenuItem asChild className="min-h-11 cursor-pointer">
          <TaskLink taskId={taskId}>{t("task:openInAdvancedView")}</TaskLink>
        </DropdownMenuItem>
      </DropdownMenuContent>
    </DropdownMenu>
  );
}
