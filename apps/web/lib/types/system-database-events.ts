import type { BackendMessage } from "./backend-message";

export type SystemDatabaseBackendMessageMap = {
  "system.database.maintenance.updated": BackendMessage<
    "system.database.maintenance.updated",
    Record<string, never>
  >;
};
