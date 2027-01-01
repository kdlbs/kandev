import { act, cleanup, render, renderHook } from "@testing-library/react";
import type { ReactNode } from "react";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { createAppStore } from "@/lib/state/store";
import { buildCardV1, type CardHostContext } from "./card-host";
import { neutralizeCsvFormulas, sanitizeDownloadFilename } from "./card-download";
import { CardUserGestureBoundary, CardUserGestureContext } from "./card-user-gesture";

const OCTET_STREAM = "application/octet-stream";
const MIME_TEXT = "text/plain";
const MIME_CSV = "text/csv";
const MIME_JSON = "application/json";

function makeContext(overrides: Partial<CardHostContext> = {}) {
  const token = JSON.stringify([true, false]);
  const listeners = new Set<() => void>();
  const context: CardHostContext = {
    workspaceId: "workspace-1",
    cardId: "card-1",
    data: "",
    isLive: () => true,
    canReadTasks: () => false,
    canWriteTasks: () => false,
    canSendToChat: () => false,
    sendToChat: vi.fn().mockRejectedValue(new Error("unused")),
    getSavedSnapshot: () => token,
    subscribeSaved: (listener) => {
      listeners.add(listener);
      return () => listeners.delete(listener);
    },
    writeSaved: vi.fn(async (_key, value, options) => ({
      value,
      revision: (options?.revision ?? 0) + 1,
    })),
    flushSaved: vi.fn().mockResolvedValue(undefined),
    ...overrides,
  };
  return context;
}

type CapturedDownload = { blob: Blob; filename: string; rel: string };

const originalUserActivation = Object.getOwnPropertyDescriptor(navigator, "userActivation");
const originalCreateObjectURL = URL.createObjectURL;
const originalRevokeObjectURL = URL.revokeObjectURL;

function setUserActivation(isActive: boolean) {
  Object.defineProperty(navigator, "userActivation", {
    configurable: true,
    value: { isActive, hasBeenActive: isActive },
  });
}

async function readBlobText(blob: Blob): Promise<string> {
  return await new Promise((resolve, reject) => {
    const reader = new FileReader();
    reader.onload = () => resolve(String(reader.result ?? ""));
    reader.onerror = () => reject(reader.error);
    reader.readAsText(blob);
  });
}

describe("card download helpers", () => {
  it("sanitizes filenames against paths, control/bidi chars, wrong extensions, reserved names, and length", () => {
    const cases: Array<[string, typeof MIME_TEXT | typeof MIME_CSV | typeof MIME_JSON, string]> = [
      ["../../etc/passwd", MIME_TEXT, "passwd.txt"],
      ["..\\..\\secret\\report.csv", MIME_CSV, "report.csv"],
      ["nested/dir/evil.html", MIME_CSV, "evil.csv"],
      ["file\u0000name\u202etxt.exe", MIME_JSON, "filenametxt.json"],
      ["bad:name*?<>|.CSV", MIME_CSV, "bad-name.csv"],
      ["", MIME_TEXT, "export.txt"],
      ["...", MIME_CSV, "export.csv"],
      ["///", MIME_JSON, "export.json"],
      ["CON", MIME_TEXT, "export-CON.txt"],
      ["CON.foo.txt", MIME_TEXT, "export-CON.foo.txt"],
      ["nul.csv", MIME_CSV, "export-nul.csv"],
      ["com1.json", MIME_JSON, "export-com1.json"],
      ["console.txt", MIME_TEXT, "console.txt"],
      [".hidden", MIME_TEXT, "hidden.txt"],
    ];

    for (const [filename, mime, expected] of cases) {
      expect(sanitizeDownloadFilename(filename, mime)).toBe(expected);
    }

    const longName = "あ".repeat(120) + ".csv";
    const outName = sanitizeDownloadFilename(longName, MIME_CSV);
    expect(outName.endsWith(".csv")).toBe(true);
    expect(new TextEncoder().encode(outName).byteLength).toBeLessThanOrEqual(200);
  });

  it("neutralizes spreadsheet formula prefixes in CSV cells while preserving valid CSV", () => {
    const inputCsv = [
      "label,value,quoted",
      '=SUM(A1:A2),+1+2,"-3+4"',
      '@cmd,\'safe,"\t=1+1"',
      '"\r=1+1"," =1+1","line1\n=1+1"',
      '"=1+1\nline2","hello, ""world""",plain',
      '"\ufeff=SUM(A1:A2)","\ufeff\t=1+1",ok',
    ].join("\r\n");

    expect(neutralizeCsvFormulas(inputCsv)).toBe(
      [
        "label,value,quoted",
        "'=SUM(A1:A2),'+1+2,\"'-3+4\"",
        "'@cmd,'safe,\"'\t=1+1\"",
        '"\'\r=1+1","\' =1+1","line1\n=1+1"',
        '"\'=1+1\nline2","hello, ""world""",plain',
        '"\'\ufeff=SUM(A1:A2)","\'\ufeff\t=1+1",ok',
      ].join("\r\n"),
    );
  });
});

function setupDownloadStubs() {
  vi.useFakeTimers();
  const captured: CapturedDownload[] = [];
  const blobs: Blob[] = [];
  setUserActivation(true);
  Object.defineProperty(URL, "createObjectURL", {
    configurable: true,
    writable: true,
    value: vi.fn((blob: Blob) => {
      blobs.push(blob);
      return `blob:test/${blobs.length}`;
    }),
  });
  const revokeObjectURLSpy = vi.fn();
  Object.defineProperty(URL, "revokeObjectURL", {
    configurable: true,
    writable: true,
    value: revokeObjectURLSpy,
  });
  const clickSpy = vi.spyOn(HTMLAnchorElement.prototype, "click").mockImplementation(function (
    this: HTMLAnchorElement,
  ) {
    const index = Number(this.getAttribute("href")?.split("/").pop() ?? "0") - 1;
    const blob = blobs[index];
    if (!blob) throw new Error("Missing blob for download link");
    captured.push({ blob, filename: this.download, rel: this.rel });
  });
  return {
    captured,
    revokeObjectURLSpy,
    restore() {
      cleanup();
      clickSpy.mockRestore();
      vi.useRealTimers();
      Object.defineProperty(URL, "createObjectURL", {
        configurable: true,
        writable: true,
        value: originalCreateObjectURL,
      });
      Object.defineProperty(URL, "revokeObjectURL", {
        configurable: true,
        writable: true,
        value: originalRevokeObjectURL,
      });
      if (originalUserActivation) {
        Object.defineProperty(navigator, "userActivation", originalUserActivation);
      } else {
        Reflect.deleteProperty(navigator, "userActivation");
      }
    },
  };
}

const ALLOW_GESTURE = { consume: () => true };
const gestureWrapper = ({ children }: { children: ReactNode }) => (
  <CardUserGestureContext.Provider value={ALLOW_GESTURE}>
    {children}
  </CardUserGestureContext.Provider>
);

describe("card useDownload", () => {
  let stubs: ReturnType<typeof setupDownloadStubs>;

  beforeEach(() => {
    stubs = setupDownloadStubs();
  });

  afterEach(() => {
    stubs.restore();
  });

  it("downloads text, csv, and json as application/octet-stream with matching extensions", async () => {
    const card = buildCardV1(makeContext(), createAppStore(), vi.fn());
    const { result } = renderHook(() => card.useDownload(), { wrapper: gestureWrapper });

    await act(async () => {
      expect(await result.current.run({ filename: "notes", content: "hello\nworld" })).toBe(true);
      expect(
        await result.current.run({
          filename: "items.csv",
          content: "name,count\nApples,3\n",
          mime: MIME_CSV,
        }),
      ).toBe(true);
      expect(
        await result.current.run({
          filename: "data.json",
          content: JSON.stringify({ ok: true }),
          mime: MIME_JSON,
        }),
      ).toBe(true);
    });

    expect(result.current.done).toBe(true);
    expect(result.current.error).toBe("");
    expect(stubs.captured).toHaveLength(3);
    expect(stubs.captured[0]!.filename).toBe("notes.txt");
    expect(stubs.captured[0]!.blob.type).toBe(OCTET_STREAM);
    expect(stubs.captured[0]!.rel).toBe("noopener noreferrer");
    expect(await readBlobText(stubs.captured[0]!.blob)).toBe("hello\nworld");
    expect(stubs.captured[1]!.filename).toBe("items.csv");
    expect(stubs.captured[1]!.blob.type).toBe(OCTET_STREAM);
    expect(await readBlobText(stubs.captured[1]!.blob)).toBe("name,count\nApples,3\n");
    expect(stubs.captured[2]!.filename).toBe("data.json");
    expect(stubs.captured[2]!.blob.type).toBe(OCTET_STREAM);
    expect(await readBlobText(stubs.captured[2]!.blob)).toBe('{"ok":true}');

    act(() => vi.advanceTimersByTime(1_000));
    expect(stubs.revokeObjectURLSpy).toHaveBeenCalledTimes(3);
  });

  it("leaves non-CSV text verbatim and neutralizes formula cells in downloaded CSV", async () => {
    const card = buildCardV1(makeContext(), createAppStore(), vi.fn());
    const { result } = renderHook(() => card.useDownload(), { wrapper: gestureWrapper });

    await act(async () => {
      expect(
        await result.current.run({
          filename: "budget.csv",
          content: "a,b\n=1+1,+2",
          mime: MIME_CSV,
        }),
      ).toBe(true);
      expect(
        await result.current.run({ filename: "raw.txt", content: "=1+1\n@foo", mime: MIME_TEXT }),
      ).toBe(true);
    });
    expect(await readBlobText(stubs.captured[0]!.blob)).toBe("a,b\n'=1+1,'+2");
    expect(await readBlobText(stubs.captured[1]!.blob)).toBe("=1+1\n@foo");
  });
});

describe("CardUserGestureBoundary", () => {
  let stubs: ReturnType<typeof setupDownloadStubs>;

  beforeEach(() => {
    stubs = setupDownloadStubs();
  });

  afterEach(() => {
    stubs.restore();
  });

  it("blocks downloads without a trusted per-card gesture even when userActivation is active", async () => {
    setUserActivation(true);
    const card = buildCardV1(makeContext(), createAppStore(), vi.fn());
    const { result } = renderHook(() => card.useDownload(), {
      wrapper: ({ children }) => <CardUserGestureBoundary>{children}</CardUserGestureBoundary>,
    });

    await act(async () => {
      expect(await result.current.run({ filename: "a.txt", content: "hi" })).toBe(false);
    });
    expect(result.current.error).toBe("Click or tap to run this action.");
    expect(stubs.captured).toHaveLength(0);
  });

  it("allows only one download per click inside CardUserGestureBoundary", async () => {
    const card = buildCardV1(makeContext(), createAppStore(), vi.fn());
    const results: boolean[] = [];

    function DoubleClickCard() {
      const download = card.useDownload();
      return (
        <button
          type="button"
          onClick={() => {
            void download.run({ filename: "first.txt", content: "1" }).then((ok) => {
              results.push(ok);
            });
            void download.run({ filename: "second.txt", content: "2" }).then((ok) => {
              results.push(ok);
            });
          }}
        >
          Double export
        </button>
      );
    }

    const view = render(
      <CardUserGestureBoundary>
        <DoubleClickCard />
      </CardUserGestureBoundary>,
    );
    const button = view.getByRole("button", { name: "Double export" });
    await act(async () => {
      button.click();
    });
    expect(stubs.captured).toHaveLength(0);

    let armed = true;
    const singleUse = {
      consume() {
        if (!armed) return false;
        armed = false;
        return true;
      },
    };
    const { result } = renderHook(() => card.useDownload(), {
      wrapper: ({ children }) => (
        <CardUserGestureContext.Provider value={singleUse}>
          {children}
        </CardUserGestureContext.Provider>
      ),
    });
    await act(async () => {
      expect(await result.current.run({ filename: "first.txt", content: "1" })).toBe(true);
      expect(await result.current.run({ filename: "second.txt", content: "2" })).toBe(false);
    });
    expect(stubs.captured).toHaveLength(1);
    expect(stubs.captured[0]!.filename).toBe("first.txt");
    expect(results).toEqual([false, false]);
  });
});

describe("card useDownload abuse guards", () => {
  let stubs: ReturnType<typeof setupDownloadStubs>;

  beforeEach(() => {
    stubs = setupDownloadStubs();
  });

  afterEach(() => {
    stubs.restore();
  });

  it("blocks downloads without a real click or when the card is not live", async () => {
    const liveCard = buildCardV1(makeContext(), createAppStore(), vi.fn());
    const liveHook = renderHook(() => liveCard.useDownload(), { wrapper: gestureWrapper });

    setUserActivation(false);
    await act(async () => {
      expect(await liveHook.result.current.run({ filename: "a.txt", content: "hi" })).toBe(false);
    });
    expect(liveHook.result.current.error).toBe("Click or tap to run this action.");

    setUserActivation(true);
    const deadCard = buildCardV1(makeContext({ isLive: () => false }), createAppStore(), vi.fn());
    const deadHook = renderHook(() => deadCard.useDownload(), { wrapper: gestureWrapper });
    await act(async () => {
      expect(await deadHook.result.current.run({ filename: "a.txt", content: "hi" })).toBe(false);
    });
    expect(deadHook.result.current.error).toBe("This action is available when the card is live.");
    expect(stubs.captured).toHaveLength(0);
  });

  it("rejects disallowed mime types, prototype keys, and non-string content", async () => {
    const card = buildCardV1(makeContext(), createAppStore(), vi.fn());
    const { result } = renderHook(() => card.useDownload(), { wrapper: gestureWrapper });

    const badMimes = [
      "text/html",
      "image/svg+xml",
      "application/javascript",
      "text/markdown",
      OCTET_STREAM,
      "toString",
      "constructor",
      "",
    ];
    for (const mime of badMimes) {
      await act(async () => {
        expect(
          await result.current.run({ filename: "evil.txt", content: "x", mime: mime as never }),
        ).toBe(false);
      });
      expect(result.current.error).toBe("Only text, CSV, or JSON files can be downloaded.");
    }

    await act(async () => {
      expect(await result.current.run({ filename: "bad.txt", content: { a: 1 } as never })).toBe(
        false,
      );
    });
    expect(result.current.error).toBe("Could not download this file. Content must be text.");
    expect(stubs.captured).toHaveLength(0);
  });

  it("enforces the 1 MiB UTF-8 size limit including after CSV formula quoting", async () => {
    const card = buildCardV1(makeContext(), createAppStore(), vi.fn());
    const { result } = renderHook(() => card.useDownload(), { wrapper: gestureWrapper });

    const oneMiB = 1024 * 1024;
    await act(async () => {
      expect(await result.current.run({ filename: "exact.txt", content: "a".repeat(oneMiB) })).toBe(
        true,
      );
      expect(
        await result.current.run({ filename: "big.txt", content: "a".repeat(oneMiB + 1) }),
      ).toBe(false);
      expect(
        await result.current.run({ filename: "utf8.txt", content: "é".repeat(oneMiB / 2 + 1) }),
      ).toBe(false);
      expect(
        await result.current.run({
          filename: "formula.csv",
          content: "=" + "a".repeat(oneMiB - 1),
          mime: MIME_CSV,
        }),
      ).toBe(false);
    });
    expect(result.current.error).toBe("This file is too large to download (max 1 MB).");
    expect(stubs.captured).toHaveLength(1);
  });
});
