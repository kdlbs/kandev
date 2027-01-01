import { useCallback, useEffect, useRef, useState } from "react";
import { isPersistenceUnavailableError } from "@/lib/api/temporary-read-error";
import { t } from "@/lib/i18n";

const PERSISTENCE_RETRY_DELAYS_MS = [1_000, 2_000, 4_000, 8_000];

/** Every automatic retry was rejected before the change could be stored. */
export class StoragePersistenceBusyError extends Error {}

function abortError(): DOMException {
  return new DOMException("The operation was aborted", "AbortError");
}

function waitForRetry(delayMs: number, signal: AbortSignal): Promise<void> {
  return new Promise((resolve, reject) => {
    if (signal.aborted) {
      reject(abortError());
      return;
    }
    const timer = setTimeout(() => {
      signal.removeEventListener("abort", cancel);
      resolve();
    }, delayMs);
    const cancel = () => {
      clearTimeout(timer);
      signal.removeEventListener("abort", cancel);
      reject(abortError());
    };
    signal.addEventListener("abort", cancel, { once: true });
  });
}

async function retryPersistenceUnavailable<T>(
  request: () => Promise<T>,
  signal: AbortSignal,
  onRetrying: () => void,
): Promise<T> {
  for (let retryIndex = 0; ; retryIndex += 1) {
    try {
      if (signal.aborted) throw abortError();
      const response = await request();
      if (signal.aborted) throw abortError();
      return response;
    } catch (error) {
      if (signal.aborted) throw abortError();
      if (!isPersistenceUnavailableError(error)) throw error;
      const delay = PERSISTENCE_RETRY_DELAYS_MS[retryIndex];
      if (delay === undefined) {
        throw new StoragePersistenceBusyError(t("system:storagePersistenceFailed"));
      }
      onRetrying();
      await waitForRetry(delay, signal);
    }
  }
}

export function useStoragePersistenceRetry() {
  const [retrying, setRetrying] = useState(false);
  const controllers = useRef(new Set<AbortController>());

  useEffect(
    () => () => {
      for (const controller of controllers.current) controller.abort();
      controllers.current.clear();
    },
    [],
  );

  const retry = useCallback(async <T>(request: () => Promise<T>) => {
    const controller = new AbortController();
    controllers.current.add(controller);
    try {
      return await retryPersistenceUnavailable(request, controller.signal, () => setRetrying(true));
    } finally {
      controllers.current.delete(controller);
      if (!controller.signal.aborted) setRetrying(false);
    }
  }, []);

  return { retry, retrying };
}
