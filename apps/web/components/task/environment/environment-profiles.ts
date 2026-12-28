import { listAllExecutorProfiles, listAgents } from "@/lib/api/domains/settings-api";
import { DYNAMIC_AGENT_NAME } from "@/lib/settings/agent-display-order";
import type { ProfileEnvVar } from "@/lib/types/http";

type ProfileLike = { id: string; name: string; env_vars?: ProfileEnvVar[] };

export type ProfileSource =
  | { status: "loading" }
  | { status: "none" }
  | { status: "not_visible" }
  | { status: "ready"; id: string; name: string; envVars: ProfileEnvVar[]; href: string };

export type ProfileSources = { executor: ProfileSource; agent: ProfileSource };

export const LOADING_PROFILES: ProfileSources = {
  executor: { status: "loading" },
  agent: { status: "loading" },
};

/** listAgents returns profiles normalized to camelCase fields. */
type AgentProfileLike = { id: string; name: string; envVars?: ProfileEnvVar[] };
type AgentLike = { name: string; profiles: AgentProfileLike[] };

export function findExecutorProfileSource(
  result: PromiseSettledResult<ProfileLike[]>,
  profileId: string | undefined,
): ProfileSource {
  if (!profileId) return { status: "none" };
  if (result.status === "rejected") return { status: "not_visible" };
  const profile = result.value.find((candidate) => candidate.id === profileId);
  if (!profile) return { status: "not_visible" };
  return {
    status: "ready",
    id: profile.id,
    name: profile.name,
    envVars: profile.env_vars ?? [],
    href: `/settings/executors/${encodeURIComponent(profile.id)}`,
  };
}

/**
 * A dynamic profile only routes, so its source is the profile it selected
 * (`executionProfileId`), or none before a selection.
 */
export function findAgentProfileSource(
  result: PromiseSettledResult<AgentLike[]>,
  profileId: string | undefined,
  executionProfileId?: string,
): ProfileSource {
  if (!profileId) return { status: "none" };
  if (result.status === "rejected") return { status: "not_visible" };
  for (const agent of result.value) {
    const profile = (agent.profiles ?? []).find((candidate) => candidate.id === profileId);
    if (!profile) continue;
    if (agent.name === DYNAMIC_AGENT_NAME) {
      return findAgentProfileSource(result, executionProfileId);
    }
    return {
      status: "ready",
      id: profile.id,
      name: profile.name,
      envVars: profile.envVars ?? [],
      href: `/settings/agents/${encodeURIComponent(agent.name)}/profiles/${encodeURIComponent(profile.id)}`,
    };
  }
  return { status: "not_visible" };
}

/** Reads the selected executor profile without exposing other profiles. */
export async function loadExecutorProfileSource(
  profileId: string | undefined,
): Promise<ProfileSource> {
  if (!profileId) return { status: "none" };
  try {
    const response = await listAllExecutorProfiles({ cache: "no-store" });
    return findExecutorProfileSource(
      { status: "fulfilled", value: response.profiles ?? [] },
      profileId,
    );
  } catch {
    return { status: "not_visible" };
  }
}

/** Reads the selected agent profile without exposing other profiles. */
export async function loadAgentProfileSource(
  profileId: string | undefined,
  executionProfileId?: string,
): Promise<ProfileSource> {
  if (!profileId) return { status: "none" };
  try {
    const response = await listAgents({ cache: "no-store" });
    return findAgentProfileSource(
      { status: "fulfilled", value: response.agents },
      profileId,
      executionProfileId,
    );
  } catch {
    return { status: "not_visible" };
  }
}
