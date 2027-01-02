"use client";

import { useCallback, useEffect, useMemo, useState } from "react";
import { IconPlug } from "@tabler/icons-react";
import { Button } from "@kandev/ui/button";
import { SettingsDialog } from "@/components/settings/settings-dialog";
import { useResponsiveBreakpoint } from "@/hooks/use-responsive-breakpoint";
import type { TaskGitCredentialsState } from "@/hooks/domains/github/use-task-git-credentials";
import type { GitHubStatus } from "@/lib/types/github";
import type { GitHubAutomationMethod } from "./github-auth-method-list";
import {
  GitHubConnectionFooter,
  GitHubConnectionSettingsForm,
  useConnectionSettingsDraft,
} from "./github-connection-settings-form";
import { useTranslation } from "react-i18next";
import { GitHubConnectionDraftContext } from "./github-connection-draft";
import { controlSizingClassName } from "@kandev/ui/control-sizing";

function methodForStatus(status: GitHubStatus): GitHubAutomationMethod {
  if (status.automation?.source === "github_app_installation") return "app";
  if (status.automation?.source === "gh_cli") return "cli";
  return "pat";
}

export function GitHubConnectionDialog({
  status,
  workspaceId,
  onSaved,
  taskAccess,
}: {
  status: GitHubStatus;
  workspaceId: string;
  onSaved: () => void;
  taskAccess: TaskGitCredentialsState;
}) {
  const { t } = useTranslation();
  const [open, setOpen] = useState(false);
  const [method, setMethod] = useState<GitHubAutomationMethod>(() => methodForStatus(status));
  const { isMobile } = useResponsiveBreakpoint();
  const connected = Boolean(status.automation);

  useEffect(() => {
    setOpen(false);
  }, [workspaceId]);

  const openChange = useCallback(
    (next: boolean) => {
      if (next) setMethod(methodForStatus(status));
      setOpen(next);
    },
    [status],
  );
  const trigger = (
    <Button
      type="button"
      variant={connected ? "outline" : "default"}
      className={controlSizingClassName("standard", "cursor-pointer")}
      aria-expanded={open}
      onClick={() => openChange(true)}
    >
      <IconPlug className="mr-2 h-4 w-4" />
      {connected ? t("github:changeConnection") : t("github:connectGithub")}
    </Button>
  );
  const formProps = {
    status,
    method,
    workspaceId,
    open,
    onMethodChange: setMethod,
    onSaved,
    onComplete: () => setOpen(false),
    taskAccess,
    isMobile,
  };
  const draft = useConnectionSettingsDraft(formProps);
  const appDraft = useMemo(() => new Map<string, unknown>(), [workspaceId, draft.host, open]);
  const body = (
    <GitHubConnectionDraftContext.Provider value={appDraft}>
      <GitHubConnectionSettingsForm {...formProps} draft={draft} />
    </GitHubConnectionDraftContext.Provider>
  );

  return (
    <>
      {trigger}
      <SettingsDialog
        open={open}
        onOpenChange={openChange}
        size="wide"
        title={connected ? t("github:changeGithubConnection") : t("github:connectGithub")}
        description={t("github:thisWorkspaceUsesOneCredentialFor")}
        contentTestId={isMobile ? "github-connection-mobile" : "github-connection-desktop"}
        bodyClassName="flex min-h-0 flex-col overflow-hidden p-0"
        footer={<GitHubConnectionFooter draft={draft} />}
      >
        {body}
      </SettingsDialog>
    </>
  );
}
