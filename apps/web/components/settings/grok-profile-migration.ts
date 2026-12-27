import type { AgentProfile } from "@/lib/types/agent-profile";
import type { Agent, ConfigOptionEntry } from "@/lib/types/http";

export const GROK_AGENT_NAME = "grok-acp";
export const CURSOR_AGENT_NAME = "cursor-acp";
export const MIGRATION_SOURCE_PARAM = "from";

/** Opens an unsaved Grok draft. Only the source profile ID travels. */
export function grokMigrationHref(sourceProfileId: string): string {
  const source = encodeURIComponent(sourceProfileId);
  return `/settings/agents/${GROK_AGENT_NAME}?mode=create&${MIGRATION_SOURCE_PARAM}=${source}`;
}

/** Undefined: not a migration draft. Null: the requested source is unavailable. */
export function findMigrationSource(
  agentName: string,
  sourceProfileId: string | null,
  savedAgents: Agent[],
): AgentProfile | null | undefined {
  if (agentName !== GROK_AGENT_NAME || !sourceProfileId) return undefined;
  const cursor = savedAgents.find((agent) => agent.name === CURSOR_AGENT_NAME);
  return cursor?.profiles.find((profile) => profile.id === sourceProfileId) ?? null;
}

/**
 * A migration draft starts without a model, so it cannot be saved until the
 * source model is matched or the user chooses a replacement.
 */
export function withMigrationDraft<T extends { profiles: { model: string }[] }>(
  draft: T | null,
  source: AgentProfile | null | undefined,
): T | null {
  if (!draft || !source) return draft;
  return { ...draft, profiles: draft.profiles.map((profile) => ({ ...profile, model: "" })) };
}

export type ModelSelection = { model: string; options: Record<string, string> };

/**
 * Mirrors `acpcompat.ParseVariantModelID`: a malformed or ambiguous ID stays
 * unchanged rather than guessing at a model or option value.
 */
export function parseVariantModelId(modelId: string): ModelSelection {
  const unchanged = { model: modelId, options: {} };
  const open = modelId.lastIndexOf("[");
  if (open <= 0 || !modelId.endsWith("]")) return unchanged;
  const encoded = modelId.slice(open + 1, -1).trim();
  if (!encoded) return unchanged;

  const options = new Map<string, string>();
  for (const part of encoded.split(",")) {
    const cut = part.indexOf("=");
    const key = part.slice(0, cut).trim();
    const value = part.slice(cut + 1).trim();
    if (cut < 0 || !key || !value || options.has(key)) return unchanged;
    options.set(key, value);
  }
  return { model: modelId.slice(0, open), options: Object.fromEntries(options) };
}

/** Mirrors `acpcompat.MigrateCursorModel`: explicit options win over the variant ID. */
export function migrateCursorModel(
  modelId: string,
  configOptions: Record<string, string> = {},
): ModelSelection {
  const variant = parseVariantModelId(modelId);
  return { model: variant.model, options: { ...variant.options, ...configOptions } };
}

const GROK_OPTION_IDS = new Map([
  ["effort", "reasoning_effort"],
  ["reasoning_effort", "reasoning_effort"],
  ["fast", "fast"],
]);

/** Keeps only the values Grok advertises verbatim for the selected model. */
export function matchGrokOptions(
  options: Record<string, string>,
  advertised: ConfigOptionEntry[],
): { applied: Record<string, string>; dropped: string[] } {
  const applied: Record<string, string> = {};
  const dropped: string[] = [];
  for (const [key, value] of Object.entries(options)) {
    const target = GROK_OPTION_IDS.get(key);
    const option = advertised.find((candidate) => candidate.id === target);
    if (target && option?.options?.some((choice) => choice.value === value)) {
      applied[target] = value;
    } else {
      dropped.push(key);
    }
  }
  return { applied, dropped };
}

type SettingRule = [string, (source: AgentProfile) => boolean];

const RUN_EVERYTHING_FLAG = "--force";

function enabledFlags(source: AgentProfile): string[] {
  return (source.cliFlags ?? []).filter((flag) => flag.enabled).map((flag) => flag.flag.trim());
}

// Each entry names a setting; its value is never read into the draft.
const OMITTED_SETTING_RULES: SettingRule[] = [
  ["agents:grokOmittedRunEverything", (s) => enabledFlags(s).includes(RUN_EVERYTHING_FLAG)],
  ["agents:grokOmittedCliFlags", (s) => enabledFlags(s).some((f) => f !== RUN_EVERYTHING_FLAG)],
  ["agents:grokOmittedEnvVars", (s) => (s.envVars?.length ?? 0) > 0],
  ["agents:grokOmittedCursorMcpAuth", (s) => s.cursorMcpAuthEnabled ?? true],
  ["agents:grokOmittedCursorPluginsMcp", (s) => s.cursorPluginsMcpEnabled ?? true],
  [
    "agents:grokOmittedMcpSelection",
    (s) => s.mcpSelectionMode === "selected" || (s.mcpSelectedServers?.length ?? 0) > 0,
  ],
  ["agents:grokOmittedCommandPrefix", (s) => Boolean(s.commandPrefix?.trim())],
  ["agents:grokOmittedProvider", (s) => Boolean(s.providerKind) && s.providerKind !== "native"],
  ["agents:grokOmittedFallbackModel", (s) => Boolean(s.fallbackModel)],
  ["agents:grokOmittedAutoFallback", (s) => Boolean(s.autoFallback)],
  ["agents:grokOmittedRequireExactModel", (s) => Boolean(s.requireExactModel)],
  ["agents:grokOmittedAutoApprove", (s) => Boolean(s.autoApprove)],
  ["agents:grokOmittedCliPassthrough", (s) => Boolean(s.cliPassthrough)],
  ["agents:grokOmittedMode", (s) => Boolean(s.mode)],
];

/** Translation keys for the source settings a Grok draft does not receive. */
export function omittedSettingKeys(source: AgentProfile): string[] {
  return OMITTED_SETTING_RULES.filter(([, applies]) => applies(source)).map(([key]) => key);
}
