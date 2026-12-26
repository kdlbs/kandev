/** The Sprites 2 settings a profile stores. A blank value keeps the provider default. */
export type SpriteResources = {
  cpus: string;
  memoryGb: string;
  diskGb: string;
  autoIdle: string;
  idleTimeoutMs: string;
};

const CONFIG_KEYS: Record<keyof SpriteResources, string> = {
  cpus: "sprites_max_cpus",
  memoryGb: "sprites_max_ram_gb",
  diskGb: "sprites_max_disk_gb",
  autoIdle: "sprites_auto_idle",
  idleTimeoutMs: "sprites_idle_timeout_ms",
};

const FIELDS = Object.keys(CONFIG_KEYS) as Array<keyof SpriteResources>;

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
  for (const field of FIELDS) {
    const applies =
      isSprites && !(field === "idleTimeoutMs" && resources.autoIdle === SPRITE_KEEP_RUNNING);
    if (applies && resources[field]) config[CONFIG_KEYS[field]] = resources[field];
    else delete config[CONFIG_KEYS[field]];
  }
}

export function spriteResourcesEqual(a: SpriteResources, b: SpriteResources): boolean {
  return FIELDS.every((field) => a[field] === b[field]);
}
