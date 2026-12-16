import {
  SCHEDULED_TURNS_BEHAVIOR,
  SCHEDULED_TURNS_VERSION,
  SHELL_OUTCOMES_BEHAVIOR,
  SHELL_OUTCOMES_VERSION,
} from "../protocol.js";
import { ScheduledTurnsBehavior } from "./scheduled-turns.js";
import { ShellOutcomesBehavior } from "./shell-outcomes.js";
import type { Behavior } from "./types.js";

const SCHEDULED_TURNS_MINIMUM_VERSION = { major: 2, minor: 5, patch: 1 };

/**
 * Scheduled turn observations require the native execution and automation
 * attribution events verified on OpenCode 2.5.1. Older runtimes keep the
 * shell-outcomes behavior without subscribing to unknown event types.
 */
export function supportsScheduledTurns(runtimeVersion: string): boolean {
  const match = /^(\d+)\.(\d+)\.(\d+)(?:\+[0-9A-Za-z.-]+)?$/.exec(runtimeVersion);
  if (!match) return false;
  const major = Number(match[1]);
  const minor = Number(match[2]);
  const patch = Number(match[3]);
  if (major !== SCHEDULED_TURNS_MINIMUM_VERSION.major) return false;
  if (minor !== SCHEDULED_TURNS_MINIMUM_VERSION.minor) {
    return minor > SCHEDULED_TURNS_MINIMUM_VERSION.minor;
  }
  return patch >= SCHEDULED_TURNS_MINIMUM_VERSION.patch;
}

/**
 * The production behavior list is compiled and static. Adding a behavior is an
 * explicit code change on both the plugin and receiver sides; the loader never
 * accepts a module name from configuration.
 */
export function productionBehaviors(runtimeVersion?: string): Behavior[] {
  const behaviors: Behavior[] = [new ShellOutcomesBehavior()];
  if (runtimeVersion === undefined || supportsScheduledTurns(runtimeVersion)) {
    behaviors.push(new ScheduledTurnsBehavior());
  }
  return behaviors;
}

export function behaviorRefs(behaviors: readonly Behavior[]): { id: string; version: number }[] {
  return behaviors.map((behavior) => ({ id: behavior.id, version: behavior.version }));
}

export {
  SCHEDULED_TURNS_BEHAVIOR,
  SCHEDULED_TURNS_VERSION,
  SHELL_OUTCOMES_BEHAVIOR,
  SHELL_OUTCOMES_VERSION,
};
