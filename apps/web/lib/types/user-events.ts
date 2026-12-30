import type { BackendMessage } from "./backend-message";
import type { AgentProfileRecentUseApiRecord } from "./http-agent-profile-recent-use";
import type { RepositoryRecentUseApiRecord } from "./http-repository-recent-use";
import type { UserSettings } from "./http";

export type UserSettingsUpdatedPayload = Omit<
  Partial<UserSettings>,
  "user_id" | "workspace_id" | "repository_ids"
> & {
  user_id: string;
  workspace_id: string;
  repository_ids: string[];
};

export type UserBackendMessageMap = {
  "user.settings.updated": BackendMessage<"user.settings.updated", UserSettingsUpdatedPayload>;
  "user.workspace_access.invalidated": BackendMessage<
    "user.workspace_access.invalidated",
    Record<string, never> | null
  >;
  "user.agent_profile_recent_use.updated": BackendMessage<
    "user.agent_profile_recent_use.updated",
    AgentProfileRecentUseApiRecord
  >;
  "user.repository_recent_use.updated": BackendMessage<
    "user.repository_recent_use.updated",
    RepositoryRecentUseApiRecord
  >;
};
