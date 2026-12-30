import { afterEach, expect, it, vi } from "vitest";
import { fetchJson, fetchResponse } from "@/lib/api/client";
import { loadReviewedPlugin, type PluginHostFactory } from "./host";
import { refreshUI, startUI, stopUI, tryUI, type InstalledUI } from "./ui-only";

vi.mock("@/lib/api/client", () => ({ fetchJson: vi.fn(), fetchResponse: vi.fn() }));
vi.mock("./host", () => ({
  loadReviewedPlugin: vi.fn(),
  retirePublishedPlugin: vi.fn(),
  unloadPlugin: vi.fn(),
}));

afterEach(() => {
  stopUI();
  vi.unstubAllGlobals();
  vi.resetAllMocks();
});

it.each(["same", "changed", "revoked", "blocked", "failed"])(
  "reconciles an unservable enabled version during a recovery trial with %s admin inventory",
  async (state) => {
    const current = { Digest: "broken", Version: "1.0.0", Source: "upload" };
    const pending = { Digest: "valid", Version: "2.0.0", Source: "upload" };
    const record: InstalledUI = {
      ID: "outline",
      Installation: "installation",
      Revision: 3,
      Current: current,
      Pending: pending,
      Enabled: true,
      Removing: false,
      Repair: true,
      Operation: "old",
      Outcome: "stage",
    };
    vi.stubGlobal(
      "URL",
      Object.assign(URL.bind(null), {
        createObjectURL: () => "blob:recovery",
        revokeObjectURL: vi.fn(),
      }),
    );
    let item: InstalledUI | undefined = record;
    let blocked = false;
    let unavailable = false;
    vi.mocked(fetchJson).mockImplementation(async (path) => {
      if (path.endsWith("/active")) return { Schema: 1, Items: [], Blocked: false };
      if (path.endsWith("/admin")) {
        if (unavailable) throw new Error("authorization unavailable");
        return { Schema: 1, Items: item ? [item] : [], Blocked: blocked };
      }
      return { Handle: "trial-handle" };
    });
    vi.mocked(fetchResponse).mockResolvedValue(
      new Response("export {}", { headers: { "content-type": "text/javascript" } }),
    );
    const started = Promise.withResolvers<AbortSignal>();
    const finish = Promise.withResolvers<void>();
    vi.mocked(loadReviewedPlugin).mockImplementation(async (_descriptor, _factory, options) => {
      started.resolve(options.signal!);
      await finish.promise;
    });
    startUI(vi.fn() as PluginHostFactory, true);
    await refreshUI();
    const trial = tryUI(record, pending);
    try {
      const signal = await started.promise;
      if (state === "changed") item = { ...record, Revision: record.Revision + 1 };
      if (state === "revoked") item = undefined;
      if (state === "blocked") blocked = true;
      if (state === "failed") unavailable = true;
      await refreshUI();
      expect(signal.aborted).toBe(state !== "same");
    } finally {
      finish.resolve();
      await trial;
    }
  },
);
