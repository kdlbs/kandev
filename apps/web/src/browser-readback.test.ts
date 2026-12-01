import { IDBFactory } from "fake-indexeddb";
import { describe, expect, it, vi } from "vitest";
import { BrowserReadbackError, readBrowserBoot, savedBrowserSecret } from "./browser-readback";

describe("browser credential proof", () => {
  it("commits one IndexedDB secret for concurrent tabs before it is sent", async () => {
    const indexedDB = new IDBFactory();
    const [first, second] = await Promise.all([
      savedBrowserSecret(indexedDB, crypto),
      savedBrowserSecret(indexedDB, crypto),
    ]);
    expect(first).toMatch(/^[a-zA-Z0-9_-]{43}$/);
    expect(second).toBe(first);
    expect(await savedBrowserSecret(indexedDB, crypto)).toBe(first);
  });

  it("does not replace a conflicting or missing browser credential", async () => {
    const win = { indexedDB: new IDBFactory(), crypto, location: { pathname: "/tasks" } } as Window;
    const fetcher = vi.fn<typeof fetch>().mockResolvedValue(new Response(null, { status: 409 }));
    await expect(readBrowserBoot(win, fetcher)).rejects.toEqual(new BrowserReadbackError(true));
    expect(fetcher.mock.calls.map(([url]) => url)).toEqual(["/api/v1/auth/browser/readback"]);
  });

  it("distinguishes a missing delivered credential from conflicting ownership", async () => {
    const win = { indexedDB: new IDBFactory(), crypto, location: { pathname: "/" } } as Window;
    const response = Response.json({ code: "browser_credential_missing" }, { status: 409 });
    const fetcher = vi.fn<typeof fetch>().mockResolvedValue(response);
    await expect(readBrowserBoot(win, fetcher)).rejects.toMatchObject({
      isolationRequired: true,
      credentialMissing: true,
    });
    expect(fetcher.mock.calls.map(([url]) => url)).toEqual(["/api/v1/auth/browser/readback"]);
  });

  it("round-trips an absence challenge only after receiving its response", async () => {
    const win = { indexedDB: new IDBFactory(), crypto, location: { pathname: "/tasks" } } as Window;
    const fetcher = vi.fn<typeof fetch>();
    fetcher
      .mockResolvedValueOnce(new Response(null, { status: 428 }))
      .mockResolvedValueOnce(new Response(null, { status: 204 }))
      .mockResolvedValueOnce(Response.json({ initialState: { workspaces: ["verified"] } }))
      .mockResolvedValueOnce(Response.json({ challenge: "causally-fresh" }))
      .mockResolvedValueOnce(new Response(null, { status: 204 }));
    const payload = await readBrowserBoot(win, fetcher);
    expect(payload).toEqual({ initialState: { workspaces: ["verified"] } });
    const calls = fetcher.mock.calls.map(([url, init]) => ({
      route: String(url).slice("/api/v1/auth/browser/".length),
      body: JSON.parse(String(init?.body)) as { secret: string; challenge?: string },
    }));
    expect(calls.map(({ route }) => route)).toEqual([
      "readback",
      "binding",
      "readback",
      "cleanup",
      "cleanup/confirm",
    ]);
    expect(new Set(calls.map(({ body }) => body.secret)).size).toBe(1);
    expect(calls.at(-1)?.body.challenge).toBe("causally-fresh");
  });
});
