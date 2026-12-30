"use client";

import { useEffect, type Dispatch, type SetStateAction } from "react";
import { listAgentsAction } from "@/app/actions/agents";
import { buildAgentSettings, type AgentSetting } from "@/components/onboarding/agent-settings";
import { listWorkflowTemplates } from "@/lib/api";
import type { AvailableAgent, WorkflowTemplate } from "@/lib/types/http";

type OnboardingAgentFetch = () => Promise<{ agents: AvailableAgent[]; current: boolean }>;

export function useOnboardingPolling({
  open,
  fetchAgents,
  setAgentSettings,
  setTemplates,
  setLoadingAgents,
  setLoadingTemplates,
}: {
  open: boolean;
  fetchAgents: OnboardingAgentFetch;
  setAgentSettings: Dispatch<SetStateAction<Record<string, AgentSetting>>>;
  setTemplates: Dispatch<SetStateAction<WorkflowTemplate[]>>;
  setLoadingAgents: Dispatch<SetStateAction<boolean>>;
  setLoadingTemplates: Dispatch<SetStateAction<boolean>>;
}) {
  useEffect(() => {
    if (!open) return;
    let cancelled = false;
    let timeoutId: ReturnType<typeof setTimeout> | undefined;

    // Poll while any agent is still in the "probing" state — the host-utility
    // probes async at boot and the dialog can open before they all resolve.
    // Without re-polling, agents that flip status mid-session stay stuck on
    // the initial badge in the UI. Re-poll on transient fetch errors too:
    // a single 500 shouldn't strand the dialog on stale probing status.
    let lastSawProbing = true;
    const pollOnce = (firstRun: boolean) => {
      Promise.all([fetchAgents(), firstRun ? listAgentsAction() : Promise.resolve(null)])
        .then(([result, savedRes]) => {
          if (cancelled || !result.current) return;
          const agents = result.agents;
          if (savedRes) {
            const fetchedSettings = buildAgentSettings(agents, savedRes.agents ?? []);
            setAgentSettings((currentSettings) => {
              const nextSettings = { ...fetchedSettings };
              for (const [agentName, currentSetting] of Object.entries(currentSettings)) {
                if (
                  currentSetting.dirty &&
                  nextSettings[agentName]?.profileId === currentSetting.profileId
                ) {
                  nextSettings[agentName] = currentSetting;
                }
              }
              return nextSettings;
            });
          }
          lastSawProbing = agents.some((a) => a.model_config.status === "probing");
        })
        .catch(() => {
          // Keep polling on transient errors — backend may be momentarily
          // unreachable while still resolving probes.
        })
        .finally(() => {
          if (cancelled) return;
          if (firstRun) setLoadingAgents(false);
          if (lastSawProbing) {
            timeoutId = setTimeout(() => pollOnce(false), 2000);
          }
        });
    };

    pollOnce(true);
    listWorkflowTemplates()
      .then((res) => {
        if (!cancelled) setTemplates(res.templates ?? []);
      })
      .catch(() => {})
      .finally(() => {
        if (!cancelled) setLoadingTemplates(false);
      });

    return () => {
      cancelled = true;
      if (timeoutId) clearTimeout(timeoutId);
    };
  }, [open, fetchAgents, setAgentSettings, setLoadingAgents, setLoadingTemplates, setTemplates]);
}
