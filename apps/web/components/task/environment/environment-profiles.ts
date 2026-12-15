import { listAllExecutorProfiles, listAgents } from "@/lib/api/domains/settings-api";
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

export function findAgentProfileSource(
  result: PromiseSettledResult<AgentLike[]>,
  profileId: string | undefined,
): ProfileSource {
  if (!profileId) return { status: "none" };
  if (result.status === "rejected") return { status: "not_visible" };
  for (const agent of result.value) {
    const profile = (agent.profiles ?? []).find((candidate) => candidate.id === profileId);
    if (!profile) continue;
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

/** Read-only executor and agent profile environment of a session. */
export async function loadProfileSources(
  executorProfileId: string | undefined,
  agentProfileId: string | undefined,
): Promise<ProfileSources> {
  const [executorProfiles, agents] = await Promise.allSettled([
    executorProfileId
      ? listAllExecutorProfiles({ cache: "no-store" }).then((response) => response.profiles ?? [])
      : Promise.resolve([]),
    agentProfileId
      ? listAgents({ cache: "no-store" }).then((response) => response.agents)
      : Promise.resolve([]),
  ]);
  return {
    executor: findExecutorProfileSource(executorProfiles, executorProfileId),
    agent: findAgentProfileSource(agents as PromiseSettledResult<AgentLike[]>, agentProfileId),
  };
}
