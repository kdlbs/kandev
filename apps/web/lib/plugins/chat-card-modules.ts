import { fetchCardModule } from "./chat-card-api";
import { startReviewedModule } from "./chat-card-module";
import { ReviewedPluginLoadError, unloadPlugin } from "./host";
import { ApiError } from "@/lib/api/client";
import {
  normalizeCardEntries,
  type ChatCardEntry,
  type ChatCardFailure,
  type ChatCardState,
  type ChatCardVersion,
} from "./chat-card-types";
import type { CardRuntime, ModuleLoad, Session } from "./chat-card-session";

export type ModuleRuntimeHost = {
  isCurrentToken: (session: Session, token: number) => boolean;
  publishSession: (session: Session) => void;
  loseAccess: (session: Session) => void;
};

function emptyRuntime(): CardRuntime {
  return {
    component: null,
    loaded: null,
    moduleLoad: null,
    moduleFailure: null,
    attemptedTitle: null,
  };
}

export function runtimeOf(session: Session, id: string): CardRuntime {
  session.runtimes[id] ??= emptyRuntime();
  return session.runtimes[id];
}

export function retireRuntime(session: Session, id: string): void {
  const runtime = session.runtimes[id];
  if (!runtime) return;
  runtime.moduleLoad?.abort.abort();
  runtime.moduleLoad = null;
  if (runtime.loaded) unloadPlugin(runtime.loaded.id, { evictCache: true });
  runtime.loaded = null;
  runtime.component = null;
  runtime.moduleFailure = null;
}

export function retireLoadedRuntimes(session: Session): void {
  Object.keys(session.runtimes).forEach((id) => retireRuntime(session, id));
}

export function abortSessionWork(session: Session): void {
  Object.values(session.runtimes).forEach((runtime) => {
    runtime.moduleLoad?.abort.abort();
    runtime.moduleLoad = null;
  });
  session.trial?.abort.abort();
  session.trial = null;
}

function isForbidden(error: unknown): boolean {
  return error instanceof ApiError && error.status === 403;
}

function failureFrom(error: unknown, fallback: ChatCardFailure): ChatCardFailure {
  return error instanceof ReviewedPluginLoadError ? error.phase : fallback;
}

function entryForCard(
  state: ChatCardState | null,
  card: ChatCardVersion,
): ChatCardEntry | undefined {
  return normalizeCardEntries(state).find(
    (entry) => entry.card?.id === card.id && entry.card.digest === card.digest,
  );
}

function isStaleModuleLoad(
  session: Session,
  runtime: CardRuntime,
  load: ModuleLoad,
  host: ModuleRuntimeHost,
): boolean {
  return (
    load.abort.signal.aborted ||
    !host.isCurrentToken(session, load.token) ||
    runtime.moduleLoad !== load
  );
}

async function runLiveModuleLoad(
  session: Session,
  entryId: string,
  card: ChatCardVersion,
  load: ModuleLoad,
  host: ModuleRuntimeHost,
) {
  const runtime = runtimeOf(session, entryId);
  try {
    const response = await fetchCardModule(session.workspaceId, card.digest, load.abort.signal);
    const component = await startReviewedModule({
      card,
      hostFactory: session.hostFactory,
      response,
      signal: load.abort.signal,
    });
    if (isStaleModuleLoad(session, runtime, load, host)) return;
    if (!entryForCard(session.state, card)?.card) return;
    runtime.loaded = { id: card.id, digest: card.digest, component };
    runtime.component = component;
    runtime.moduleFailure = null;
  } catch (error) {
    if (isStaleModuleLoad(session, runtime, load, host)) return;
    if (isForbidden(error)) {
      host.loseAccess(session);
      return;
    }
    if (entryForCard(session.state, card)?.card) {
      runtime.moduleFailure = failureFrom(error, "load");
    }
  } finally {
    if (runtime.moduleLoad === load) runtime.moduleLoad = null;
    if (host.isCurrentToken(session, load.token)) host.publishSession(session);
  }
}

function ensureLiveModule(
  session: Session,
  card: ChatCardVersion,
  id: string,
  host: ModuleRuntimeHost,
): void {
  const runtime = runtimeOf(session, id);
  if (runtime.loaded?.id === card.id && runtime.loaded.digest === card.digest) {
    runtime.component = runtime.loaded.component;
    runtime.moduleFailure = null;
    return;
  }
  if (runtime.moduleLoad?.id === card.id && runtime.moduleLoad.digest === card.digest) return;
  runtime.moduleLoad?.abort.abort();
  runtime.component = null;
  runtime.moduleFailure = null;
  const load: ModuleLoad = {
    id: card.id,
    digest: card.digest,
    token: session.token,
    abort: new AbortController(),
  };
  runtime.moduleLoad = load;
  void runLiveModuleLoad(session, id, card, load, host);
}

export function syncCardModules(
  session: Session,
  next: ChatCardState,
  host: ModuleRuntimeHost,
): void {
  const entries = normalizeCardEntries(next);
  const ids = new Set(entries.map((entry) => entry.id));
  for (const id of Object.keys(session.runtimes)) {
    if (!ids.has(id)) {
      retireRuntime(session, id);
      delete session.runtimes[id];
    }
  }
  for (const entry of entries) {
    if (!entry.card) {
      retireRuntime(session, entry.id);
      continue;
    }
    if (entry.pending) continue;
    ensureLiveModule(session, entry.card, entry.id, host);
  }
}

export function retryCardModule(session: Session, id: string, host: ModuleRuntimeHost): boolean {
  const entry = normalizeCardEntries(session.state).find((candidate) => candidate.id === id);
  if (!entry?.card) return false;
  retireRuntime(session, id);
  ensureLiveModule(session, entry.card, id, host);
  return true;
}
