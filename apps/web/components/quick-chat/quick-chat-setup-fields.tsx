"use client";

import { Button } from "@kandev/ui/button";
import { IconAlertTriangle, IconLoader2, IconSend2 } from "@tabler/icons-react";
import { useTouchDrawer } from "@/hooks/use-compact-task-chrome";
import { useResponsiveBreakpoint } from "@/hooks/use-responsive-breakpoint";
import { useTranslation } from "react-i18next";
import { useAgentProfileOptions } from "@/components/task-create-dialog-options";
import type { AgentProfileOption } from "@/lib/state/slices";
import type { Repository } from "@/lib/types/http";
import type { QuickChatSessionKind } from "@/lib/state/slices/ui/types";
import type { QuickChatSetupDraft } from "./use-quick-chat-setup-draft";
import { QuickChatAgentPicker } from "./quick-chat-agent-picker";

export type QuickChatSetupRepositoryState = {
  repositories: Repository[];
  canAddMore: boolean;
  addHint?: string;
  selectedRepositories: { repository_id: string; base_branch: string }[];
  hasIncompleteRepository: boolean;
  hasStaleRepository: boolean;
  rememberedSourcesInvalid: boolean;
  hasUnvalidatedBranch: boolean;
  onSelectionValidationChange: (rowKey: string, state: "checking" | "valid" | "invalid") => void;
  addRepository: (repositoryId: string) => void;
  removeRepository: (key: string) => void;
  handleRepositoryChange: (key: string, repositoryId: string) => void;
  handleBranchChange: (key: string, branch: string) => void;
};

export function QuickChatAgentField({
  triggerId,
  profiles,
  kind,
  draft,
  disabled,
  onDraftChange,
  compact = false,
}: {
  triggerId?: string;
  profiles: AgentProfileOption[];
  kind: QuickChatSessionKind;
  draft: QuickChatSetupDraft;
  disabled: boolean;
  onDraftChange: (patch: Partial<QuickChatSetupDraft>) => boolean | void;
  compact?: boolean;
}) {
  const { t } = useTranslation();
  const options = useAgentProfileOptions(
    profiles,
    kind === "config" ? "config_chat" : "quick_chat",
  );
  return (
    <section
      className={compact ? "min-w-0 flex-1" : "min-w-0 space-y-2"}
      aria-labelledby="quick-chat-agent-label"
    >
      <div className="sr-only">
        <h3 id="quick-chat-agent-label" className="text-sm font-medium">
          {t("chat:agentProfile")}
        </h3>
        <p id="quick-chat-agent-help" className="text-xs text-muted-foreground">
          {t("chat:agentProfileHelp")}
        </p>
      </div>
      <QuickChatAgentPicker
        triggerId={triggerId}
        options={options}
        value={draft.agentProfileId}
        onValueChange={(agentProfileId) =>
          onDraftChange({ agentProfileId, agentProfileExplicit: true })
        }
        disabled={disabled}
        placeholder={profiles.length > 0 ? t("chat:selectAgent") : t("chat:noAgentsAvailable")}
        labelId="quick-chat-agent-label"
        ariaDescribedBy="quick-chat-agent-help"
        compact={compact}
      />
    </section>
  );
}

export function QuickChatSendButton({
  disabled,
  busy,
  onClick,
}: {
  disabled: boolean;
  busy: boolean;
  onClick: () => void;
}) {
  const { t } = useTranslation();
  const usesTouchDrawer = useTouchDrawer();
  const isMobile = useResponsiveBreakpoint().isMobile;
  const usesTouchTarget = usesTouchDrawer || isMobile;
  return (
    <Button
      type="button"
      size="icon"
      onClick={onClick}
      disabled={disabled}
      aria-label={busy ? t("chat:startingChat") : t("task:sendInput")}
      data-testid="quick-chat-send"
      data-dialog-default-action
      className={`cursor-pointer ${usesTouchTarget ? "h-11 w-11" : "h-7 w-7"}`}
    >
      {busy ? (
        <IconLoader2 className="h-4 w-4 animate-spin" aria-hidden />
      ) : (
        <IconSend2 className="h-4 w-4" aria-hidden />
      )}
    </Button>
  );
}

export function QuickChatSetupError({ error }: { error: string | null }) {
  const { t } = useTranslation();
  if (!error) return null;
  return (
    <div
      className="flex items-start gap-2 rounded-md border border-destructive/30 bg-destructive/10 p-3 text-xs text-destructive"
      data-testid="quick-chat-setup-error"
      role="alert"
    >
      <IconAlertTriangle className="mt-0.5 h-4 w-4 shrink-0 text-destructive" />
      <div className="min-w-0 space-y-1 break-words">
        <p className="font-medium">{t("chat:failedToStartQuickChat")}</p>
        <p className="text-muted-foreground">{error}</p>
      </div>
    </div>
  );
}
