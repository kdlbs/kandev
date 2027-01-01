import { afterEach, describe, expect, it, vi } from "vitest";
import { triggerUrlDownload } from "@/lib/utils/file-download";
import { installDemoFileDownloads } from "./file-download";
import { handleHttp } from "./worker";

const ROUTE = "/api/v1/task-sessions/demo-session-checkout/workspace/files/content";

function request(method: string, path: string) {
  return handleHttp({ method, path: `${ROUTE}?path=${encodeURIComponent(path)}`, headers: {} });
}

afterEach(() => {
  vi.restoreAllMocks();
  vi.unstubAllGlobals();
});

describe("browser demo workspace downloads", () => {
  it("answers the availability check and serves the file", async () => {
    expect(await request("HEAD", "README.md")).toEqual({ status: 200 });
    expect(await request("GET", "README.md")).toMatchObject({
      status: 200,
      bodyFormat: "text",
      body: expect.stringContaining("# Acme Web"),
    });
    expect(await request("HEAD", "missing.txt")).toMatchObject({ status: 404 });
  });

  it("downloads through the demo fetch shim instead of navigating", async () => {
    const fetchMock = vi.fn(async (_url: string) => new Response("demo bytes"));
    vi.stubGlobal("fetch", fetchMock);
    URL.createObjectURL = vi.fn(() => "blob:demo");
    URL.revokeObjectURL = vi.fn();
    const clicked: { href: string; download: string }[] = [];
    vi.spyOn(HTMLAnchorElement.prototype, "click").mockImplementation(function (
      this: HTMLAnchorElement,
    ) {
      const event = new MouseEvent("click", { bubbles: true, cancelable: true });
      if (this.dispatchEvent(event)) clicked.push({ href: this.href, download: this.download });
    });
    const remove = installDemoFileDownloads();

    triggerUrlDownload(`${ROUTE}?path=README.md`, "README.md");

    await vi.waitFor(() => expect(clicked).toEqual([{ href: "blob:demo", download: "README.md" }]));
    expect(fetchMock).toHaveBeenCalledWith(expect.stringContaining(ROUTE));
    remove();
  });
});
