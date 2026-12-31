import { type Page, expect } from "@playwright/test";

/** The wide letters of a proportional fallback always leave room for fewer columns. */
export const JETBRAINS_STACK = '"JetBrainsMono Nerd Font", "JetBrains Mono", sans-serif';

/**
 * A folder on a blue background, a branch and Rust. The bytes are octal because not every
 * shell knows the \u escape.
 */
export const PRINT_ICONS =
  "PS1='$ '; clear; printf '\\033[37;44m \\356\\227\\277 src \\033[0m \\357\\220\\230 main  \\356\\236\\250 cargo\\n'";

const TERMINAL_FONT = /\/fonts\/(fira-code|jetbrains-mono|nerd-symbols)\//;

/** Records the delivered terminal fonts the page asks for and can hold back the text font. */
export async function watchTerminalFonts(page: Page) {
  const requested: string[] = [];
  const resizeFrames: { cols: number; rows: number }[] = [];
  page.on("request", (request) => {
    const font = TERMINAL_FONT.exec(request.url())?.[1];
    if (font) requested.push(font);
  });
  page.on("websocket", (socket) => {
    if (!new URL(socket.url()).pathname.startsWith("/terminal/")) return;
    socket.on("framesent", ({ payload }) => {
      if (typeof payload === "string" || payload[0] !== 0x01) return;
      try {
        const resize = JSON.parse(new TextDecoder().decode(payload.slice(1))) as {
          cols?: unknown;
          rows?: unknown;
        };
        if (typeof resize.cols === "number" && typeof resize.rows === "number") {
          resizeFrames.push({ cols: resize.cols, rows: resize.rows });
        }
      } catch {
        // A terminal input frame can also start with 0x01.
      }
    });
  });
  let release = () => {};
  const released = new Promise<void>((resolve) => (release = resolve));
  await page.route("**/fonts/jetbrains-mono/*.woff2", async (route) => {
    await released;
    await route.continue();
  });
  return {
    requested,
    resizeFrameCount: () => resizeFrames.length,
    waitForResizeAfter: async (startIndex: number, columns: number) => {
      let resizedColumns = 0;
      await expect
        .poll(
          () => {
            resizedColumns = Math.max(
              0,
              ...resizeFrames.slice(startIndex).map((frame) => frame.cols),
            );
            return resizedColumns;
          },
          { message: "Waiting for the terminal to send its new size to the shell" },
        )
        .toBeGreaterThan(columns);
    },
    /** Lets the text font through and waits until open terminals had their turn to measure it. */
    deliver: async () => {
      // This listener is added after the ones of open terminals, so it runs after them.
      const arrival = await page.evaluateHandle(() => ({
        done: new Promise<void>((resolve) => {
          const onLoaded = (event: Event) => {
            const { fontfaces } = event as FontFaceSetLoadEvent;
            if (!fontfaces.some((face) => face.family.includes("JetBrainsMonoBundled"))) return;
            document.fonts.removeEventListener("loadingdone", onLoaded);
            resolve();
          };
          document.fonts.addEventListener("loadingdone", onLoaded);
        }),
      }));
      release();
      await arrival.evaluate(({ done }) => done);
    },
  };
}

/** Asks the shell for the width of its terminal, which follows the measured letters. */
export async function readShellColumns(
  marker: string,
  type: (command: string) => Promise<void>,
  read: () => Promise<string>,
): Promise<number> {
  await type(`echo ${marker} $(stty size)`);
  const size = new RegExp(`${marker} \\d+ (\\d+)`);
  let columns = 0;
  await expect
    .poll(async () => (columns = Number(size.exec(await read())?.[1] ?? 0)), {
      message: "Waiting for the shell to report its terminal size",
    })
    .toBeGreaterThan(0);
  return columns;
}
