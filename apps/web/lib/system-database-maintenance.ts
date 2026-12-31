type Listener = () => void;

const listeners = new Set<Listener>();

/** Announces that database maintenance progress changed. Content-free. */
export function emitSystemDatabaseMaintenanceUpdated(): void {
  for (const listener of [...listeners]) listener();
}

export function subscribeSystemDatabaseMaintenanceUpdated(listener: Listener): () => void {
  listeners.add(listener);
  return () => {
    listeners.delete(listener);
  };
}
