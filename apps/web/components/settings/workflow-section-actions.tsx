"use client";

import { IconDots, IconDownload, IconPlus, IconUpload } from "@tabler/icons-react";
import { useTranslation } from "react-i18next";
import { Button } from "@kandev/ui/button";
import {
  DropdownMenu,
  DropdownMenuContent,
  DropdownMenuItem,
  DropdownMenuTrigger,
} from "@kandev/ui/dropdown-menu";
import { WorkflowSyncButton } from "@/components/settings/workflow-sync-section";
import { settingsActionClassName } from "@/components/settings/settings-control";

type WorkflowSectionActionsProps = {
  onExport: () => void;
  onImport: () => void;
  onAdd: () => void;
  onGitHubSync: () => void;
};

// Add workflow stays prominent; import and export remain available in the secondary menu.
export function WorkflowSectionActions({
  onExport,
  onImport,
  onAdd,
  onGitHubSync,
}: WorkflowSectionActionsProps) {
  const { t } = useTranslation();
  return (
    <div className="flex flex-wrap gap-2 sm:justify-end">
      <WorkflowSyncButton onClick={onGitHubSync} />
      <DropdownMenu>
        <DropdownMenuTrigger asChild>
          <Button
            type="button"
            size="sm"
            variant="outline"
            className={settingsActionClassName("cursor-pointer")}
            aria-label={t("workflows:workflowActions")}
            data-testid="workflow-actions-menu-trigger"
          >
            <IconDots className="h-4 w-4" aria-hidden="true" />
          </Button>
        </DropdownMenuTrigger>
        <DropdownMenuContent align="end">
          <DropdownMenuItem onSelect={onExport} data-testid="workflow-action-export-all">
            <IconDownload className="h-4 w-4" aria-hidden="true" />
            {t("workflows:exportAll")}
          </DropdownMenuItem>
          <DropdownMenuItem onSelect={onImport} data-testid="workflow-action-import">
            <IconUpload className="h-4 w-4" aria-hidden="true" />
            {t("workflows:import")}
          </DropdownMenuItem>
        </DropdownMenuContent>
      </DropdownMenu>
      <Button
        type="button"
        size="sm"
        onClick={onAdd}
        className={settingsActionClassName("cursor-pointer")}
        data-testid="add-workflow-button"
      >
        <IconPlus className="h-4 w-4 mr-2" />
        {t("workflows:addWorkflow")}
      </Button>
    </div>
  );
}
