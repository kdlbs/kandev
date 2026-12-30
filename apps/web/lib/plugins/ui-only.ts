import { useSyncExternalStore } from "react";
import { fetchJson, fetchResponse } from "@/lib/api/client";
import { generateUUID } from "@/lib/utils";
import {
  loadReviewedPlugin,
  retirePublishedPlugin,
  unloadPlugin,
  type PluginHostFactory,
} from "./host";

export type Descriptor = { Version: string; Digest: string; Source: string; DisplayName?: string };
type Selection = { ID: string; Installation: string; Revision: number };
type Active = Selection & Pick<Descriptor, "Version" | "Digest">;
export type InstalledUI = Selection & {
  Current?: Descriptor;
  Pending?: Descriptor;
  Previous?: Descriptor;
  Enabled: boolean;
  Removing: boolean;
  Repair?: boolean;
  Operation: string;
  Outcome: string;
};
type Inventory<T> = { Schema: number; Items: T[]; Blocked: boolean };
type Phase = "trying" | "failed" | "loaded" | "loading";
export type UILoadStatus = { phase: Phase; version?: string; digest?: string };
type Snapshot = {
  items: InstalledUI[];
  loaded: boolean;
  blocked: boolean;
  status: Record<string, UILoadStatus>;
};
const empty: Snapshot = { items: [], loaded: false, blocked: false, status: {} };
const listeners = new Set<() => void>();
let snapshot = empty;
function publish(next: Snapshot) {
  snapshot = next;
  listeners.forEach((listener) => listener());
}
function subscribe(listener: () => void) {
  listeners.add(listener);
  return () => {
    listeners.delete(listener);
  };
}
export function useUIInventory() {
  return useSyncExternalStore(subscribe, () => snapshot);
}
const base = "/api/plugins";
function endpoint(id: string) {
  return base + "/" + encodeURIComponent(id) + "/ui-only/";
}
async function inventory<T>(path: string) {
  const response = await fetchJson<Inventory<T>>(base + "/ui-only/v1/" + path, {
    cache: "no-store",
  });
  if (response?.Schema !== 1 || !Array.isArray(response.Items))
    throw new Error("Unsupported inventory");
  return response;
}
function post<T>(id: string, action: string, body: unknown) {
  return fetchJson<T>(endpoint(id) + action, {
    init: { method: "POST", body: JSON.stringify(body) },
  });
}
async function loadEntry(
  id: string,
  response: Response,
  factory: PluginHostFactory,
  load: { confirm: () => Promise<void>; current: () => boolean; signal: AbortSignal },
) {
  if (!response.headers.get("content-type")?.startsWith("text/javascript"))
    throw new Error("Invalid entry");
  const blob = await response.blob();
  if (!load.current()) throw new Error("Stale entry");
  const url = URL.createObjectURL(blob);
  try {
    await loadReviewedPlugin({ id, name: id, bundleUrl: url }, factory, load);
  } finally {
    URL.revokeObjectURL(url);
  }
}
type Trial = {
  abort: AbortController;
  expected: Active;
  record: InstalledUI;
  operation?: string;
  cancel?: () => void;
};
type ActiveLoad = { entry: Active; abort: AbortController };
const trials = new Map<string, Trial>();
const loaded = new Map<string, string>();
const loading = new Map<string, ActiveLoad>();
let owner: PluginHostFactory | undefined;
let canManage = false;
let request = 0;
function status(id: string, phase?: Phase, entry?: Pick<Descriptor, "Version" | "Digest">) {
  const state = { ...snapshot.status };
  if (phase) state[id] = { phase, version: entry?.Version, digest: entry?.Digest };
  else delete state[id];
  publish({ ...snapshot, status: state });
}
function retire(id: string) {
  loading.get(id)?.abort.abort();
  loading.delete(id);
  loaded.delete(id);
  unloadPlugin(id, { evictCache: true });
  status(id);
}
export function stopUI() {
  request++;
  owner = undefined;
  for (const id of trials.keys()) abandonTrial(id);
  for (const id of loading.keys()) retire(id);
  for (const id of loaded.keys()) retire(id);
  publish(empty);
}
export function startUI(factory: PluginHostFactory, admin: boolean) {
  stopUI();
  owner = factory;
  canManage = admin;
  void refreshUI();
}
function key(a: Active) {
  return a.Installation + "/" + a.Digest;
}
function sameEntry(a: Active | undefined, b: Active) {
  return a?.Revision === b.Revision && key(a) === key(b);
}
async function confirmActive(entry: Active) {
  const active = await inventory<Active>("active");
  if (
    active.Blocked ||
    !active.Items.some((item) => item.ID === entry.ID && sameEntry(item, entry))
  )
    throw new Error("Retired entry");
}
async function activate(a: Active, factory: PluginHostFactory) {
  const id = a.ID;
  if (trials.has(id) || loaded.get(id) === key(a) || loading.has(id)) return;
  const load: ActiveLoad = { entry: a, abort: new AbortController() };
  loading.set(id, load);
  status(id, "loading", a);
  const current = () => owner === factory && loading.get(id) === load && !trials.has(id);
  try {
    const response = await fetchResponse(
      endpoint(id) + "active/" + a.Installation + "/" + a.Revision + "/" + a.Digest,
      { cache: "no-store", init: { signal: load.abort.signal } },
    );
    await loadEntry(id, response, factory, {
      confirm: () => confirmActive(a),
      current,
      signal: load.abort.signal,
    });
    if (current()) {
      loaded.set(id, key(a));
      status(id, "loaded");
    }
  } catch {
    if (current()) status(id, "failed", a);
  } finally {
    if (loading.get(id) === load) loading.delete(id);
  }
}
function reconcileTrials(active: Inventory<Active> | null, byID: Map<string, Active>) {
  for (const [id, trial] of trials) {
    const a = byID.get(id);
    const r = trial.record;
    const baseline = a
      ? r.Enabled &&
        a.Revision === r.Revision &&
        a.Installation === r.Installation &&
        a.Digest === r.Current?.Digest
      : !r.Enabled || r.Repair;
    const ownPromotion = !!trial.operation && sameEntry(a, trial.expected);
    if (!active || active.Blocked || (!baseline && !ownPromotion)) abandonTrial(id);
  }
}
async function refreshActive(factory: PluginHostFactory, generation: number) {
  const active = await inventory<Active>("active").catch(() => null);
  if (generation !== request) return;
  const entries = active?.Blocked ? [] : (active?.Items ?? []);
  const byID = new Map(entries.map((a) => [a.ID, a]));
  reconcileTrials(active, byID);
  for (const [id, load] of loading) {
    if (!sameEntry(byID.get(id), load.entry)) retire(id);
  }
  for (const [id, old] of loaded) {
    const a = byID.get(id);
    if (a && key(a) === old) continue;
    if (trials.has(id)) {
      loaded.delete(id);
      retirePublishedPlugin(id);
    } else retire(id);
  }
  await Promise.all(entries.map((a) => activate(a, factory)));
}
async function refreshAdmin(generation: number) {
  const admin = await inventory<InstalledUI>("admin").catch(() => null);
  if (generation !== request) return;
  const items = admin?.Items ?? [];
  for (const [id, trial] of trials) {
    const item = items.find((r) => r.ID === id);
    if (
      admin?.Blocked ||
      !item ||
      item.Removing ||
      item.Installation !== trial.record.Installation ||
      (item.Revision !== trial.record.Revision &&
        (!trial.operation || item.Operation !== trial.operation))
    )
      abandonTrial(id);
  }
  publish({ ...snapshot, items, loaded: true, blocked: !!admin?.Blocked });
}
export async function refreshUI() {
  if (!owner) return;
  const generation = ++request;
  await Promise.all([refreshActive(owner, generation), canManage && refreshAdmin(generation)]);
}
function command(r: InstalledUI, d?: Descriptor) {
  return {
    Installation: r.Installation,
    Revision: r.Revision,
    Digest: d?.Digest ?? "",
    Operation: generateUUID(),
  };
}
export async function retireUI(r: InstalledUI, action: "discard" | "disable" | "remove") {
  try {
    await post(
      r.ID,
      action,
      command(r, action === "discard" ? r.Pending : (r.Current ?? r.Pending)),
    );
  } finally {
    await refreshUI();
  }
}
function abandonTrial(id: string) {
  const trial = trials.get(id);
  if (!trial) return;
  trials.delete(id);
  trial.abort.abort();
  trial.cancel?.();
  status(id, loaded.has(id) ? "loaded" : undefined);
}
export function cancelUI(id: string) {
  abandonTrial(id);
  void refreshUI();
}
async function promote(
  r: InstalledUI,
  d: Descriptor,
  body: ReturnType<typeof command> & { Handle: string },
) {
  const matches = (item?: InstalledUI) =>
    item?.Installation === r.Installation &&
    item.Revision === r.Revision + 1 &&
    item.Operation === body.Operation &&
    item.Current?.Digest === d.Digest &&
    item.Enabled;
  try {
    if (matches(await post<InstalledUI>(r.ID, "promote", body))) return;
  } catch {
    const state = await inventory<InstalledUI>("admin");
    if (matches(state.Items.find((i) => i.ID === r.ID))) return;
  }
  throw new Error("Unconfirmed promotion");
}
export async function tryUI(r: InstalledUI, d: Descriptor) {
  const factory = owner,
    id = r.ID;
  if (!factory || trials.has(id)) return;
  const trial: Trial = {
    abort: new AbortController(),
    record: r,
    expected: {
      ID: id,
      Installation: r.Installation,
      Revision: r.Revision + 1,
      Digest: d.Digest,
      Version: d.Version,
    },
  };
  if (loading.has(id)) retire(id);
  trials.set(id, trial);
  const current = () =>
    owner === factory && !trial.abort.signal.aborted && trials.get(id) === trial;
  status(id, "trying", d);
  try {
    const q = command(r, d);
    const { Handle } = await post<{ Handle: string }>(
      id,
      r.Previous?.Digest === d.Digest && !r.Pending ? "rollback" : "trial",
      q,
    );
    const body = { ...q, Handle };
    trial.cancel = () => {
      void post(id, "cancel", body).catch(() => undefined);
    };
    if (!current()) {
      trial.cancel();
      return;
    }
    const response = await fetchResponse(endpoint(id) + "entry", {
      init: { method: "POST", body: JSON.stringify(body), signal: trial.abort.signal },
    });
    await loadEntry(id, response, factory, {
      async confirm() {
        if (!current()) throw new Error("Trial canceled");
        trial.operation = q.Operation;
        await promote(r, d, body);
        await confirmActive(trial.expected);
        if (!current()) throw new Error("Retired trial");
      },
      current,
      signal: trial.abort.signal,
    });
    if (current()) {
      loaded.set(id, r.Installation + "/" + d.Digest);
      status(id, "loaded");
    }
  } catch {
    trial.cancel?.();
    if (current()) status(id, "failed", d);
  } finally {
    if (trials.get(id) === trial) {
      trials.delete(id);
      await refreshUI();
    }
  }
}
