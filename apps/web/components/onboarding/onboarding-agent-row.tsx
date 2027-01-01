"use client";

import { useState } from "react";
import { IconChevronDown } from "@tabler/icons-react";
import { Card } from "@kandev/ui/card";
import { Collapsible, CollapsibleContent, CollapsibleTrigger } from "@kandev/ui/collapsible";
import { AgentLogo } from "@/components/agent-logo";
import { AgentSignInAction } from "@/components/settings/agent-sign-in-action";
import { readinessPositionClassName } from "@/components/settings/agents/agent-readiness-list";
import { AgentSetupFields } from "@/components/onboarding/agent-setup-fields";
import type { AgentSetting, OnboardingAgentDraft } from "@/components/onboarding/agent-settings";
import type { AgentSetupCheck } from "@/hooks/domains/settings/use-agent-setup";
import { isHostSetupAgent } from "@/lib/host-setup-agent";
import { readinessReasonKeys, type AgentReadiness } from "@/lib/agent-readiness";
import type { AvailableAgent } from "@/lib/types/http";
import { cn } from "@/lib/utils";
import { useTranslation } from "react-i18next";

const rowTriggerId = (agentName: string) => `onboarding-agent-trigger-${agentName}`;

function modelLabel(agent: AvailableAgent, setting: AgentSetting | undefined): string {
  const currentModel = setting?.draft.model || agent.model_config.default_model;
  if (!currentModel) return "";
  return (
    agent.model_config.available_models.find((entry) => entry.id === currentModel)?.name ??
    currentModel
  );
}

function checkedHostSetup(agent: AvailableAgent, setupCheck: AgentSetupCheck | undefined) {
  return setupCheck?.status === "checked" && setupCheck.setup ? setupCheck.setup : agent.host_setup;
}

function rowSetupState(
  agent: AvailableAgent,
  readiness: AgentReadiness,
  setupCheck: AgentSetupCheck | undefined,
) {
  const hostAgent = isHostSetupAgent(agent.name);
  const setup = checkedHostSetup(agent, setupCheck);
  const revision =
    agent.name === "codex-acp" || agent.name === "codex-app-server"
      ? setup?.runtime_revision
      : undefined;
  const showReason = !hostAgent || (!readiness.checking && !readiness.checkFailed);
  const recheck = hostAgent && readiness.reason === "unverified" && !readiness.checking;
  return { hostAgent, revision, showReason, recheck };
}

function ReadyRowTrigger({
  agent,
  label,
  isOpen,
}: {
  agent: AvailableAgent;
  label: string;
  isOpen: boolean;
}) {
  return (
    <CollapsibleTrigger asChild>
      <button
        id={rowTriggerId(agent.name)}
        type="button"
        className="group flex min-w-0 flex-1 cursor-pointer items-center gap-3 text-left outline-none focus-visible:ring-2 focus-visible:ring-ring [@media(pointer:coarse)]:min-h-11"
      >
        <AgentLogo agentName={agent.name} size={24} className="shrink-0" />
        <span className="min-w-0 flex-1 truncate text-sm font-medium">{agent.display_name}</span>
        {label && (
          <span
            className="min-w-0 max-w-[45%] truncate text-xs text-muted-foreground"
            data-testid={`onboarding-agent-model-${agent.name}`}
          >
            {label}
          </span>
        )}
        <IconChevronDown
          data-testid="onboarding-agent-chevron"
          aria-hidden="true"
          className={cn(
            "size-4 shrink-0 text-muted-foreground motion-safe:transition-transform",
            isOpen && "rotate-180",
          )}
        />
      </button>
    </CollapsibleTrigger>
  );
}

function NonReadyIdentity({
  agent,
  readiness,
  showReason,
}: {
  agent: AvailableAgent;
  readiness: AgentReadiness;
  showReason: boolean;
}) {
  const { t } = useTranslation();
  const reasonKeys = readinessReasonKeys(readiness);
  return (
    <div className="flex min-w-0 flex-1 items-center gap-3">
      <AgentLogo agentName={agent.name} size={24} className="shrink-0" />
      <span className="min-w-0 flex-1 truncate text-sm font-medium">{agent.display_name}</span>
      {showReason && reasonKeys.length > 0 && (
        <span
          className="min-w-0 max-w-[45%] truncate text-xs text-muted-foreground"
          data-testid={`onboarding-agent-reason-${agent.name}`}
        >
          {reasonKeys.map((key) => t(key)).join(" ")}
        </span>
      )}
    </div>
  );
}

export type OnboardingAgentRowProps = {
  agent: AvailableAgent;
  readiness: AgentReadiness;
  position: "only" | "first" | "middle" | "last";
  setting: AgentSetting | undefined;
  isOpen: boolean;
  canManage: boolean;
  setupCheck: AgentSetupCheck | undefined;
  onToggle: (open: boolean) => void;
  onUpdateSetting: (agentName: string, patch: Partial<OnboardingAgentDraft>) => void;
  onModelResolutionChange?: (profileId: string, pending: boolean) => void;
  onCheckSignIn: () => Promise<unknown>;
  onAuthComplete: () => Promise<unknown>;
};

/**
 * One first-run agent row. The sign-in action stays in the same slot across
 * readiness changes so an open sign-in surface remains mounted.
 */
export function OnboardingAgentRow({
  agent,
  readiness,
  position,
  setting,
  isOpen,
  canManage,
  setupCheck,
  onToggle,
  onUpdateSetting,
  onModelResolutionChange,
  onCheckSignIn,
  onAuthComplete,
}: OnboardingAgentRowProps) {
  const { t } = useTranslation();
  const [hasOpened, setHasOpened] = useState(isOpen);
  const isReady = readiness.group === "ready";
  const { hostAgent, revision, showReason, recheck } = rowSetupState(agent, readiness, setupCheck);
  const label = isReady ? modelLabel(agent, setting) : "";
  return (
    <Collapsible
      open={isReady && isOpen}
      onOpenChange={(open) => {
        if (!isReady) return;
        if (open) setHasOpened(true);
        onToggle(open);
      }}
    >
      <Card
        className={cn("min-w-0 gap-0 py-0", readinessPositionClassName(position))}
        data-testid={`onboarding-agent-group-${agent.name}`}
        data-readiness-group={readiness.group}
      >
        <div className="flex min-w-0 items-center gap-2 px-3 py-2.5">
          {isReady ? (
            <ReadyRowTrigger agent={agent} label={label} isOpen={isOpen} />
          ) : (
            <NonReadyIdentity agent={agent} readiness={readiness} showReason={showReason} />
          )}
          <AgentSignInAction
            agentName={agent.name}
            displayName={agent.display_name}
            canManage={canManage}
            showSignIn={readiness.group === "sign-in" && !readiness.checking}
            checking={hostAgent && readiness.checking}
            checkFailed={hostAgent && readiness.checkFailed}
            recheck={recheck}
            revision={revision}
            description={
              readiness.group === "sign-in"
                ? agent.model_config.error?.trim() || t("agents:authenticationRequired")
                : undefined
            }
            loginCommand={agent.login_command}
            runtimeVariant={agent.model_config.runtime_variant}
            onCheckSignIn={hostAgent ? onCheckSignIn : undefined}
            onSignedIn={onAuthComplete}
            getFallbackFocus={() => document.getElementById(rowTriggerId(agent.name))}
          />
        </div>
        {isReady && hasOpened && (
          <CollapsibleContent forceMount hidden={!isOpen}>
            <div className="border-t border-border/70 px-3 pb-3 pt-2">
              {setting && (
                <AgentSetupFields
                  agent={agent}
                  setting={setting}
                  onChange={(patch) => onUpdateSetting(agent.name, patch)}
                  onModelResolutionChange={onModelResolutionChange}
                />
              )}
            </div>
          </CollapsibleContent>
        )}
      </Card>
    </Collapsible>
  );
}
