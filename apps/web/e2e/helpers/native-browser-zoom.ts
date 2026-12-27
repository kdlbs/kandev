import { chromium, expect, type Page, type TestInfo } from "@playwright/test";
import { mkdtemp, mkdir, rm, writeFile } from "node:fs/promises";
import { tmpdir } from "node:os";
import { join } from "node:path";

export async function withNativeBrowserZoom(
  baseURL: string,
  backendPort: string,
  zoom: number,
  testInfo: TestInfo,
  run: (page: Page, captureVisibleTab: (path: string) => Promise<void>) => Promise<void>,
) {
  const root = await mkdtemp(join(tmpdir(), "native-browser-zoom-"));
  const extension = join(root, "extension");
  await mkdir(extension);
  await writeFile(
    join(extension, "manifest.json"),
    JSON.stringify({
      manifest_version: 3,
      name: "Kandev native browser zoom test",
      version: "1.0",
      permissions: ["tabs"],
      background: { service_worker: "background.js" },
    }),
  );
  await writeFile(
    join(extension, "background.js"),
    "chrome.runtime.onInstalled.addListener(() => {});",
  );

  let context;
  try {
    context = await chromium.launchPersistentContext(join(root, "profile"), {
      channel: "chromium",
      headless: true,
      baseURL,
      viewport: null,
      deviceScaleFactor: undefined,
      ignoreDefaultArgs: ["--disable-extensions"],
      args: [
        `--disable-extensions-except=${extension}`,
        `--load-extension=${extension}`,
        "--window-size=1440,900",
      ],
    });
    await context.addInitScript((port) => {
      localStorage.setItem("kandev.onboarding.completed", "true");
      const testWindow = window as Window & {
        __KANDEV_API_PORT?: string;
        __KANDEV_E2E_EXPOSE_STORE__?: boolean;
      };
      testWindow.__KANDEV_API_PORT = port;
      testWindow.__KANDEV_E2E_EXPOSE_STORE__ = true;
    }, backendPort);
    const page = context.pages()[0] ?? (await context.newPage());
    const worker = context.serviceWorkers()[0] ?? (await context.waitForEvent("serviceworker"));
    await page.goto(baseURL);
    const initialScale = await page.evaluate(() => devicePixelRatio);
    const actualZoom = await worker.evaluate(
      async ({ baseURL, zoom }) => {
        const { tabs } = (
          globalThis as unknown as {
            chrome: {
              tabs: {
                query: (query: { url: string }) => Promise<{ id: number }[]>;
                setZoom: (id: number, factor: number) => Promise<void>;
                getZoom: (id: number) => Promise<number>;
              };
            };
          }
        ).chrome;
        const [tab] = await tabs.query({ url: `${new URL(baseURL).origin}/*` });
        await tabs.setZoom(tab.id, zoom);
        return tabs.getZoom(tab.id);
      },
      { baseURL, zoom },
    );
    expect(actualZoom).toBe(zoom);
    await expect
      .poll(() => page.evaluate(() => devicePixelRatio))
      .toBeCloseTo(initialScale * zoom, 5);
    const state = await page.evaluate(() => ({
      width: innerWidth,
      height: innerHeight,
      devicePixelRatio,
      visualScale: visualViewport?.scale,
    }));
    const report = { browser: context.browser()!.version(), zoom: actualZoom, ...state };
    const reportPath = testInfo.outputPath("remote-03-desktop-native-browser-zoom.json");
    await writeFile(reportPath, JSON.stringify(report, null, 2));
    await testInfo.attach("remote-03-desktop-native-browser-zoom.json", {
      path: reportPath,
      contentType: "application/json",
    });
    const captureNativeScreenshot = async (path: string) => {
      const session = await page.context().newCDPSession(page);
      try {
        const { data } = await session.send("Page.captureScreenshot", {
          format: "png",
          captureBeyondViewport: false,
          fromSurface: true,
        });
        await writeFile(path, Buffer.from(data, "base64"));
      } finally {
        await session.detach();
      }
    };
    await run(page, captureNativeScreenshot);
  } finally {
    try {
      await context?.close();
    } finally {
      await rm(root, { recursive: true, force: true });
    }
  }
}
