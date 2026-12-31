type TurnConfigOption = {
  id: string;
  name?: string;
  value: string;
  value_name?: string;
};

type TurnConfigSnapshot = {
  model?: string;
  provider?: string;
  config_options?: TurnConfigOption[];
  config_baseline?: Record<string, string>;
};

const TURN_CONFIG_SNAPSHOT_KEY = "runtime_config_snapshot";
const RUNTIME_MODEL_CONFIG_ID = "model";

function stringValue(value: unknown): string | null {
  return typeof value === "string" && value.trim() !== "" ? value : null;
}

function recordValue(value: unknown): Record<string, unknown> | null {
  return value && typeof value === "object" && !Array.isArray(value)
    ? (value as Record<string, unknown>)
    : null;
}

function parseConfigOption(value: unknown): TurnConfigOption | null {
  const option = recordValue(value);
  if (!option) return null;
  const id = stringValue(option.id);
  const selectedValue = stringValue(option.value);
  if (!id || !selectedValue) return null;
  return {
    id,
    name: stringValue(option.name) ?? undefined,
    value: selectedValue,
    value_name: stringValue(option.value_name) ?? undefined,
  };
}

function parseConfigBaseline(value: unknown): Record<string, string> | undefined {
  const baseline = recordValue(value);
  if (!baseline) return undefined;
  return Object.fromEntries(
    Object.entries(baseline).filter((entry): entry is [string, string] => {
      return typeof entry[1] === "string";
    }),
  );
}

function parseTurnConfigSnapshot(metadata: Record<string, unknown> | null | undefined) {
  const raw = recordValue(metadata?.[TURN_CONFIG_SNAPSHOT_KEY]);
  if (!raw) return null;
  return {
    model: stringValue(raw.model) ?? undefined,
    provider: stringValue(raw.provider) ?? undefined,
    config_options: Array.isArray(raw.config_options)
      ? raw.config_options.map(parseConfigOption).filter((option) => option !== null)
      : [],
    config_baseline: parseConfigBaseline(raw.config_baseline),
  } satisfies TurnConfigSnapshot;
}

function humanizeConfigKey(key: string): string {
  return key
    .replace(/[_-]+/g, " ")
    .replace(/([a-z0-9])([A-Z])/g, "$1 $2")
    .trim()
    .replace(/^./, (char) => char.toUpperCase());
}

function changedConfigOptions(snapshot: TurnConfigSnapshot): TurnConfigOption[] {
  const baseline = snapshot.config_baseline;
  return (snapshot.config_options ?? []).filter((option) => {
    if (option.id === RUNTIME_MODEL_CONFIG_ID) return false;
    return (
      baseline === undefined ||
      !Object.hasOwn(baseline, option.id) ||
      baseline[option.id] !== option.value
    );
  });
}

export function formatMessageSessionConfig(
  messageMetadata: Record<string, unknown> | null | undefined,
  turnMetadata: Record<string, unknown> | null | undefined,
): string | null {
  const snapshot = parseTurnConfigSnapshot(turnMetadata);
  const model =
    stringValue(turnMetadata?.model) ??
    snapshot?.model ??
    stringValue(messageMetadata?.model) ??
    null;
  if (!model) return null;
  if (!snapshot) return model;
  const provider = snapshot.provider;
  const details = changedConfigOptions(snapshot).map((option) => {
    const label = `${option.name ?? humanizeConfigKey(option.id)}: `;
    const value = option.value_name ?? option.value;
    return value.startsWith(label) ? value : `${label}${value}`;
  });
  const modelLabel = provider ? `${provider} · ${model}` : model;
  return details.length > 0 ? `${modelLabel} · ${details.join(" · ")}` : modelLabel;
}
