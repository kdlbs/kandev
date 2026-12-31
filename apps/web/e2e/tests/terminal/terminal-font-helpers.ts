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
  page.on("request", (request) => {
    const font = TERMINAL_FONT.exec(request.url())?.[1];
    if (font) requested.push(font);
  });
  let release = () => {};
  const released = new Promise<void>((resolve) => (release = resolve));
  await page.route("**/fonts/jetbrains-mono/*.woff2", async (route) => {
    await released;
    await route.continue();
  });
  return {
    requested,
    /** Lets the text font through and waits until open terminals had their turn to measure it. */
    deliver: async () => {
      // This listener is added after the ones of open terminals, so it runs after them.
      const arrival = await page.evaluateHandle(() => ({
        done: new Promise<void>((resolve) =>
          document.fonts.addEventListener("loadingdone", (event) => {
            const { fontfaces } = event as FontFaceSetLoadEvent;
            if (fontfaces.some((face) => face.family.includes("JetBrainsMonoBundled"))) resolve();
          }),
        ),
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
