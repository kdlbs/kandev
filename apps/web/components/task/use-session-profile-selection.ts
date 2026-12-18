"use client";
import { useCallback, useEffect, useMemo, useState } from "react";
import type { HandoffPreset } from "./handoff-types";
import { useAppStore } from "@/components/state-provider";
import { useAgentProfileOptions } from "@/components/task-create-dialog-options";
import { useCompatibleAgentProfiles } from "@/hooks/domains/session/use-compatible-agent-profiles";
import type { AgentProfileOption } from "@/lib/state/slices";
import type { ExecutorProfile } from "@/lib/types/http";
import { resolveNewSessionProfileSelection } from "./new-session-profile-selection";
import { filterAgentProjectSessionProfiles } from "./agent-project-session-profile";
import { useAgentProjectSessionProfile } from "@/hooks/domains/agent-projects/use-agent-project-session-profile";

function isMissingCompatibleProfile(
  executorProfile: ExecutorProfile | null,
  totalAgentCount: number,
  hasCompatibleProfiles: boolean,
): boolean {
  if (!executorProfile) return false;
  if (totalAgentCount === 0) return false;
  return !hasCompatibleProfiles;
}

export function useSessionProfileSelection({
  agentProfiles,
  executorProfile,
  currentProfileId,
  taskId,
  workspaceId,
  currentSessionTaskId,
  handoff,
}: {
  agentProfiles: AgentProfileOption[];
  executorProfile: ExecutorProfile | null;
  currentProfileId: string;
  taskId: string;
  workspaceId?: string | null;
  currentSessionTaskId?: string;
  handoff?: HandoffPreset;
}) {
  const projectProfilePolicy = useAgentProjectSessionProfile({
    taskId,
    workspaceId,
    currentSessionTaskId,
    currentSessionProfileId: currentProfileId,
  });
  const compatibleAgentProfiles = useCompatibleAgentProfiles(
    agentProfiles,
    executorProfile,
    handoff,
  );
  const allowedAgentProfiles = useMemo(
    () => filterAgentProjectSessionProfiles(compatibleAgentProfiles, projectProfilePolicy),
    [compatibleAgentProfiles, projectProfilePolicy],
  );
  const recentProfileIds = useAppStore(
    (state) => state.agentProfileRecentUse?.records.task_session?.profileIds,
  );
  const automaticSelection = useMemo(
    () =>
      resolveNewSessionProfileSelection({
        compatibleProfiles: allowedAgentProfiles,
        recentProfileIds,
        currentProfileId,
        handoffProfileId: handoff?.targetProfileId,
      }),
    [allowedAgentProfiles, currentProfileId, handoff?.targetProfileId, recentProfileIds],
  );
  const [selectedProfileId, setSelectedProfileId] = useState(automaticSelection.profileId);
  const [selectionSource, setSelectionSource] = useState(automaticSelection.source);
  useEffect(() => {
    const selectedIsCompatible = allowedAgentProfiles.some(
      (profile) => profile.id === selectedProfileId,
    );
    if (selectionSource === "manual" && selectedIsCompatible) return;
    if (
      selectedProfileId === automaticSelection.profileId &&
      selectionSource === automaticSelection.source
    ) {
      return;
    }
    setSelectedProfileId(automaticSelection.profileId);
    setSelectionSource(automaticSelection.source);
  }, [automaticSelection, allowedAgentProfiles, selectedProfileId, selectionSource]);
  const profileOptions = useAgentProfileOptions(allowedAgentProfiles, "task_session");
  const hasProfiles = profileOptions.length > 0;
  const noCompatibleProfiles = isMissingCompatibleProfile(
    executorProfile,
    agentProfiles.length,
    hasProfiles,
  );
  const showAgentSelector =
    hasProfiles &&
    (profileOptions.length > 1 ||
      (!!currentProfileId && !profileOptions.find((o) => o.value === currentProfileId)));
  const onProfileChange = useCallback((value: string) => {
    setSelectedProfileId(value);
    setSelectionSource("manual");
  }, []);

  return {
    profileOptions,
    hasProfiles,
    noCompatibleProfiles,
    showAgentSelector,
    selectedProfileId,
    profileExplicit:
      selectionSource === "handoff" || selectionSource === "recent" || selectionSource === "manual",
    onProfileChange,
  };
}
