const databaseName = "kandev-browser-binding";
const proofStore = "proof";
const proofKey = "bootstrap";
const transport = "/api/v1/auth/browser";

export class BrowserReadbackError extends Error {
  constructor(
    readonly isolationRequired: boolean,
    readonly credentialMissing = false,
  ) {
    super("Browser credential readback failed");
  }
}

function openProofDatabase(factory: IDBFactory): Promise<IDBDatabase> {
  const { promise, resolve, reject } = Promise.withResolvers<IDBDatabase>();
  const request = factory.open(databaseName, 1);
  let blocked = false;
  request.onblocked = () => {
    blocked = true;
    reject(new BrowserReadbackError(true));
  };
  request.onupgradeneeded = () => request.result.createObjectStore(proofStore);
  request.onerror = () => reject(new BrowserReadbackError(true));
  request.onsuccess = () => {
    if (blocked) request.result.close();
    else resolve(request.result);
  };
  return promise;
}

// A read/write transaction serializes first use across tabs. Do not send a
// secret until its transaction committed, and never replace a corrupt value.
export async function savedBrowserSecret(factory: IDBFactory, crypto: Crypto): Promise<string> {
  const database = await openProofDatabase(factory);
  try {
    const { promise, resolve, reject } = Promise.withResolvers<string>();
    const tx = database.transaction(proofStore, "readwrite");
    const store = tx.objectStore(proofStore);
    const read = store.get(proofKey);
    let secret = "";
    tx.onabort = () => reject(new BrowserReadbackError(true));
    tx.oncomplete = () => resolve(secret);
    read.onsuccess = () => {
      const existing: unknown = read.result;
      if (typeof existing === "string" && /^[A-Za-z0-9_-]{43}$/.test(existing)) {
        secret = existing;
        return;
      }
      if (existing !== undefined) {
        tx.abort();
        return;
      }
      try {
        const bytes = crypto.getRandomValues(new Uint8Array(32));
        secret = btoa(String.fromCharCode(...bytes))
          .replaceAll("+", "-")
          .replaceAll("/", "_")
          .replace(/=+$/, "");
        store.add(secret, proofKey);
      } catch {
        tx.abort();
      }
    };
    return await promise;
  } finally {
    database.close();
  }
}

function post(fetcher: typeof fetch, route: string, values: Record<string, string>) {
  return fetcher(`${transport}/${route}`, {
    method: "POST",
    cache: "no-store",
    credentials: "same-origin",
    redirect: "error",
    headers: { "Content-Type": "application/json" },
    body: JSON.stringify(values),
  });
}

export async function readBrowserBoot(win: Window, fetcher: typeof fetch): Promise<unknown> {
  try {
    if (!win.indexedDB) throw new BrowserReadbackError(true);
    const secret = await savedBrowserSecret(win.indexedDB, win.crypto);
    const path = win.location.pathname;
    let response = await post(fetcher, "readback", { secret, path });
    if (response.status === 428) {
      const binding = await post(fetcher, "binding", { secret });
      if (binding.status !== 204) throw await responseError(binding);
      response = await post(fetcher, "readback", { secret, path });
    }
    if (!response.ok) throw await responseError(response);
    const payload: unknown = response.status === 204 ? undefined : await response.json();
    await attemptCausalCleanup(fetcher, secret);
    return payload;
  } catch (error) {
    if (error instanceof BrowserReadbackError) throw error;
    throw new BrowserReadbackError(false);
  }
}

async function responseError(response: Response) {
  if (response.status !== 409) return new BrowserReadbackError(false);
  const body: unknown = await response.json().catch(() => undefined);
  const missing =
    !!body &&
    typeof body === "object" &&
    "code" in body &&
    body.code === "browser_credential_missing";
  return new BrowserReadbackError(true, missing);
}

async function attemptCausalCleanup(fetcher: typeof fetch, secret: string) {
  try {
    const observation = await post(fetcher, "cleanup", { secret });
    if (observation.status === 409) throw await responseError(observation);
    if (!observation.ok) return;
    const data = (await observation.json()) as { challenge?: unknown };
    if (typeof data.challenge !== "string" || !data.challenge) return;
    await post(fetcher, "cleanup/confirm", { secret, challenge: data.challenge });
  } catch (error) {
    if (error instanceof BrowserReadbackError) throw error;
    // The server retains delivery reservations without a successful confirmation.
  }
}
