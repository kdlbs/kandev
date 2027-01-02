import { useCallback } from "react";
import { useTranslation } from "react-i18next";
import {
  AgentProfilePicker,
  type AgentProfilePickerProps,
} from "@/components/settings/agent-profile-picker";
import { useAvailableAgents } from "@/hooks/domains/settings/use-available-agents";
import { advertisedModelIDs } from "@/lib/advertised-model-ids";
import type { AgentProfileOption } from "@/lib/state/slices/settings/types";

/** The agent picker, with a warning when the host catalog lacks a profile's start model. */
export function AutomationAgentPicker(props: AgentProfilePickerProps) {
  const { t } = useTranslation();
  const { items: availableAgents } = useAvailableAgents();
  const optionNote = useCallback(
    (profile: AgentProfileOption) => {
      const advertised = advertisedModelIDs(availableAgents, profile.agent_name);
      if (!profile.model || advertised.length === 0 || advertised.includes(profile.model)) return;
      return t("settings:profileStartModelNotAdvertisedOnHost", { model: profile.model });
    },
    [availableAgents, t],
  );
  return <AgentProfilePicker {...props} optionNote={optionNote} />;
}
