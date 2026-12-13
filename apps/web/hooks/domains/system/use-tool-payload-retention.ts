import * as api from "@/lib/api/domains/tool-payload-retention-api";
import type {
  ToolPayloadAge,
  ToolPayloadPolicyUpdate,
  ToolPayloadRetentionStatus,
} from "@/lib/types/tool-payload-retention";
import { useRetentionPolicy, type RetentionPolicyApi } from "./use-retention-policy";

const toolPayloadApi: RetentionPolicyApi<
  ToolPayloadRetentionStatus,
  ToolPayloadPolicyUpdate,
  ToolPayloadAge
> = {
  fetch: () => api.fetchToolPayloadRetention(),
  save: (policy) => api.saveToolPayloadRetention(policy),
  analyze: (age) => api.analyzeToolPayloadRetention(age),
  run: (revision) => api.runToolPayloadRetention(revision),
  cancel: (id) => api.cancelToolPayloadRetention(id),
};

export function useToolPayloadRetention() {
  return useRetentionPolicy(toolPayloadApi);
}
