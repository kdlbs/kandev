"use client";

/** The profile page's Duplicate action and the reasons its draft cannot be saved. */

import { useState, type RefObject } from "react";
import type { PendingMcpConfig } from "@/app/settings/agents/[agentId]/profile-mcp-config-card";
import { buildProfileUpdatePatch } from "@/components/settings/agent-profile-page-state";
import { useSettingsSaveCoordinator } from "@/components/settings/settings-save-provider";
import { useApplyProfileDuplicate } from "@/hooks/domains/settings/use-profile-duplicate";
import { useRouter } from "@/lib/routing/client-router";
import { runWithNavigationBlockerBypassed } from "@/lib/routing/navigation-guard";
import type { Agent, AgentProfile } from "@/lib/types/http";

/**
 * Returns the localized reason a profile draft cannot be saved yet (missing
 * name or model resolution still pending), or undefined when it is savable.
 */
export function profileSaveInvalidReason(
  profileName: string,
  modelConfigResolutionPending: boolean,
  translate: (key: string) => string,
): string | undefined {
  if (!profileName.trim()) return translate("agents:profileNameRequired");
  if (modelConfigResolutionPending) return translate("agents:resolvingModelOptions");
  return undefined;
}

export function resolveProfileEditorInvalidReason(
  reasons: {
    nativeCodexUnavailable: boolean;
    hasExternalConflict: boolean;
    profileInvalidReason?: string;
    providerInvalidReason?: string;
  },
  translate: (key: string) => string,
): string | undefined {
  if (reasons.nativeCodexUnavailable) return translate("agents:nativeCodexUnavailable");
  if (reasons.hasExternalConflict) return translate("agents:profileExternalChangeInvalidReason");
  return reasons.profileInvalidReason ?? reasons.providerInvalidReason;
}

type UseProfileDuplicateActionOptions = {
  agent: Agent;
  draft: AgentProfile;
  savedProfile: AgentProfile;
  isDirty: boolean;
  pendingMcpRef: RefObject<PendingMcpConfig | null>;
};

/** Workspace server selections are saved per workspace and are not part of a copy. */
const UNCOPIED_CONTRIBUTOR = "agent-profile-mcp-selection:";

/**
 * Opens the Duplicate dialog for the page draft and moves to the new copy. The
 * source is never saved: its unsaved edits go to the copy.
 */
export function useProfileDuplicateAction({
  agent,
  draft,
  savedProfile,
  isDirty,
  pendingMcpRef,
}: UseProfileDuplicateActionOptions) {
  const applyDuplicate = useApplyProfileDuplicate();
  const router = useRouter();
  const { contributorStates, cancelPendingNavigation } = useSettingsSaveCoordinator();
  const [state, setState] = useState({ session: 0, open: false });
  const leavesDraftBehind = contributorStates.some(
    (item) => item.isDirty && item.id.startsWith(UNCOPIED_CONTRIBUTOR),
  );

  const onDuplicated = (created: AgentProfile) => {
    applyDuplicate(agent, created);
    const openCopy = () =>
      router.push(`/settings/agents/${encodeURIComponent(agent.name)}/profiles/${created.id}`);
    // The unsaved-changes warning protects anything the copy does not receive.
    if (leavesDraftBehind) {
      openCopy();
      return;
    }
    cancelPendingNavigation();
    runWithNavigationBlockerBypassed(openCopy);
  };

  const openDuplicate = () => setState((current) => ({ session: current.session + 1, open: true }));
  const dialog =
    state.session > 0
      ? {
          session: state.session,
          open: state.open,
          agent,
          source: draft,
          changes: isDirty ? buildProfileUpdatePatch(draft, savedProfile) : undefined,
          pendingMcp: () => pendingMcpRef.current,
          onOpenChange: (open: boolean) => setState((current) => ({ ...current, open })),
          onDuplicated,
        }
      : null;

  return { openDuplicate, dialog, duplicating: state.open };
}
