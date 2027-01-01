import type {
  LLMProxyAdapter,
  LLMProxyCatalogLimits,
  LLMProxyCatalog,
  LLMProxyRoute,
  LLMProxySecretHandle,
} from "@/lib/api/domains/llm-proxy-api";

/** Executor-profile config key holding per-agent proxy bindings. */
export const LLM_PROXY_BINDINGS_CONFIG_KEY = "llm_proxy_bindings";

export const LLM_PROXY_MODE_A1_STATIC = "a1_static";
export const LLM_PROXY_MODE_A2 = "a2";

export type LLMProxyMode = typeof LLM_PROXY_MODE_A1_STATIC | typeof LLM_PROXY_MODE_A2;
export type LLMProxyCredentialSource = "secret" | "handle";

export type LLMProxyCredentialDraft = {
  routeId: string;
  authKind: string;
  source: LLMProxyCredentialSource;
  secretId: string;
  handleId: string;
  workspaceId: string;
};

export type LLMProxyBindingDraft = {
  mode: LLMProxyMode;
  credentials: LLMProxyCredentialDraft[];
};

export type LLMProxyBindingsDraft = Record<string, LLMProxyBindingDraft>;

export type ParsedLLMProxyBindings = {
  status: "absent" | "empty" | "valid" | "invalid";
  /** The exact stored string, retained for an unchanged save. */
  raw: string;
  bindings: LLMProxyBindingsDraft;
};

export type LLMProxyBindingValidationError =
  | "unqualified_adapter"
  | "no_routes"
  | "too_many_routes"
  | "unsupported_agent"
  | "unsupported_route"
  | "duplicate_route"
  | "duplicate_slot"
  | "unsupported_auth_kind"
  | "mixed_sources"
  | "handle_requires_a2"
  | "handle_workspace_required"
  | "handle_auth_required"
  | "secret_required"
  | "too_large";

const DEFAULT_LIMITS: LLMProxyCatalogLimits = {
  max_agents: 16,
  max_routes_per_agent: 16,
  max_config_bytes: 8192,
};

function isRecord(value: unknown): value is Record<string, unknown> {
  return Boolean(value) && typeof value === "object" && !Array.isArray(value);
}

function readString(value: unknown): string {
  return typeof value === "string" ? value.trim() : "";
}

function hasOnlyKeys(value: Record<string, unknown>, allowed: string[]): boolean {
  return Object.keys(value).every((key) => allowed.includes(key));
}

/**
 * Parses the additive profile selection defensively. Unknown or malformed
 * documents are identified as invalid so the editor can offer an explicit
 * clear instead of silently dropping a saved selection.
 */
export function parseLLMProxyBindings(config?: Record<string, string>): ParsedLLMProxyBindings {
  const raw = config?.[LLM_PROXY_BINDINGS_CONFIG_KEY]?.trim() ?? "";
  if (!raw) return { status: "absent", raw: "", bindings: {} };
  let decoded: unknown;
  try {
    decoded = JSON.parse(raw);
  } catch {
    return { status: "invalid", raw, bindings: {} };
  }
  if (!isRecord(decoded)) return { status: "invalid", raw, bindings: {} };
  if (Object.keys(decoded).length === 0) return { status: "empty", raw, bindings: {} };

  const bindings: LLMProxyBindingsDraft = {};
  for (const [rawAgentId, rawBinding] of Object.entries(decoded)) {
    const agentId = rawAgentId.trim();
    const binding = parseBinding(agentId, rawBinding);
    if (!agentId || !binding || bindings[agentId]) {
      return { status: "invalid", raw, bindings: {} };
    }
    bindings[agentId] = binding;
  }
  if (Object.keys(bindings).length > DEFAULT_LIMITS.max_agents) {
    return { status: "invalid", raw, bindings: {} };
  }
  if (new TextEncoder().encode(raw).length > DEFAULT_LIMITS.max_config_bytes) {
    return { status: "invalid", raw, bindings: {} };
  }
  return { status: "valid", raw, bindings };
}

function parseBinding(agentId: string, value: unknown): LLMProxyBindingDraft | null {
  if (!agentId || !isRecord(value) || !hasOnlyKeys(value, ["mode", "credentials"])) return null;
  const mode = parseBindingMode(value.mode);
  if (!mode) return null;
  const credentials = parseCredentials(value.credentials);
  if (!credentials) return null;
  const handleCount = credentials.filter((credential) => credential.source === "handle").length;
  if (handleCount > 0 && handleCount !== credentials.length) return null;
  if (handleCount > 0 && mode !== LLM_PROXY_MODE_A2) return null;
  return { mode, credentials };
}

function parseBindingMode(value: unknown): LLMProxyMode | null {
  if (value !== undefined && value !== null && typeof value !== "string") return null;
  const mode = readString(value) || LLM_PROXY_MODE_A1_STATIC;
  if (mode !== LLM_PROXY_MODE_A1_STATIC && mode !== LLM_PROXY_MODE_A2) return null;
  return mode;
}

function parseCredentials(value: unknown): LLMProxyCredentialDraft[] | null {
  if (!Array.isArray(value) || value.length === 0) return null;
  if (value.length > DEFAULT_LIMITS.max_routes_per_agent) return null;
  const credentials: LLMProxyCredentialDraft[] = [];
  const seenRoutes = new Set<string>();
  for (const rawCredential of value) {
    const credential = parseCredential(rawCredential);
    if (!credential || seenRoutes.has(credential.routeId)) return null;
    seenRoutes.add(credential.routeId);
    credentials.push(credential);
  }
  return credentials;
}

function parseCredential(value: unknown): LLMProxyCredentialDraft | null {
  if (
    !isRecord(value) ||
    !hasOnlyKeys(value, ["route_id", "auth_kind", "secret_id", "handle_id", "workspace_id"])
  ) {
    return null;
  }
  const routeId = readString(value.route_id);
  const authKind = readString(value.auth_kind);
  const secretId = readString(value.secret_id);
  const handleId = readString(value.handle_id);
  const workspaceId = readString(value.workspace_id);
  if (!routeId) return null;
  const hasSecret = Boolean(secretId);
  const hasHandle = Boolean(handleId);
  if (hasSecret === hasHandle) return null;
  if (hasHandle && (!workspaceId || !authKind)) return null;
  return {
    routeId,
    authKind,
    source: hasHandle ? "handle" : "secret",
    secretId,
    handleId,
    workspaceId,
  };
}

/** Serializes a draft document into the exact profile config string. */
export function serializeLLMProxyBindings(bindings: LLMProxyBindingsDraft): string {
  const document: Record<string, unknown> = {};
  for (const agentId of Object.keys(bindings).sort()) {
    const binding = bindings[agentId];
    document[agentId] = {
      mode: binding.mode,
      credentials: binding.credentials.map((credential) => ({
        route_id: credential.routeId,
        ...(credential.authKind ? { auth_kind: credential.authKind } : {}),
        ...(credential.source === "handle"
          ? { handle_id: credential.handleId, workspace_id: credential.workspaceId }
          : {
              secret_id: credential.secretId,
              ...(credential.workspaceId ? { workspace_id: credential.workspaceId } : {}),
            }),
      })),
    };
  }
  return JSON.stringify(document);
}

/** Compares two documents by their canonical wire representation. */
export function llmProxyBindingsEqual(
  left: LLMProxyBindingsDraft,
  right: LLMProxyBindingsDraft,
): boolean {
  return serializeLLMProxyBindings(left) === serializeLLMProxyBindings(right);
}

/** Whether an agent binding changed between opening the editor and applying it. */
export function llmProxyBindingChangedWhileOpen(
  agentId: string,
  current: LLMProxyBindingDraft | undefined,
  opened: LLMProxyBindingDraft | undefined,
): boolean {
  if (current === undefined && opened === undefined) return false;
  return !llmProxyBindingsEqual(
    current ? { [agentId]: current } : {},
    opened ? { [agentId]: opened } : {},
  );
}

/** Returns the route metadata by id from a loaded catalog. */
export function llmProxyRouteMap(catalog: LLMProxyCatalog | null): Map<string, LLMProxyRoute> {
  return new Map((catalog?.routes ?? []).map((route) => [route.route_id, route]));
}

/** Returns the enabled adapter for a concrete agent id. */
export function llmProxyAdapterFor(
  catalog: LLMProxyCatalog | null,
  agentId: string,
): LLMProxyAdapter | undefined {
  return catalog?.adapters.find((adapter) => adapter.agent_id === agentId);
}

/** Flattens the adapter's selectable route groups. */
export function llmProxyAdapterRoutes(adapter?: LLMProxyAdapter): string[] {
  return (adapter?.route_groups ?? []).flat();
}

function routeSlot(adapter: LLMProxyAdapter | undefined, routeId: string): string {
  return adapter?.route_groups.find((group) => group.includes(routeId))?.join("\u0000") ?? routeId;
}

/** Returns the nonempty catalog routes an adapter can select. */
export function supportedLLMProxyRoutes(
  adapter: LLMProxyAdapter | undefined,
  routes: Map<string, LLMProxyRoute>,
): LLMProxyRoute[] {
  return llmProxyAdapterRoutes(adapter)
    .map((routeId) => routes.get(routeId))
    .filter((route): route is LLMProxyRoute => Boolean(route));
}

/**
 * Validates one applied binding against the live catalog. A binding must be
 * complete before it can be applied; partial rows stay local to the editor.
 */
export function validateLLMProxyBinding(
  agentId: string,
  binding: LLMProxyBindingDraft,
  catalog: LLMProxyCatalog | null,
  limits: LLMProxyCatalogLimits = catalog?.limits ?? DEFAULT_LIMITS,
): LLMProxyBindingValidationError | null {
  const adapter = llmProxyAdapterFor(catalog, agentId);
  if (!adapter) return "unsupported_agent";
  if (!adapter.qualified) return "unqualified_adapter";
  if (binding.credentials.length === 0) return "no_routes";
  if (binding.credentials.length > limits.max_routes_per_agent) return "too_many_routes";
  const sources = new Set(binding.credentials.map((credential) => credential.source));
  if (sources.size > 1) return "mixed_sources";
  if (binding.credentials[0]?.source === "handle" && binding.mode !== LLM_PROXY_MODE_A2) {
    return "handle_requires_a2";
  }

  const routes = llmProxyRouteMap(catalog);
  const seenRoutes = new Set<string>();
  const seenSlots = new Set<string>();
  for (const credential of binding.credentials) {
    const error = validateCredential(adapter, routes, credential, seenRoutes, seenSlots);
    if (error) return error;
  }

  const serialized = serializeLLMProxyBindings({ [agentId]: binding });
  if (new TextEncoder().encode(serialized).length > limits.max_config_bytes) return "too_large";
  return null;
}

function validateCredential(
  adapter: LLMProxyAdapter,
  routes: Map<string, LLMProxyRoute>,
  credential: LLMProxyCredentialDraft,
  seenRoutes: Set<string>,
  seenSlots: Set<string>,
): LLMProxyBindingValidationError | null {
  if (!llmProxyAdapterRoutes(adapter).includes(credential.routeId)) return "unsupported_route";
  const route = routes.get(credential.routeId);
  if (!route) return "unsupported_route";
  if (credential.authKind && !route.allowed_auth_kinds.includes(credential.authKind)) {
    return "unsupported_auth_kind";
  }
  if (seenRoutes.has(credential.routeId)) return "duplicate_route";
  const slot = routeSlot(adapter, credential.routeId);
  if (seenSlots.has(slot)) return "duplicate_slot";
  seenRoutes.add(credential.routeId);
  seenSlots.add(slot);
  if (credential.source === "handle") {
    if (!credential.handleId) return "secret_required";
    if (!credential.workspaceId) return "handle_workspace_required";
    if (!credential.authKind) return "handle_auth_required";
    return null;
  }
  return credential.secretId ? null : "secret_required";
}

/** Creates a complete credential draft with the route default auth kind. */
export function createLLMProxyCredential(
  route: LLMProxyRoute,
  workspaceId = "",
): LLMProxyCredentialDraft {
  return {
    routeId: route.route_id,
    authKind: route.default_auth_kind,
    source: "secret",
    secretId: "",
    handleId: "",
    workspaceId,
  };
}

/** Returns the backend's trimmed `agent:<id>:<method>` conflict boundary. */
export function legacyMethodAgentId(methodId: string): string | null {
  const trimmed = methodId.trim();
  if (!trimmed.startsWith("agent:")) return null;
  const rest = trimmed.slice("agent:".length);
  const separator = rest.indexOf(":");
  if (separator <= 0) return null;
  return rest.slice(0, separator).trim() || null;
}

/** Whether any selected legacy method or secret binding belongs to one agent. */
export function hasLegacySelectionsForAgent(
  agentId: string,
  selectedIds: string[],
  agentEnvVars: Record<string, string | null>,
): boolean {
  if (selectedIds.some((methodId) => legacyMethodAgentId(methodId) === agentId)) return true;
  return Object.entries(agentEnvVars).some(
    ([methodId, secretId]) =>
      legacyMethodAgentId(methodId) === agentId && secretId !== null && secretId !== undefined,
  );
}

/** Removes one agent's legacy method and secret selections. */
export function withoutLegacySelectionsForAgent(
  agentId: string,
  selectedIds: string[],
  agentEnvVars: Record<string, string | null>,
): { selectedIds: string[]; agentEnvVars: Record<string, string | null> } {
  const nextMethods = selectedIds.filter((methodId) => legacyMethodAgentId(methodId) !== agentId);
  const nextEnvVars = Object.fromEntries(
    Object.entries(agentEnvVars).filter(([methodId]) => legacyMethodAgentId(methodId) !== agentId),
  );
  return { selectedIds: nextMethods, agentEnvVars: nextEnvVars };
}

/** True when at least one agent carries an applied binding document. */
export function hasLLMProxyBindings(bindings: LLMProxyBindingsDraft): boolean {
  return Object.keys(bindings).length > 0;
}

/** Deep-clones a draft so cancel never mutates the owning draft. */
export function cloneLLMProxyBindings(bindings: LLMProxyBindingsDraft): LLMProxyBindingsDraft {
  return Object.fromEntries(
    Object.entries(bindings).map(([agentId, binding]) => [
      agentId,
      {
        mode: binding.mode,
        credentials: binding.credentials.map((credential) => ({ ...credential })),
      },
    ]),
  );
}

export type LLMProxyReferenceMetadata = {
  handlesByWorkspace: Record<string, LLMProxySecretHandle[]>;
  globalSecretIds: Set<string>;
  workspaceSecretIds: Record<string, Set<string>>;
};

export type LLMProxyReferenceStatus = "available" | "unavailable" | "unknown";

/**
 * Evaluates convenience metadata for saved references. A missing handle or
 * secret marks the agent unavailable; callers keep unknown when a read failed.
 */
export function evaluateLLMProxyReferenceStatus(
  bindings: LLMProxyBindingsDraft,
  metadata: LLMProxyReferenceMetadata,
): Record<string, LLMProxyReferenceStatus> {
  const statuses: Record<string, LLMProxyReferenceStatus> = {};
  for (const [agentId, binding] of Object.entries(bindings)) {
    statuses[agentId] = binding.credentials.every((credential) =>
      referenceAvailable(credential, metadata),
    )
      ? "available"
      : "unavailable";
  }
  return statuses;
}

function referenceAvailable(
  credential: LLMProxyCredentialDraft,
  metadata: LLMProxyReferenceMetadata,
): boolean {
  if (credential.source === "secret") {
    if (credential.workspaceId) {
      return Boolean(metadata.workspaceSecretIds[credential.workspaceId]?.has(credential.secretId));
    }
    return metadata.globalSecretIds.has(credential.secretId);
  }
  const handles = metadata.handlesByWorkspace[credential.workspaceId] ?? [];
  return handles.some(
    (handle) =>
      handle.id === credential.handleId &&
      handle.route_id === credential.routeId &&
      handle.auth_kind === credential.authKind &&
      handle.workspace_id === credential.workspaceId,
  );
}

export type LLMProxyProfileValidationError =
  | LLMProxyBindingValidationError
  | "too_many_agents"
  | "auth_mode_required"
  | "legacy_conflict"
  | "reference_unavailable"
  | "reference_unknown"
  | "conflict";

export type LLMProxyProfileValidationInput = {
  bindings: LLMProxyBindingsDraft;
  authMode: "managed" | "executor" | null;
  selectedIds: string[];
  agentEnvVars: Record<string, string | null>;
  catalog: LLMProxyCatalog | null;
  isRemote: boolean;
  referenceStatus?: Record<string, LLMProxyReferenceStatus>;
  conflict?: boolean;
  baseline?: LLMProxyBindingsDraft;
  requireKnownReferences?: boolean;
};

/**
 * Validates the complete profile candidate before a write: aggregate limits,
 * catalog qualification, mixed references, the visible auth mode, and the exact
 * legacy keys the serializers will emit.
 */
export function validateLLMProxyProfileBindings({
  bindings,
  authMode,
  selectedIds,
  agentEnvVars,
  catalog,
  isRemote,
  referenceStatus,
  conflict,
  baseline,
  requireKnownReferences,
}: LLMProxyProfileValidationInput): LLMProxyProfileValidationError | null {
  if (!isRemote) return null;
  if (conflict) return "conflict";
  if (!hasLLMProxyBindings(bindings)) return null;
  if (authMode === "executor") return "auth_mode_required";
  const limits = catalog?.limits ?? DEFAULT_LIMITS;
  if (Object.keys(bindings).length > limits.max_agents) return "too_many_agents";
  if (
    new TextEncoder().encode(serializeLLMProxyBindings(bindings)).length > limits.max_config_bytes
  ) {
    return "too_large";
  }
  for (const [agentId, binding] of Object.entries(bindings)) {
    const error = validateProfileBinding({
      agentId,
      binding,
      saved: baseline?.[agentId],
      catalog,
      limits,
      selectedIds,
      agentEnvVars,
      referenceStatus,
      requireKnownReferences,
    });
    if (error) return error;
  }
  return null;
}

function validateProfileBinding({
  agentId,
  binding,
  saved,
  catalog,
  limits,
  selectedIds,
  agentEnvVars,
  referenceStatus,
  requireKnownReferences,
}: {
  agentId: string;
  binding: LLMProxyBindingDraft;
  saved?: LLMProxyBindingDraft;
  catalog: LLMProxyCatalog | null;
  limits: LLMProxyCatalogLimits;
  selectedIds: string[];
  agentEnvVars: Record<string, string | null>;
  referenceStatus?: Record<string, LLMProxyReferenceStatus>;
  requireKnownReferences?: boolean;
}): LLMProxyProfileValidationError | null {
  const unchanged =
    saved !== undefined && llmProxyBindingsEqual({ [agentId]: binding }, { [agentId]: saved });
  if (!unchanged) {
    const validation = validateLLMProxyBinding(agentId, binding, catalog, limits);
    if (validation) return validation;
  }
  if (hasLegacySelectionsForAgent(agentId, selectedIds, agentEnvVars)) {
    return "legacy_conflict";
  }
  const status = referenceStatus?.[agentId];
  if (status === "unavailable") return "reference_unavailable";
  if (requireKnownReferences && status !== "available") return "reference_unknown";
  return null;
}
