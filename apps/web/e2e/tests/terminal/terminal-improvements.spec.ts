import { type Locator, type Page } from "@playwright/test";
import { expect, test } from "../../fixtures/test-base";
import { waitForHttp } from "../../helpers/causal-waits";
import { SessionPage } from "../../pages/session-page";
import {
  expectTerminalTheme,
  readTerminalHostBuffer,
  readTerminalHostTheme,
} from "./terminal-test-helpers";

const BLOCK_MARKER = "BLOCK_GLYPHS ░▒▓█";
const LAST_OUTPUT_MARKER = "DEV_OUTPUT_LAST ░▒▓█";

function activeTerminalHost(page: Page): Locator {
  return page.getByTestId("terminal-panel").locator('[data-testid="terminal-xterm-host"]:visible');
}

async function countDrawnPixels(page: Page, host: Locator): Promise<number> {
  const image = (await host.screenshot()).toString("base64");
  return page.evaluate(async (data) => {
    const bytes = Uint8Array.from(atob(data), (char) => char.charCodeAt(0));
    const bitmap = await createImageBitmap(new Blob([bytes], { type: "image/png" }));
    const context = new OffscreenCanvas(bitmap.width, bitmap.height).getContext("2d")!;
    context.drawImage(bitmap, 0, 0);
    const pixels = context.getImageData(0, 0, bitmap.width, bitmap.height).data;
    let drawn = 0;
    for (let i = 0; i < pixels.length; i += 4) if (pixels[i] < 128) drawn += 1;
    return drawn;
  }, image);
}

async function readDevServerBuffer(page: Page): Promise<string> {
  return page.evaluate(() => {
    type TerminalHost = HTMLElement & { __xtermReadBuffer?: () => string };
    const panel = document.querySelector('[data-testid="dev-server-panel"]');
    const host = panel?.querySelector(".xterm")?.parentElement as TerminalHost | null | undefined;
    return host?.__xtermReadBuffer?.() ?? "";
  });
}

async function readRetainedProcessOutput(page: Page, processId: string) {
  return page.evaluate((id) => {
    type State = {
      processes: {
        outputsByProcessId: Record<string, string>;
        outputStartByProcessId: Record<string, number>;
      };
    };
    const store = (window as Window & { __KANDEV_E2E_STORE__?: { getState: () => State } })
      .__KANDEV_E2E_STORE__;
    if (!store) throw new Error("E2E store unavailable");
    const state = store.getState().processes;
    return {
      output: state.outputsByProcessId[id] ?? "",
      start: state.outputStartByProcessId[id] ?? 0,
    };
  }, processId);
}

// @covers AC-UI-TERMINAL-RENDERING-001.7 AC-UI-TERMINAL-RENDERING-002.1
// @covers AC-TASKS-TERMINAL-OUTPUT-001.1
test("renders light-theme blocks and keeps the latest development output past the cap", async ({
  testPage,
  apiClient,
  seedData,
  prCapture,
}) => {
  test.setTimeout(120_000);
  const originalDevScript = (await apiClient.getRepository(seedData.repositoryId)).dev_script ?? "";
  await apiClient.updateRepository(seedData.repositoryId, {
    dev_script:
      "seq -f 'dev-line-%.0f-abcdefghijklmnopqrstuvwxyz-abcdefghijklmnop' 1 60000; printf 'DEV_OUTPUT_LAST ░▒▓█\\n'; sleep 60",
  });
  let taskSessionId: string | undefined;
  let processId: string | undefined;

  try {
    const task = await apiClient.createTaskWithAgent(
      seedData.workspaceId,
      "Terminal output retention",
      seedData.agentProfileId,
      {
        description: "/e2e:simple-message",
        workflow_id: seedData.workflowId,
        workflow_step_id: seedData.startStepId,
        repository_ids: [seedData.repositoryId],
      },
    );
    taskSessionId = task.session_id;
    await testPage.goto(`/t/${task.id}`);
    const session = new SessionPage(testPage);
    await session.waitForLoad();
    await session.waitForChatIdle();
    await session.expectTerminalShellReady();

    await expect(testPage.locator("html")).toHaveClass(/(^|\s)light(\s|$)/);
    const terminalHost = activeTerminalHost(testPage);
    await expect(terminalHost).toHaveCount(1);
    expectTerminalTheme(await readTerminalHostTheme(terminalHost), "light", "the task terminal");

    await session.typeInTerminal(`printf '${BLOCK_MARKER}\\n'`);
    await expect.poll(() => readTerminalHostBuffer(terminalHost)).toContain(BLOCK_MARKER);
    const drawnBefore = await countDrawnPixels(testPage, terminalHost);
    // Forty dark-shade cells draw far more pixels than the text of the command.
    await session.typeInTerminal("printf '▓%.0s' $(seq 40); echo");
    await expect
      .poll(async () => (await countDrawnPixels(testPage, terminalHost)) - drawnBefore)
      .toBeGreaterThan(2000);
    await prCapture.screenshot("terminal-light-blocks", {
      caption: "Light task terminal with visible block characters",
      locator: terminalHost,
    });

    const started = waitForHttp(testPage, "POST", /\/processes\/start$/);
    await testPage.getByTestId("dev-server-preview-toggle").click();
    const response = await started;
    const body = (await response.json()) as {
      process: { id: string; session_id: string };
    };
    processId = body.process.id;
    expect(body.process.session_id).toBe(taskSessionId);

    const panel = testPage.getByTestId("dev-server-panel").filter({ visible: true });
    await expect(panel).toBeVisible();
    await expect
      .poll(async () => (await readRetainedProcessOutput(testPage, processId!)).start, {
        timeout: 60_000,
        message: "development output should advance past the retained 2 MiB window",
      })
      .toBeGreaterThan(0);
    await expect
      .poll(() => readDevServerBuffer(testPage), { timeout: 60_000 })
      .toContain(LAST_OUTPUT_MARKER);
    const retained = await readRetainedProcessOutput(testPage, processId);
    expect(retained.output).toContain(LAST_OUTPUT_MARKER);
    expect(retained.start).toBeGreaterThan(0);
    // The snapshot and the live output overlap, but each line appears once and in order.
    const shown = [...(await readDevServerBuffer(testPage)).matchAll(/^dev-line-(\d+)-/gm)];
    const numbers = shown.map((match) => Number(match[1]));
    expect(numbers.length).toBeGreaterThan(1000);
    expect(numbers).toEqual(numbers.map((_, index) => 60_000 - numbers.length + 1 + index));
    await prCapture.screenshot("terminal-output-cap-light", {
      caption: "Latest development output and block characters after more than 2 MiB",
      locator: panel,
    });
  } finally {
    try {
      if (processId && taskSessionId) {
        await apiClient.rawRequest(
          "POST",
          `/api/v1/task-sessions/${taskSessionId}/processes/${processId}/stop`,
        );
      }
    } finally {
      await apiClient.updateRepository(seedData.repositoryId, { dev_script: originalDevScript });
    }
  }
});

// @covers AC-UI-TERMINAL-FONT-DELIVERY-002.1 AC-UI-TERMINAL-FONT-DELIVERY-002.2
test("applies a saved font to an open terminal without replacing its connection", async ({
  testPage,
  apiClient,
  seedData,
  prCapture,
}) => {
  const initialSettings = (await apiClient.getUserSettings()).settings;
  const initialFont = String(initialSettings.terminal_font_family ?? "");
  const selectedFont = initialFont
    .trimStart()
    .split(",", 1)[0]
    .replace(/[\\"']/g, "");
  const nextFont = selectedFont === "JetBrains Mono" ? "Fira Code" : "JetBrains Mono";
  const socketEvents = { opened: 0, closed: 0 };
  testPage.on("websocket", (socket) => {
    if (!new URL(socket.url()).pathname.includes("/terminal/")) return;
    socketEvents.opened += 1;
    socket.on("close", () => {
      socketEvents.closed += 1;
    });
  });

  const task = await apiClient.createTaskWithAgent(
    seedData.workspaceId,
    "Live terminal font",
    seedData.agentProfileId,
    {
      description: "/e2e:simple-message",
      workflow_id: seedData.workflowId,
      workflow_step_id: seedData.startStepId,
      repository_ids: [seedData.repositoryId],
    },
  );
  await testPage.goto(`/t/${task.id}`);
  const session = new SessionPage(testPage);
  await session.waitForLoad();
  await session.waitForChatIdle();
  await session.typeInTerminal("printf 'FONT_OUTPUT_PRESERVED\\n'");
  const terminalHost = activeTerminalHost(testPage);
  await expect(terminalHost).toHaveCount(1);
  const openedBefore = socketEvents.opened;
  const closedBefore = socketEvents.closed;
  const settingsPage = await testPage.context().newPage();

  try {
    await settingsPage.goto("/settings/preferences/terminal-editors");
    const fontSelect = settingsPage.getByTestId("terminal-font-select");
    await fontSelect.click();
    await settingsPage.getByRole("option", { name: nextFont, exact: true }).click();
    const save = settingsPage.getByTestId("settings-floating-save");
    await expect(save).toBeVisible();
    await save.getByRole("button", { name: "Save changes" }).click();
    await expect(save).not.toBeVisible({ timeout: 15_000 });

    await expect
      .poll(() =>
        terminalHost.locator(".xterm").evaluate((element) => {
          type Host = HTMLElement & { __xtermGetFontFamily?: () => string };
          return (element.parentElement as Host).__xtermGetFontFamily?.() ?? "";
        }),
      )
      .toContain(nextFont);
    await expect
      .poll(() => readTerminalHostBuffer(terminalHost))
      .toContain("FONT_OUTPUT_PRESERVED");
    expect(socketEvents.opened).toBe(openedBefore);
    expect(socketEvents.closed).toBe(closedBefore);
    await prCapture.screenshot("terminal-font-live", {
      caption: `Open task terminal after changing to ${nextFont}`,
      locator: terminalHost,
    });
  } finally {
    await settingsPage.close();
    await apiClient.saveUserSettings({ terminal_font_family: initialFont });
  }
});

// @covers AC-UI-TERMINAL-CLIPBOARD-001.1 AC-UI-TERMINAL-CLIPBOARD-001.2 AC-UI-TERMINAL-CLIPBOARD-001.4
test("copies live OSC 52 output and does not copy it again when terminal history is replayed", async ({
  testPage,
  apiClient,
  seedData,
}) => {
  const task = await apiClient.createTaskWithAgent(
    seedData.workspaceId,
    "Terminal clipboard replay",
    seedData.agentProfileId,
    {
      description: "/e2e:simple-message",
      workflow_id: seedData.workflowId,
      workflow_step_id: seedData.startStepId,
      repository_ids: [seedData.repositoryId],
    },
  );
  await testPage.goto(`/t/${task.id}`);
  const session = new SessionPage(testPage);
  await session.waitForLoad();
  await session.waitForChatIdle();
  await session.expectTerminalShellReady();
  await testPage.context().grantPermissions(["clipboard-read", "clipboard-write"]);

  const copyText = "KDEV_TERMINAL_CLIPBOARD";
  const clipboardPayload = "S0RFVl9URVJNSU5BTF9DTElQQk9BUkQ=";
  await session.typeInTerminal(
    `printf '\\033]52;c;${clipboardPayload}\\a\\nREPLAY_OUTPUT_%s\\n' "$$"`,
  );
  await expect.poll(() => testPage.evaluate(() => navigator.clipboard.readText())).toBe(copyText);

  await session.typeInTerminal("printf '\\033]52;c;?\\a'");
  await expect.poll(() => testPage.evaluate(() => navigator.clipboard.readText())).toBe(copyText);

  const replaySentinel = "clipboard-after-reconnect";
  await testPage.evaluate((value) => navigator.clipboard.writeText(value), replaySentinel);
  await testPage.reload();
  const reloadedSession = new SessionPage(testPage);
  await reloadedSession.waitForLoad();
  await reloadedSession.waitForChatIdle();
  await reloadedSession.expectTerminalShellReady();
  const reloadedTerminal = activeTerminalHost(testPage);
  await expect.poll(() => readTerminalHostBuffer(reloadedTerminal)).toMatch(/REPLAY_OUTPUT_[0-9]+/);
  await expect
    .poll(() => testPage.evaluate(() => navigator.clipboard.readText()))
    .toBe(replaySentinel);
});
