"use client";

import { useMemo } from "react";
import { useAppStore } from "@/components/state-provider";
import { matchesTaskHostSetupContext } from "@/lib/task-host-setup-context";

export type TaskSignInContext = {
  agentProfileId: string;
  executorProfileId: string;
  selectedRepositories?: Array<{ repositoryId?: string; localPath?: string }>;
  repositories?: import("@/lib/types/http").Repository[];
};

/** Whether a sign-in on the Kandev server applies to this profile and executor. */
export function useTaskSignInCoverage({
  agentProfileId,
  executorProfileId,
  selectedRepositories,
  repositories,
}: TaskSignInContext): boolean {
  const profiles = useAppStore((state) => state.agentProfiles.items);
  const configuredAgents = useAppStore((state) => state.settingsAgents.items);
  const executors = useAppStore((state) => state.executors.items);
  const availableAgents = useAppStore((state) => state.availableAgents.items);
  return useMemo(
    () =>
      matchesTaskHostSetupContext({
        profileId: agentProfileId,
        executorProfileId,
        profiles,
        configuredAgents,
        executors,
        availableAgents,
        selectedRepositories,
        repositories,
      }),
    [
      agentProfileId,
      availableAgents,
      configuredAgents,
      executorProfileId,
      executors,
      profiles,
      repositories,
      selectedRepositories,
    ],
  );
}
