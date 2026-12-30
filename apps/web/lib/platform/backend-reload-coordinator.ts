import { isDocumentTouched } from "./document-interaction";

const AUTOMATIC_RELOAD_KEY = "kandev.backendReloadRecovery";
const AUTOMATIC_RELOAD_TTL_MS = 60_000;

export type BackendReloadSignal = "boot_id_changed" | "settings_interlock_rejected";

export type BackendReloadSnapshot = {
  reloadRequired: boolean;
  source: BackendReloadSignal | null;
  ownerCount: number;
  automaticReloadStarted: boolean;
};

export type AutomaticReloadOptions = {
  isTouched: () => boolean;
  getStorage: () => Pick<Storage, "getItem" | "setItem">;
  now: () => number;
  reload: () => void;
};

export type BackendReloadDiagnosticReporter = (source: BackendReloadSignal) => void;

export type BackendReloadCoordinator = {
  getSnapshot: () => BackendReloadSnapshot;
  subscribe: (listener: () => void) => () => void;
  signal: (source: BackendReloadSignal) => boolean;
  registerOwner: () => () => void;
  tryAutomaticReload: (options: AutomaticReloadOptions) => boolean;
  setDiagnosticReporter: (reporter: BackendReloadDiagnosticReporter | null) => void;
};

const INITIAL_SNAPSHOT: BackendReloadSnapshot = {
  reloadRequired: false,
  source: null,
  ownerCount: 0,
  automaticReloadStarted: false,
};

/**
 * Records the reload before it happens. Without a verified record the caller
 * must not reload, because nothing else bounds a loop across documents.
 */
function claimAutomaticReload({ getStorage, now }: AutomaticReloadOptions): boolean {
  try {
    const storage = getStorage();
    const attemptedAt = now();
    const previous = Number(storage.getItem(AUTOMATIC_RELOAD_KEY) ?? Number.NaN);
    const elapsed = attemptedAt - previous;
    if (elapsed >= 0 && elapsed < AUTOMATIC_RELOAD_TTL_MS) return false;
    storage.setItem(AUTOMATIC_RELOAD_KEY, String(attemptedAt));
    return storage.getItem(AUTOMATIC_RELOAD_KEY) === String(attemptedAt);
  } catch {
    return false;
  }
}

export function createBackendReloadCoordinator(
  options: {
    reporter?: BackendReloadDiagnosticReporter;
  } = {},
): BackendReloadCoordinator {
  let snapshot = INITIAL_SNAPSHOT;
  let reporter = options.reporter ?? null;
  let reportSent = false;
  const listeners = new Set<() => void>();

  const notify = () => {
    listeners.forEach((listener) => listener());
  };

  const report = (source: BackendReloadSignal) => {
    if (reportSent || !reporter) return;
    reportSent = true;
    try {
      reporter(source);
    } catch {
      // Diagnostics must never change the recovery state.
    }
  };

  const signal = (source: BackendReloadSignal): boolean => {
    if (snapshot.reloadRequired) return false;
    snapshot = { ...snapshot, reloadRequired: true, source };
    notify();
    report(source);
    return true;
  };

  const registerOwner = (): (() => void) => {
    let released = false;
    snapshot = { ...snapshot, ownerCount: snapshot.ownerCount + 1 };
    notify();

    return () => {
      if (released) return;
      released = true;
      snapshot = { ...snapshot, ownerCount: Math.max(0, snapshot.ownerCount - 1) };
      notify();
    };
  };

  const tryAutomaticReload = (options: AutomaticReloadOptions): boolean => {
    const eligible =
      snapshot.source === "boot_id_changed" &&
      snapshot.ownerCount === 0 &&
      !snapshot.automaticReloadStarted;
    if (!eligible || options.isTouched() || !claimAutomaticReload(options)) return false;
    snapshot = { ...snapshot, automaticReloadStarted: true };
    notify();
    options.reload();
    return true;
  };

  return {
    getSnapshot: () => snapshot,
    subscribe: (listener) => {
      listeners.add(listener);
      return () => listeners.delete(listener);
    },
    signal,
    registerOwner,
    tryAutomaticReload,
    setDiagnosticReporter: (nextReporter) => {
      reporter = nextReporter;
      if (snapshot.reloadRequired && snapshot.source) report(snapshot.source);
    },
  };
}

export const backendReloadCoordinator = createBackendReloadCoordinator();

export const getBackendReloadSnapshot = () => backendReloadCoordinator.getSnapshot();

export const subscribeToBackendReload = (listener: () => void) =>
  backendReloadCoordinator.subscribe(listener);

export const signalBackendReloadRequired = (source: BackendReloadSignal) =>
  backendReloadCoordinator.signal(source);

export const tryAutomaticBackendReload = () =>
  backendReloadCoordinator.tryAutomaticReload({
    isTouched: isDocumentTouched,
    getStorage: () => window.sessionStorage,
    now: Date.now,
    reload: () => window.location.reload(),
  });

export const registerBackendReloadOwner = () => backendReloadCoordinator.registerOwner();

export const setBackendReloadDiagnosticReporter = (
  reporter: BackendReloadDiagnosticReporter | null,
) => backendReloadCoordinator.setDiagnosticReporter(reporter);
