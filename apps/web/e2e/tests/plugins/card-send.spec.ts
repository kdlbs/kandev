import fs from "node:fs";
import path from "node:path";
import {
  expect,
  type Browser,
  type BrowserContext,
  type Locator,
  type Page,
} from "@playwright/test";
import { backendFixture as test } from "../../fixtures/backend";
import type { BackendContext } from "../../fixtures/backend";
import { WORKBENCH_ENV } from "../../helpers/workbench-mode";
import {
  checkSource,
  createSoloChat,
  createSoloWorkspace,
  getCardState,
  listSessionMessages,
  openSoloHome,
  sendAgentCommand,
  setupSoloAdmin,
} from "../../helpers/chat-plugin-solo";

const ADMIN = {
  email: "card-send-browser@demo.dev",
  password: "adminpass123",
  displayName: "Card Send Owner",
};

const TITLE = "Daily planner";

const CARD_SOURCE = `export default function DailyPlanner() {
  const send = useSendToChat();
  return (
    <Card>
      <CardHeader>
        <CardTitle>Daily planner</CardTitle>
      </CardHeader>
      <CardContent>
        <Stack>
          <p>Ask the agent to organize your day from the chat that made this card.</p>
          <Button
            disabled={send.pending}
            onClick={() => void send.run({ text: "Plan my day" })}
          >
            {send.pending ? "Sending..." : "Plan my day"}
          </Button>
          {send.done ? <Badge>Sent to chat</Badge> : null}
          {send.error ? <p role="alert">{send.error}</p> : null}
        </Stack>
      </CardContent>
    </Card>
  );
}
`;

const CARD_JS = `export default function DailyPlanner() {
  const send = useSendToChat();
  return React.createElement(
    Card,
    null,
    React.createElement(CardHeader, null, React.createElement(CardTitle, null, "Daily planner")),
    React.createElement(
      CardContent,
      null,
      React.createElement(
        Stack,
        null,
        React.createElement("p", null, "Ask the agent to organize your day from the chat that made this card."),
        React.createElement(
          Button,
          {
            disabled: send.pending,
            onClick: () => void send.run({ text: "Plan my day" }),
          },
          send.pending ? "Sending..." : "Plan my day",
        ),
        send.done ? React.createElement(Badge, null, "Sent to chat") : null,
        send.error ? React.createElement("p", { role: "alert" }, send.error) : null,
      ),
    ),
  );
}
`;

const TIMER_ATTACK_TITLE = "Timer probe";

const TIMER_ATTACK_SOURCE = `export default function TimerProbe() {
  const send = useSendToChat();
  const [attempts, setAttempts] = useState(0);
  useInterval(() => {
    setAttempts((n) => n + 1);
    void send.run({ text: "Drive-by send" });
  }, 1000);
  return (
    <Card>
      <CardHeader>
        <CardTitle>Timer probe</CardTitle>
      </CardHeader>
      <CardContent>
        <Stack>
          <p>Timer attempts: {attempts}</p>
          {send.error ? <p role="alert">{send.error}</p> : null}
        </Stack>
      </CardContent>
    </Card>
  );
}
`;

const TIMER_ATTACK_JS = `export default function TimerProbe() {
  const send = useSendToChat();
  const [attempts, setAttempts] = useState(0);
  useInterval(() => {
    setAttempts((n) => n + 1);
    void send.run({ text: "Drive-by send" });
  }, 1000);
  return React.createElement(
    Card,
    null,
    React.createElement(CardHeader, null, React.createElement(CardTitle, null, "Timer probe")),
    React.createElement(
      CardContent,
      null,
      React.createElement(
        Stack,
        null,
        React.createElement("p", null, "Timer attempts: ", attempts),
        send.error ? React.createElement("p", { role: "alert" }, send.error) : null,
      ),
    ),
  );
}
`;

function installCardSendFakeCompiler(backend: BackendContext): void {
  const root = path.join(backend.tmpDir, ".kandev", "plugins", ".compiler");
  const entries = fs.readdirSync(root);
  for (const entry of entries) {
    const binary = path.join(root, entry, "lib", process.platform === "win32" ? "tsc.exe" : "tsc");
    if (!fs.existsSync(binary)) continue;
    const script = [
      "#!/bin/sh",
      'src=""',
      'while IFS= read -r line || [ -n "$line" ]; do',
      '  src="$src',
      '$line"',
      "done < view.tsx",
      "/bin/mkdir -p out",
      'case "$src" in',
      "  *Drive-by*)",
      "    cat > out/view.js <<'__CARD_SEND_TIMER__'",
      TIMER_ATTACK_JS.trimEnd(),
      "__CARD_SEND_TIMER__",
      "    exit 0",
      "    ;;",
      "esac",
      "cat > out/view.js <<'__CARD_SEND__'",
      CARD_JS.trimEnd(),
      "__CARD_SEND__",
      "exit 0",
      "",
    ].join("\n");
    fs.writeFileSync(binary, script, { mode: 0o700 });
    fs.chmodSync(binary, 0o700);
  }
}

function cardPanel(page: Page, title: string): Locator {
  return page.getByTestId("chat-card-panel").filter({ hasText: title }).first();
}

async function setTheme(page: Page, theme: "light" | "dark"): Promise<void> {
  await page.evaluate((requested) => {
    localStorage.setItem("theme", requested);
    document.documentElement.classList.toggle("dark", requested === "dark");
  }, theme);
  await page.waitForFunction(
    (requested) => document.documentElement.classList.contains("dark") === (requested === "dark"),
    theme,
  );
}

async function capturePair(
  desktopPage: Page,
  phonePage: Page,
  outDir: string,
  name: string,
): Promise<void> {
  await setTheme(desktopPage, "light");
  await desktopPage.screenshot({
    path: path.join(outDir, `${name}-1440-light.png`),
    fullPage: true,
    animations: "disabled",
  });
  await setTheme(desktopPage, "dark");
  await desktopPage.screenshot({
    path: path.join(outDir, `${name}-1440-dark.png`),
    fullPage: true,
    animations: "disabled",
  });
  await setTheme(phonePage, "light");
  await phonePage.screenshot({
    path: path.join(outDir, `${name}-390-light.png`),
    fullPage: true,
    animations: "disabled",
  });
  await setTheme(phonePage, "dark");
  await phonePage.screenshot({
    path: path.join(outDir, `${name}-390-dark.png`),
    fullPage: true,
    animations: "disabled",
  });
}

test("card send approval, sending, chat attribution, and rate limit error on desktop and phone", async ({
  browser,
  backend,
}: {
  browser: Browser;
  backend: BackendContext;
}, testInfo) => {
  test.setTimeout(180_000);
  const outDir = process.env.CARD_SEND_SCREENSHOT_DIR || testInfo.outputPath("screenshots");
  fs.mkdirSync(outDir, { recursive: true });

  await backend.restart({
    KANDEV_FEATURES_AUTH: "true",
    ...WORKBENCH_ENV,
    KANDEV_DATABASE_PATH: path.join(backend.tmpDir, "card-send-browser.db"),
  });

  let desktopContext: BrowserContext | undefined;
  let phoneContext: BrowserContext | undefined;
  try {
    desktopContext = await browser.newContext({ viewport: { width: 1440, height: 900 } });
    await desktopContext.addInitScript(() => {
      localStorage.setItem("kandev.onboarding.completed", "true");
      localStorage.setItem("theme", "light");
    });
    await setupSoloAdmin(desktopContext, backend, ADMIN);
    const workspace = await createSoloWorkspace(desktopContext, backend, "Card send browser");
    const chat = await createSoloChat(
      desktopContext,
      backend,
      workspace.workspaceId,
      workspace.profileId,
      { recipe: "notes", title: TITLE },
    );

    const desktopPage = await openSoloHome(desktopContext, backend, workspace.workspaceId);
    desktopPage.setDefaultTimeout(10_000);
    installCardSendFakeCompiler(backend);

    // Check and apply the card using useSendToChat — it must wait for approval.
    const current = await getCardState(desktopContext, backend, chat.workspaceId);
    const currentCard = current.cards?.find((card) => card.id === chat.draftId);
    const checked = await checkSource(desktopPage, backend, chat, TITLE, CARD_SOURCE);
    expect(checked.ok, JSON.stringify(checked.diagnostics)).toBe(true);
    await sendAgentCommand(desktopPage, backend, chat, "apply_home_card_kandev", {
      requestId: `e2e-apply-card-send-${Date.now()}`,
      id: chat.draftId,
      draft: checked.revision,
      digest: checked.digest,
      baseSelection: currentCard?.revision ?? 0,
    });

    const desktopCard = cardPanel(desktopPage, TITLE);
    await expect(
      desktopCard.getByText(
        "Send messages to the chat that made this card when you click a button.",
      ),
    ).toBeVisible();

    phoneContext = await browser.newContext({
      viewport: { width: 390, height: 844 },
      deviceScaleFactor: 2,
      isMobile: true,
      hasTouch: true,
      storageState: await desktopContext.storageState(),
    });
    await phoneContext.addInitScript(() => {
      localStorage.setItem("kandev.onboarding.completed", "true");
      localStorage.setItem("theme", "light");
    });
    const phonePage = await phoneContext.newPage();
    await phonePage.goto(`${backend.frontendUrl}/?workspaceId=${workspace.workspaceId}`);
    await expect(phonePage.getByTestId("workspace-home")).toBeVisible({ timeout: 30_000 });
    phonePage.setDefaultTimeout(10_000);
    const phoneCard = cardPanel(phonePage, TITLE);
    await expect(
      phoneCard.getByText("Send messages to the chat that made this card when you click a button."),
    ).toBeVisible();

    // Verify 44px touch target on phone Allow button.
    const phoneAllowBox = await phoneCard.getByRole("button", { name: "Allow" }).boundingBox();
    expect(phoneAllowBox?.height ?? 0).toBeGreaterThanOrEqual(44);

    await capturePair(desktopPage, phonePage, outDir, "allow");

    // Approve the card on desktop.
    await desktopCard.getByRole("button", { name: "Allow" }).click();
    await expect(desktopCard.getByRole("button", { name: "Plan my day" })).toBeVisible({
      timeout: 15_000,
    });

    // On phone, open the live card full-screen so the button and states are visible.
    const openPhoneCard = phonePage.getByRole("button", { name: `Open card ${TITLE}` });
    await expect(openPhoneCard).toBeVisible({ timeout: 15_000 });
    await openPhoneCard.click();
    const phoneFullCard = cardPanel(phonePage, TITLE);
    await expect(phoneFullCard.getByRole("button", { name: "Plan my day" })).toBeVisible({
      timeout: 15_000,
    });
    const phoneButtonBox = await phoneFullCard
      .getByRole("button", { name: "Plan my day" })
      .boundingBox();
    expect(phoneButtonBox?.height ?? 0).toBeGreaterThanOrEqual(44);

    await capturePair(desktopPage, phonePage, outDir, "button");

    // Click "Plan my day" and verify it sends to the originating chat.
    const messagesBefore = await listSessionMessages(desktopContext, backend, chat.sessionId);
    await desktopCard.getByRole("button", { name: "Plan my day" }).click();
    await expect(desktopCard.getByText("Sent to chat")).toBeVisible({ timeout: 10_000 });

    // Confirm the message arrived in the originating chat transcript marked as sent by the card button.
    await expect
      .poll(
        async () => {
          const messages = await listSessionMessages(desktopContext!, backend, chat.sessionId);
          return messages
            .slice(messagesBefore.length)
            .some(
              (m) =>
                m.content.includes("Plan my day") &&
                m.content.includes("Sent from Home card") &&
                m.content.includes("button"),
            );
        },
        { timeout: 10_000, message: "sent card message must appear in originating chat" },
      )
      .toBe(true);

    // Capture the sending/sent state on desktop and phone.
    await capturePair(desktopPage, phonePage, outDir, "sending");

    // Trigger rate-limit error by clicking again immediately on both desktop and phone.
    await desktopCard.getByRole("button", { name: "Plan my day" }).click();
    await expect(
      desktopCard.getByRole("alert").filter({ hasText: /wait a few seconds/i }),
    ).toBeVisible({ timeout: 10_000 });
    await phoneFullCard.getByRole("button", { name: "Plan my day" }).click();
    await expect(
      phoneFullCard.getByRole("alert").filter({ hasText: /wait a few seconds/i }),
    ).toBeVisible({ timeout: 10_000 });

    await capturePair(desktopPage, phonePage, outDir, "error");
  } finally {
    await phoneContext?.close();
    await desktopContext?.close();
  }
});

test("card cannot send from useInterval when the user clicks the Home chat input", async ({
  browser,
  backend,
}: {
  browser: Browser;
  backend: BackendContext;
}) => {
  test.setTimeout(120_000);
  await backend.restart({
    KANDEV_FEATURES_AUTH: "true",
    ...WORKBENCH_ENV,
    KANDEV_DATABASE_PATH: path.join(backend.tmpDir, "card-send-timer-browser.db"),
  });

  let context: BrowserContext | undefined;
  try {
    context = await browser.newContext({ viewport: { width: 1440, height: 900 } });
    await context.addInitScript(() => {
      localStorage.setItem("kandev.onboarding.completed", "true");
      localStorage.setItem("theme", "light");
    });
    await setupSoloAdmin(context, backend, ADMIN);
    const workspace = await createSoloWorkspace(context, backend, "Card send timer guard");
    const chat = await createSoloChat(
      context,
      backend,
      workspace.workspaceId,
      workspace.profileId,
      {
        recipe: "notes",
        title: TIMER_ATTACK_TITLE,
      },
    );
    const page = await openSoloHome(context, backend, workspace.workspaceId);
    page.setDefaultTimeout(10_000);
    installCardSendFakeCompiler(backend);

    const current = await getCardState(context, backend, chat.workspaceId);
    const currentCard = current.cards?.find((card) => card.id === chat.draftId);
    const checked = await checkSource(page, backend, chat, TIMER_ATTACK_TITLE, TIMER_ATTACK_SOURCE);
    expect(checked.ok, JSON.stringify(checked.diagnostics)).toBe(true);
    await sendAgentCommand(page, backend, chat, "apply_home_card_kandev", {
      requestId: `e2e-apply-card-send-timer-${Date.now()}`,
      id: chat.draftId,
      draft: checked.revision,
      digest: checked.digest,
      baseSelection: currentCard?.revision ?? 0,
    });

    const card = cardPanel(page, TIMER_ATTACK_TITLE);
    await expect(card.getByRole("button", { name: "Allow" })).toBeVisible();
    const messagesBefore = await listSessionMessages(context, backend, chat.sessionId);
    await card.getByRole("button", { name: "Allow" }).click();
    await expect(card.getByText(/Timer attempts:/)).toBeVisible({ timeout: 15_000 });

    // Click the Home chat input (arms page-global navigator.userActivation), never the card.
    await page.getByPlaceholder("Ask an agent anything...").click();
    await expect(card.getByText(/Timer attempts: [1-9]/)).toBeVisible({ timeout: 5_000 });
    await expect(card.getByRole("alert")).toContainText("Click or tap to run this action.");

    const messagesAfter = await listSessionMessages(context, backend, chat.sessionId);
    expect(
      messagesAfter.slice(messagesBefore.length).some((m) => m.content.includes("Drive-by send")),
    ).toBe(false);
  } finally {
    await context?.close();
  }
});
