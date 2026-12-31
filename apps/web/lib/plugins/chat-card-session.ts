import type { ComponentType } from "react";
import type { PluginHostFactory } from "./host";
import type { ChatCardFailure, ChatCardState, ChatCardVersion } from "./chat-card-types";

export type Claim = { operation: string; handle: string; target: ChatCardVersion };
export type ModuleLoad = { id: string; digest: string; token: number; abort: AbortController };
export type LoadedModule = { id: string; digest: string; component: ComponentType };
export type TrialRun = {
  id: string;
  operation: string;
  kind: "apply" | "rollback";
  target: ChatCardVersion;
  handle?: string;
  stage: "claiming" | "starting" | "confirming";
  abort: AbortController;
};
export type TrialStep = {
  token: number;
  trial: TrialRun;
  claim: Claim;
  entry: Response;
  target: ChatCardVersion;
};
export type CardRuntime = {
  component: ComponentType | null;
  loaded: LoadedModule | null;
  moduleLoad: ModuleLoad | null;
  moduleFailure: ChatCardFailure | null;
  attemptedTitle: string | null;
};
export type Session = {
  token: number;
  workspaceId: string;
  accountId: string | null;
  hostFactory: PluginHostFactory;
  connected: boolean;
  fetchFailed: boolean;
  state: ChatCardState | null;
  stateRequest: number;
  refreshing: boolean;
  refreshQueued: boolean;
  runtimes: Record<string, CardRuntime>;
  trial: TrialRun | null;
  refusedOperations: Record<string, true>;
  removedOperations: Record<string, string | undefined>;
  removedPages: Record<string, number>;
  undoing: boolean;
  removing: boolean;
  answering: boolean;
  pollTimer: ReturnType<typeof setTimeout> | null;
  fetchRetryTimer: ReturnType<typeof setTimeout> | null;
  fetchRetryAttempt: number;
  unsubscribeHint: (() => void) | null;
};
export type BridgeClient = { on(event: string, handler: () => void): () => void } | null;
