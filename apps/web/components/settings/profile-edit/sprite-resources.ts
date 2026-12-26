/** Sprites settings a profile stores. A blank resource keeps the provider default. */
export type SpriteResources = {
  version: string;
  cpus: string;
  memoryGb: string;
  diskGb: string;
  autoIdle: string;
  idleTimeoutMs: string;
};

const CONFIG_KEYS: Record<keyof SpriteResources, string> = {
  version: "sprites_version",
  cpus: "sprites_max_cpus",
  memoryGb: "sprites_max_ram_gb",
  diskGb: "sprites_max_disk_gb",
  autoIdle: "sprites_auto_idle",
  idleTimeoutMs: "sprites_idle_timeout_ms",
};

const FIELDS = Object.keys(CONFIG_KEYS) as Array<keyof SpriteResources>;

/** The only version with resources. Any other version is not stored. */
export const SPRITES_2 = "2";

/** `auto_idle` value that keeps a sprite running, so no idle delay applies. */
export const SPRITE_KEEP_RUNNING = "false";

export function parseSpriteResources(config?: Record<string, string>): SpriteResources {
  return Object.fromEntries(
    FIELDS.map((field) => [field, config?.[CONFIG_KEYS[field]]?.trim() ?? ""]),
  ) as SpriteResources;
}

export function applySpriteResources(
  config: Record<string, string>,
  isSprites: boolean,
  resources: SpriteResources,
): void {
  const configurable = isSprites && resources.version === SPRITES_2;
  for (const field of FIELDS) {
    const applies =
      configurable && !(field === "idleTimeoutMs" && resources.autoIdle === SPRITE_KEEP_RUNNING);
    if (applies && resources[field]) config[CONFIG_KEYS[field]] = resources[field];
    else delete config[CONFIG_KEYS[field]];
  }
}

export function spriteResourcesEqual(a: SpriteResources, b: SpriteResources): boolean {
  const saved = (resources: SpriteResources) => {
    const config: Record<string, string> = {};
    applySpriteResources(config, true, resources);
    return parseSpriteResources(config);
  };
  const [first, second] = [saved(a), saved(b)];
  return FIELDS.every((field) => first[field] === second[field]);
}
