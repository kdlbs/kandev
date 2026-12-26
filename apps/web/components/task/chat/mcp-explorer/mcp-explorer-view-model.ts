import type {
  MCPAttachmentHistory,
  MCPAttachmentServer,
  MCPAttachmentStatus,
  MCPToolSummary,
} from "@/lib/state/slices/session-runtime/types";

export type MCPToolCatalogState = "loaded" | "not_loaded" | "unavailable";
export type MCPToolArgument = {
  name: string;
  type: string;
  required: boolean;
  description?: string;
};

export type MCPToolSchemaState =
  | { kind: "none" }
  | { kind: "too_large" }
  | { kind: "schema"; arguments: MCPToolArgument[]; showJSON: boolean };

const STATUS_LABEL_KEYS: Record<MCPAttachmentStatus, string> = {
  active: "task:mcpStatusActive",
  connected: "task:mcpStatusConnected",
  delivered: "task:mcpStatusDelivered",
  failed: "task:mcpStatusFailed",
  filtered: "task:mcpStatusFiltered",
  unavailable: "task:mcpStatusUnavailable",
  unknown: "task:mcpStatusUnknown",
};

export function buildMcpExplorerServers(
  configuredNames: string[],
  attachmentHistory?: MCPAttachmentHistory,
): MCPAttachmentServer[] {
  const observedServers = attachmentHistory?.current.servers;
  if (observedServers && observedServers.length > 0) {
    const observedNames = new Set(observedServers.map((server) => server.name));
    const configuredOnly = configuredNames
      .filter((name) => !observedNames.has(name))
      .map((name) =>
        name === "kandev"
          ? { name, source: "kandev" as const, status: "unknown" as const }
          : {
              name,
              source: "profile" as const,
              status: "unknown" as const,
            },
      );
    return [...observedServers, ...configuredOnly];
  }
  return configuredNames.map((name) => ({ name, status: "unknown" }));
}

export type PolicyExclusion = {
  name: string | null;
  reason: "executor_server_policy" | "executor_transport_policy";
};

// Older sessions used the same policy codes for provider and executor restrictions.
export function mcpPolicyExclusions(history?: MCPAttachmentHistory): PolicyExclusion[] {
  const exclusions = new Map<string, PolicyExclusion>();
  for (const server of history?.current.servers ?? []) {
    const { name, reason_code: reason } = server;
    if (server.status !== "filtered" || server.source !== "profile") continue;
    if (reason !== "executor_server_policy" && reason !== "executor_transport_policy") continue;
    // Legacy profiles can use URLs or assignments as names.
    const safeName = /^[\p{L}\p{N}\p{M}._@-]+$/u.test(name) ? name : null;
    exclusions.set(name, { name: safeName, reason });
  }
  return [...exclusions.values()];
}

export function selectMcpServerName(
  servers: MCPAttachmentServer[],
  selectedName?: string | null,
): string | null {
  if (servers.length === 0) return null;
  if (selectedName && servers.some((server) => server.name === selectedName)) {
    return selectedName;
  }
  return servers.find((server) => server.name === "kandev")?.name ?? servers[0].name;
}

export function mcpStatusLabelKey(status: MCPAttachmentStatus): string {
  return STATUS_LABEL_KEYS[status] ?? STATUS_LABEL_KEYS.unknown;
}

const FILTER_REASON_KEYS: Record<string, string> = {
  session_excluded: "task:mcpReasonSessionExcluded",
  http_unsupported: "task:mcpReasonHttpUnsupported",
  sse_unsupported: "task:mcpReasonSseUnsupported",
  duplicate_name: "task:mcpReasonDuplicateName",
  executor_transport_policy: "task:mcpReasonTransportPolicy",
  executor_server_policy: "task:mcpReasonServerPolicy",
  provider_policy: "task:mcpReasonProviderPolicy",
  invalid_transport: "task:mcpReasonInvalidTransport",
  definition_disabled: "task:mcpReasonDefinitionDisabled",
  definition_missing: "task:mcpReasonDefinitionMissing",
  secret_resolution_failed: "task:mcpReasonSecretResolution",
};
const STATUS_EXPLANATION_KEYS: Record<MCPAttachmentStatus, string> = {
  active: "task:mcpExplanationActive",
  connected: "task:mcpExplanationConnected",
  delivered: "task:mcpExplanationDelivered",
  failed: "task:mcpExplanationFailed",
  filtered: "task:mcpExplanationFiltered",
  unavailable: "task:mcpExplanationUnavailable",
  unknown: "task:mcpExplanationUnknown",
};

export function mcpStatusPresentation(server: MCPAttachmentServer) {
  // Alternate transport reasons can survive a stronger observation.
  const explanationKey =
    server.status === "filtered"
      ? (FILTER_REASON_KEYS[server.reason_code ?? ""] ?? STATUS_EXPLANATION_KEYS.filtered)
      : (STATUS_EXPLANATION_KEYS[server.status] ?? STATUS_EXPLANATION_KEYS.unknown);
  return { labelKey: mcpStatusLabelKey(server.status), explanationKey };
}

export function isKandevMcpServer(server: MCPAttachmentServer): boolean {
  if (server.name === "kandev") return server.source !== "profile";
  return (
    server.source === "kandev" &&
    server.builtin_package !== undefined &&
    server.name === `kandev-${server.builtin_package}`
  );
}

export function getMcpCatalogState(server: MCPAttachmentServer): MCPToolCatalogState {
  if (!isKandevMcpServer(server)) return "unavailable";
  if (server.tools_listed_at || server.tools !== undefined) return "loaded";
  if (
    server.status === "failed" ||
    server.status === "filtered" ||
    server.status === "unavailable"
  ) {
    return "unavailable";
  }
  return "not_loaded";
}

export function getMcpToolCounts(server: MCPAttachmentServer) {
  const stored = server.tools?.length ?? 0;
  return {
    stored,
    total: server.tool_count ?? (server.tools !== undefined ? stored : undefined),
    truncated: server.tool_catalog_truncated === true,
  };
}

export function selectMcpToolName(
  server: MCPAttachmentServer | null,
  selectedName?: string | null,
): string | null {
  if (!server?.tools || !selectedName) return null;
  if (server.tools.some((tool) => tool.name === selectedName)) return selectedName;
  return null;
}

export function getMcpToolSchemaState(tool: MCPToolSummary): MCPToolSchemaState {
  if (tool.input_schema_truncated) return { kind: "too_large" };
  if (!isRecord(tool.input_schema)) return { kind: "none" };
  const properties = isRecord(tool.input_schema.properties) ? tool.input_schema.properties : {};
  const required = new Set(
    Array.isArray(tool.input_schema.required)
      ? tool.input_schema.required.filter((name): name is string => typeof name === "string")
      : [],
  );
  const args = Object.entries(properties)
    .map(([name, schema]) => mcpToolArgument(name, schema, required.has(name)))
    .sort((left, right) => left.name.localeCompare(right.name));
  if (args.length === 0 && !hasComplexSchema(tool.input_schema)) return { kind: "none" };
  return { kind: "schema", arguments: args, showJSON: hasComplexSchema(tool.input_schema) };
}

function isRecord(value: unknown): value is Record<string, unknown> {
  return typeof value === "object" && value !== null && !Array.isArray(value);
}

function mcpToolArgument(name: string, value: unknown, required: boolean): MCPToolArgument {
  const schema = isRecord(value) ? value : {};
  const type = mcpArgumentType(schema.type);
  const description = typeof schema.description === "string" ? schema.description : undefined;
  return { name, type, required, ...(description ? { description } : {}) };
}

function mcpArgumentType(value: unknown): string {
  if (typeof value === "string") return value;
  if (Array.isArray(value)) {
    return value.filter((item): item is string => typeof item === "string").join(" | ");
  }
  return "any";
}

function hasComplexSchema(schema: Record<string, unknown>): boolean {
  const complexKeys = ["$defs", "definitions", "$ref", "allOf", "anyOf", "oneOf", "not", "items"];
  if (complexKeys.some((key) => key in schema)) return true;
  if (!isRecord(schema.properties)) return false;
  return Object.values(schema.properties).some(
    (value) =>
      isRecord(value) &&
      ("items" in value || "properties" in value || complexKeys.some((key) => key in value)),
  );
}
