import { AutomaticControl, type ControlRuntime } from "./automatic-control.js";
import {
  CONTEXT_WINDOW_BEHAVIOR,
  CONTEXT_WINDOW_VERSION,
  SCHEDULED_TURNS_BEHAVIOR,
  SCHEDULED_TURNS_VERSION,
  SHELL_OUTCOMES_BEHAVIOR,
  SHELL_OUTCOMES_VERSION,
} from "../protocol.js";
import { ContextWindowBehavior, type ContextModelLimitLookup } from "./context-window.js";
import { ScheduledTurnsBehavior } from "./scheduled-turns.js";
import { ShellOutcomesBehavior } from "./shell-outcomes.js";
import type { Behavior } from "./types.js";

const SCHEDULED_TURNS_MINIMUM_VERSION = { major: 2, minor: 5, patch: 1 };
const CONTEXT_WINDOW_MINIMUM_VERSION = { major: 2, minor: 5, patch: 1 };

function supportsMinimumVersion(
  runtimeVersion: string,
  minimum: { readonly major: number; readonly minor: number; readonly patch: number },
): boolean {
  const match = /^(\d+)\.(\d+)\.(\d+)(?:\+[0-9A-Za-z.-]+)?$/.exec(runtimeVersion);
  if (!match) return false;
  const major = Number(match[1]);
  const minor = Number(match[2]);
  const patch = Number(match[3]);
  if (major !== minimum.major) return false;
  if (minor !== minimum.minor) {
    return minor > minimum.minor;
  }
  return patch >= minimum.patch;
}

/**
 * Scheduled turn observations require the native execution and automation
 * attribution events verified on OpenCode 2.5.1. Older runtimes keep the
 * shell-outcomes behavior without subscribing to unknown event types.
 */
export function supportsScheduledTurns(runtimeVersion: string): boolean {
  return supportsMinimumVersion(runtimeVersion, SCHEDULED_TURNS_MINIMUM_VERSION);
}

/** Context measurements require the step events verified on OpenCode 2.5.1. */
export function supportsContextWindow(runtimeVersion: string): boolean {
  return supportsMinimumVersion(runtimeVersion, CONTEXT_WINDOW_MINIMUM_VERSION);
}

export interface ProductionBehaviorOptions {
  readonly runtime?: ControlRuntime;
  readonly lookupModelLimit?: ContextModelLimitLookup;
}

/**
 * The production behavior list is compiled and static. Adding a behavior is an
 * explicit code change on both the plugin and receiver sides; the loader never
 * accepts a module name from configuration.
 */
export function productionBehaviors(
  runtimeVersion?: string,
  options: ProductionBehaviorOptions = {},
): Behavior[] {
  const behaviors: Behavior[] = [
    new ShellOutcomesBehavior(
      supportsMinimumVersion(runtimeVersion ?? "", { major: 2, minor: 6, patch: 7 })
        ? options.runtime
        : undefined,
    ),
  ];
  // Control is not gated on the release: its prepare step proves the primitives.
  const control = options.runtime ? new AutomaticControl(options.runtime) : undefined;
  if (control) behaviors.push(control);
  if (runtimeVersion === undefined || supportsScheduledTurns(runtimeVersion)) {
    behaviors.push(new ScheduledTurnsBehavior((id) => control?.paused(id) ?? false));
  }
  if (runtimeVersion === undefined || supportsContextWindow(runtimeVersion)) {
    behaviors.push(
      new ContextWindowBehavior(
        options.lookupModelLimit === undefined
          ? {}
          : { lookupModelLimit: options.lookupModelLimit },
      ),
    );
  }
  return behaviors;
}

export function behaviorRefs(behaviors: readonly Behavior[]): { id: string; version: number }[] {
  return behaviors.map((behavior) => ({ id: behavior.id, version: behavior.version }));
}

export {
  CONTEXT_WINDOW_BEHAVIOR,
  CONTEXT_WINDOW_VERSION,
  SCHEDULED_TURNS_BEHAVIOR,
  SCHEDULED_TURNS_VERSION,
  SHELL_OUTCOMES_BEHAVIOR,
  SHELL_OUTCOMES_VERSION,
};
