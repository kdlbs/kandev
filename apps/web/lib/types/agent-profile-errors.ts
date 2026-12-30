export type ActiveSessionInfo = {
  task_id: string;
  task_title: string;
  is_ephemeral: boolean;
  // Optional so a conflict body from an older backend still renders.
  workspace_id?: string;
  workspace_name?: string;
  session_state?: string;
  last_active_at?: string;
};

// WatcherReference points at one issue/PR watcher row that uses the agent
// profile being deleted. Mirrors the Go shape returned from
// /api/v1/agent-profiles/:id?force=false on a 409 conflict.
export type WatcherReference = {
  id: string;
  kind: "linear" | "jira" | "github_issue" | "github_review";
  label: string;
};

export type RoutingTierReference = {
  workspace_id: string;
  provider_id: string;
  tier: "frontier" | "balanced" | "economy";
};

// AutomationReference points at one enabled automation bound to the agent
// profile being deleted. Mirrors the Go shape on the same 409. An automation is
// configuration rather than a session — nothing is running, so it never appears
// in activeSessions, but its next firing would launch against a profile that no
// longer exists.
export type AutomationReference = {
  id: string;
  name: string;
  workspace_id: string;
};

export type UtilityAgentReference = { id: string; name: string };

// DynamicProfileReference points at one live dynamic profile that lists the
// agent profile as a routing candidate. Soft-deleted dynamic profiles are
// never reported: their routes can no longer run.
export type DynamicProfileReference = { id: string; name: string };

export type AgentProfileDeleteConflict = {
  activeSessions: ActiveSessionInfo[];
  watchers: WatcherReference[];
  routingTiers: RoutingTierReference[];
  automations: AutomationReference[];
  utilityAgents?: UtilityAgentReference[];
  dynamicProfiles?: DynamicProfileReference[];
};
