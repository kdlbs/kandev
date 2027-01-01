"use client";

import { useState } from "react";
import { useTranslation } from "react-i18next";
import { IconChevronDown } from "@tabler/icons-react";
import { Button } from "@kandev/ui/button";
import { Collapsible, CollapsibleContent, CollapsibleTrigger } from "@kandev/ui/collapsible";
import { Label } from "@kandev/ui/label";
import { Switch } from "@kandev/ui/switch";
import { useResponsiveBreakpoint } from "@/hooks/use-responsive-breakpoint";
import type { Workflow } from "@/lib/types/http";
import { isWorkflowFieldDirty } from "./workflow-dirty-state";

export function WorkflowAdvancedSettings({
  workflow,
  savedWorkflow,
  readOnly,
  onUpdate,
}: {
  workflow: Workflow;
  savedWorkflow?: Workflow;
  readOnly: boolean;
  onUpdate: (autoApproveForkCI: boolean) => void;
}) {
  const { t } = useTranslation();
  const { isFinePointer, isMobile } = useResponsiveBreakpoint();
  const [open, setOpen] = useState(false);
  const touchTarget = isMobile || !isFinePointer;
  const rowHeight = touchTarget ? "min-h-11" : "min-h-7";
  const switchTarget = touchTarget ? "h-11 w-11" : "h-7 w-7";
  const switchId = `workflow-auto-approve-fork-ci-${workflow.id}`;
  const enabled = Boolean(workflow.auto_approve_fork_ci);

  return (
    <Collapsible open={open} onOpenChange={setOpen} className="min-w-0">
      <CollapsibleTrigger asChild>
        <Button
          type="button"
          variant="ghost"
          data-testid="workflow-advanced-settings-trigger"
          aria-label={t("workflows:advancedSettings")}
          className={`w-full cursor-pointer justify-between px-1 text-xs text-muted-foreground ${rowHeight}`}
        >
          {t("workflows:advancedSettings")}
          <IconChevronDown
            aria-hidden="true"
            className={`h-3.5 w-3.5 transition-transform ${open ? "rotate-180" : ""}`}
          />
        </Button>
      </CollapsibleTrigger>
      <CollapsibleContent className="min-w-0">
        <div className={`flex items-center justify-between gap-3 px-1 ${rowHeight}`}>
          <div className="flex min-w-0 flex-1 flex-col">
            <Label htmlFor={switchId} className="cursor-pointer text-xs leading-5">
              {t("workflows:autoApproveForkCI")}
            </Label>
            <span className="max-w-full text-[11px] leading-4 text-muted-foreground">
              {t("workflows:autoApproveForkCIHelp")}
            </span>
          </div>
          <label
            htmlFor={switchId}
            data-testid="workflow-auto-approve-fork-ci-target"
            className={`flex shrink-0 cursor-pointer items-center justify-center ${switchTarget}`}
          >
            <Switch
              id={switchId}
              data-testid="workflow-auto-approve-fork-ci"
              aria-label={t("workflows:autoApproveForkCI")}
              checked={enabled}
              disabled={readOnly}
              onCheckedChange={onUpdate}
              data-settings-dirty={isWorkflowFieldDirty(
                workflow,
                savedWorkflow,
                "auto_approve_fork_ci",
              )}
            />
          </label>
        </div>
      </CollapsibleContent>
    </Collapsible>
  );
}
