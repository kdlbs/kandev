"use client";

import { useCallback } from "react";
import { useAppStoreApi } from "@/components/state-provider";
import { useToast } from "@/components/toast-provider";
import { t as translate } from "@/lib/i18n";
import {
  compareTimestamps,
  mergeOptionsByNewest,
  toAgentProfileOption,
  type AgentProfileOption,
} from "@/lib/state/slices/settings/types";
import type { AppState } from "@/lib/state/store";
import type { Agent, AgentProfile } from "@/lib/types/http";
import {
  acceptAgentOrdersFromSnapshot,
  reconcileAgentOrders,
  insertFirstInAgentGroup,
} from "@/lib/settings/agent-profile-order";
import {
  orderProfileOptionsForSelection,
  toSelectorProfileOptions,
} from "@/lib/settings/agent-profile-selector-order";

type ProfileState = Pick<AppState, "settingsAgents" | "agentProfiles">;

/**
 * Merge one duplicated profile into the latest store state. Dedupes by ID so
 * a concurrent `agent.profile.created` WS delivery cannot double-insert the
 * copy into either slice.
 *
 * The options slice is rebuilt from `settingsAgents` by ID on top of the
 * existing options: options the rebuild does not represent (e.g. profiles the
 * WS handler delivered for agents temporarily absent from `settingsAgents`)
 * are preserved, and the new copy always appears exactly once — via the
 * rebuild when its owning agent is present, otherwise via a stub so it is
 * never dropped.
 *
 * A stale duplicate HTTP response never clobbers a newer profile: when the
 * copy already exists in the store (e.g. another tab edited it and
 * `agent.profile.updated` arrived first), the newer `updatedAt` wins.
 */
export function applyProfileDuplicated(
  state: ProfileState,
  agent: Agent,
  created: AgentProfile,
): ProfileState {
  const nextAgents = state.settingsAgents.items.map((item: Agent) =>
    item.id === agent.id
      ? (() => {
          const existing = item.profiles.find((p) => p.id === created.id);
          const latest =
            existing && compareTimestamps(existing.updatedAt, created.updatedAt) > 0
              ? existing
              : created;
          return {
            ...item,
            profiles: [latest, ...item.profiles.filter((p) => p.id !== created.id)],
          };
        })()
      : item,
  );

  const rebuiltOptions = toSelectorProfileOptions(nextAgents);
  const merged = mergeOptionsByNewest(state.agentProfiles.items, rebuiltOptions);
  // The copy must appear exactly once with the known agent metadata: append
  // it when absent, replace an OLDER existing option (e.g. a WS stub) with
  // it, and keep a NEWER WS-delivered option untouched. When the owning
  // agent is present in the store, prefer the rebuilt option (sourced from
  // the live `item`) over a fresh copyOption built from the `agent`
  // parameter: `agent` is a click-time snapshot that can be stale relative
  // to a capability refresh delivered after the row rendered but before this
  // duplicate request resolved, so falling back to it here would silently
  // regress the copy's capability_status even though the correct value was
  // already rebuilt.
  const rebuiltCopy = rebuiltOptions.find((option) => option.id === created.id);
  const copyOption = rebuiltCopy ?? toAgentProfileOption(agent, created);
  const existingCopy = merged.find((option) => option.id === created.id);
  let agentProfilesItems: AgentProfileOption[];
  if (!existingCopy) {
    agentProfilesItems = [...merged, copyOption];
  } else if (compareTimestamps(existingCopy.updatedAt, created.updatedAt) > 0) {
    agentProfilesItems = merged; // keep the newer WS-delivered option
  } else {
    agentProfilesItems = merged.map((option) => (option.id === created.id ? copyOption : option));
  }
  const latestCopy = agentProfilesItems.find((option) => option.id === created.id);

  if (latestCopy) {
    agentProfilesItems = insertFirstInAgentGroup(agentProfilesItems, agent.id, {
      ...latestCopy,
      agent_id: agent.id,
    });
  }

  const orderByAgent = acceptAgentOrdersFromSnapshot(state.agentProfiles.orderByAgent, nextAgents);
  return {
    settingsAgents: {
      ...state.settingsAgents,
      items: reconcileAgentOrders(nextAgents, orderByAgent),
    },
    agentProfiles: {
      ...state.agentProfiles,
      items: orderProfileOptionsForSelection(agentProfilesItems),
      version: state.agentProfiles.version + 1,
      orderByAgent,
    },
  };
}

/** Shows a new copy at once, without waiting on the WebSocket round-trip. */
export function useApplyProfileDuplicate() {
  const { toast } = useToast();
  const storeApi = useAppStoreApi();
  return useCallback(
    (agent: Agent, created: AgentProfile) => {
      storeApi.setState((state) => applyProfileDuplicated(state, agent, created));
      toast({
        title: translate("agents:duplicateProfileSuccess"),
        description: created.name,
        variant: "success",
      });
    },
    [storeApi, toast],
  );
}
