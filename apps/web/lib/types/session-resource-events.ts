import type { BackendMessage } from "./backend-message";
import type { ResourceHistory, SessionResourceFrame } from "./session-resources";

export type SessionResourceBackendMessageMap = {
  "system.metrics.history": BackendMessage<"system.metrics.history", ResourceHistory>;
  "system.resources.updated": BackendMessage<"system.resources.updated", SessionResourceFrame>;
  "system.resources.history": BackendMessage<
    "system.resources.history",
    { histories: ResourceHistory[] }
  >;
};
