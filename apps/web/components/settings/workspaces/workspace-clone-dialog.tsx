"use client";

import { useTranslation } from "react-i18next";
import { Button } from "@kandev/ui/button";
import { Input } from "@kandev/ui/input";
import { Label } from "@kandev/ui/label";
import { SettingsDialog } from "@/components/settings/settings-dialog";
import { SettingsOperationError } from "@/components/settings/settings-error";
import {
  settingsActionClassName,
  settingsControlClassName,
} from "@/components/settings/settings-control";
import { useResponsiveBreakpoint } from "@/hooks/use-responsive-breakpoint";
import type { WorkspaceCloneFlow } from "@/hooks/domains/workspace/use-workspace-clone";

export function WorkspaceCloneDialog({ flow }: { flow: WorkspaceCloneFlow }) {
  const { t } = useTranslation();
  const { isMobile } = useResponsiveBreakpoint();
  const onOpenChange = (open: boolean) => {
    if (!open && !flow.pending) flow.close();
  };
  return (
    <SettingsDialog
      open={Boolean(flow.source)}
      onOpenChange={onOpenChange}
      title={t("workspaces:cloneWorkspace")}
      description={t("workspaces:cloneDescription", { name: flow.source?.name ?? "" })}
      contentTestId={isMobile ? "workspace-clone-sheet" : "workspace-clone-dialog"}
      onCloseAutoFocus={flow.restoreFocus}
      error={flow.error ? <SettingsOperationError title={flow.error} /> : undefined}
      onSubmit={(event) => {
        event.preventDefault();
        void flow.submit();
      }}
      footer={
        <>
          <Button
            type="button"
            variant="outline"
            onClick={flow.close}
            disabled={flow.pending}
            className={settingsActionClassName("max-sm:min-h-12")}
          >
            {t("common:cancel")}
          </Button>
          <Button
            type="submit"
            disabled={flow.pending || !flow.name.trim()}
            className={settingsActionClassName("max-sm:min-h-12")}
          >
            {flow.pending ? t("workspaces:cloningWorkspace") : t("workspaces:cloneWorkspace")}
          </Button>
        </>
      }
    >
      <div className="space-y-4" aria-busy={flow.pending}>
        <div className="space-y-2">
          <Label htmlFor="clone-workspace-name">{t("workspaces:workspaceName")}</Label>
          <Input
            id="clone-workspace-name"
            value={flow.name}
            onChange={(event) => flow.setName(event.target.value)}
            required
            autoFocus
            disabled={flow.pending}
            className={settingsControlClassName()}
          />
        </div>
      </div>
    </SettingsDialog>
  );
}
