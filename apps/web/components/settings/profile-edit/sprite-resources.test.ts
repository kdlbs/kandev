import { describe, expect, it } from "vitest";
import {
  applySpriteResources,
  parseSpriteResources,
  spriteResourcesEqual,
} from "./sprite-resources";

const SAVED = {
  sprites_version: "2",
  sprites_max_cpus: "4",
  sprites_max_ram_gb: "16",
  sprites_max_disk_gb: "250",
  sprites_auto_idle: "suspend",
  sprites_idle_timeout_ms: "300000",
};

describe("sprite resources", () => {
  it("round-trips saved values and keeps unrelated config", () => {
    const config: Record<string, string> = { git_user_name: "Test" };
    applySpriteResources(config, true, parseSpriteResources(SAVED));
    expect(config).toEqual({ git_user_name: "Test", ...SAVED });
  });

  it("removes a value set back to the provider default", () => {
    const config: Record<string, string> = { ...SAVED };
    applySpriteResources(config, true, { ...parseSpriteResources(SAVED), memoryGb: "" });
    expect(config).not.toHaveProperty("sprites_max_ram_gb");
  });

  it("drops the idle delay when the sprite keeps running", () => {
    const config: Record<string, string> = { ...SAVED };
    applySpriteResources(config, true, { ...parseSpriteResources(SAVED), autoIdle: "false" });
    expect(config.sprites_auto_idle).toBe("false");
    expect(config).not.toHaveProperty("sprites_idle_timeout_ms");
  });

  it("drops resources on Sprites 1 and ignores the hidden values", () => {
    const config: Record<string, string> = { ...SAVED };
    const resources = { ...parseSpriteResources(SAVED), version: "1" };
    applySpriteResources(config, true, resources);
    expect(config).toEqual({});
    expect(spriteResourcesEqual(resources, parseSpriteResources())).toBe(true);
  });

  it("writes nothing for other executors", () => {
    const config: Record<string, string> = { ...SAVED };
    applySpriteResources(config, false, parseSpriteResources(SAVED));
    expect(config).toEqual({});
  });
});
