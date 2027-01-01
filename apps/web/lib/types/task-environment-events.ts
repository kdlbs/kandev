import type { BackendMessage } from "./backend-message";
import type { EnvironmentPayload } from "./executor-payloads";

export type TaskEnvironmentBackendMessageMap = {
  "environment.created": BackendMessage<"environment.created", EnvironmentPayload>;
  "environment.updated": BackendMessage<"environment.updated", EnvironmentPayload>;
  "environment.deleted": BackendMessage<"environment.deleted", EnvironmentPayload>;
};
