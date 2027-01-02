"use client";

import { useEffect, useMemo, useRef } from "react";
import { useAvailableAgents } from "@/hooks/domains/settings/use-available-agents";
import { useAppStore, useAppStoreApi } from "@/components/state-provider";
import { listAgents } from "@/lib/api";
import { getAgentListResourceScope } from "@/hooks/domains/settings/agent-list-resource";
import type {
  Agent,
  AgentProfile,
  ModelConfig,
  AvailableAgent,
  PermissionSetting,
  PassthroughConfig,
} from "@/lib/types/http";

type AgentProfileSettingsResult = {
  agent: Agent | null;
  profile: AgentProfile | null;
  modelConfig: ModelConfig;
  permissionSettings: Record<string, PermissionSetting>;
  passthroughConfig: PassthroughConfig | null;
};

const EMPTY_MODEL_CONFIG: ModelConfig = {
  default_model: "",
  available_models: [],
  available_modes: [],
  available_commands: [],
  config_options: [],
  supports_dynamic_models: false,
};

function normalizeModelConfig(raw: AvailableAgent["model_config"] | undefined): ModelConfig {
  if (!raw) return EMPTY_MODEL_CONFIG;
  return {
    ...raw,
    default_model: raw.default_model ?? "",
    available_models: raw.available_models ?? [],
    available_modes: raw.available_modes ?? [],
    available_commands: raw.available_commands ?? [],
    config_options: raw.config_options ?? [],
    supports_dynamic_models: raw.supports_dynamic_models ?? false,
  };
}

/** What the installed agent offers: its models and permission settings. */
export function useAgentModelConfig(agentName: string | undefined) {
  const availableAgents = useAvailableAgents().items;
  const availableAgent = useMemo(
    () => availableAgents.find((item: AvailableAgent) => item.name === agentName) ?? null,
    [availableAgents, agentName],
  );
  // The backend may marshal nil slices as null; consumers call .some()/.map().
  const modelConfig = useMemo(
    () => normalizeModelConfig(availableAgent?.model_config),
    [availableAgent],
  );
  const permissionSettings = useMemo(
    () => availableAgent?.permission_settings ?? {},
    [availableAgent],
  );
  return { availableAgent, modelConfig, permissionSettings };
}

export function useAgentProfileSettings(
  agentKey: string,
  profileId: string,
): AgentProfileSettingsResult {
  const settingsAgents = useAppStore((state) => state.settingsAgents.items);
  const storeApi = useAppStoreApi();
  const refreshKeyRef = useRef<string | null>(null);

  const agent = useMemo(() => {
    return (
      settingsAgents.find((item: Agent) => item.id === agentKey || item.name === agentKey) ?? null
    );
  }, [agentKey, settingsAgents]);

  const profile = useMemo(() => {
    return agent?.profiles.find((item: AgentProfile) => item.id === profileId) ?? null;
  }, [agent?.profiles, profileId]);

  useEffect(() => {
    if (profile) {
      refreshKeyRef.current = null;
      return;
    }

    const refreshKey = `${agentKey}:${profileId}`;
    if (refreshKeyRef.current === refreshKey) return;
    refreshKeyRef.current = refreshKey;

    let cancelled = false;
    const profileVersion = storeApi.getState().agentProfiles.version;
    listAgents({ cache: "no-store" })
      .then(async (response) => {
        if (cancelled) return;
        if (!storeApi.getState().applyAgentListSnapshot(response.agents, profileVersion)) {
          await getAgentListResourceScope(storeApi).ensure();
        }
      })
      .catch(() => {
        refreshKeyRef.current = null;
      });

    return () => {
      cancelled = true;
    };
  }, [agentKey, profile, profileId, storeApi]);

  const { availableAgent, modelConfig, permissionSettings } = useAgentModelConfig(agent?.name);

  const passthroughConfig = useMemo(() => {
    return availableAgent?.passthrough_config ?? null;
  }, [availableAgent]);

  return { agent, profile, modelConfig, permissionSettings, passthroughConfig };
}
