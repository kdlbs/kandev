import type { BehaviorConfig, Observation, ObservationPayload } from "../protocol.js";

export interface BehaviorContext {
  readonly signal: AbortSignal;
  emit(payload: ObservationPayload, nativeSessionId: string, nativeGeneration: number): void;
  log: (event: string, fields?: Record<string, unknown>) => void;
}

/**
 * One compiled behavior module. The core owns transport, configuration
 * revisioning, and lifecycle; a behavior owns its payload and claim semantics.
 */
export interface Behavior {
  readonly id: string;
  readonly version: number;
  /** Conversation-scoped identities stay stable across launch-lease changes. */
  readonly commandWait?: boolean;
  readonly stableEventIdentity?: boolean;
  readonly eventTypes: readonly string[];
  /**
   * Install what the behavior needs before it is offered to the host. A behavior
   * that returns false holds nothing and is not offered.
   */
  prepare?(log: BehaviorContext["log"]): Promise<boolean>;
  start(context: BehaviorContext): void | Promise<void>;
  configure(config: BehaviorConfig): void;
  handleEvent?: (event: {
    readonly id?: unknown;
    readonly type: string;
    readonly data?: unknown;
    readonly created?: unknown;
  }) => void;
  /** Stable payload identity inside this behavior version. */
  observationKey(
    payload: ObservationPayload,
    nativeSessionId: string,
    nativeGeneration: number,
  ): string;
  /** Report a locally detected or delivery-level gap for this behavior. */
  handleDeliveryGap?(observation: Observation, reason: string): void;
  /** Report that the host durably accepted one observation. */
  handleDeliveryAccepted?(observation: Observation): void;
  dispose?(): void;
}
