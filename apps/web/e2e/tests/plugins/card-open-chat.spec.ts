import fs from "node:fs";
import path from "node:path";
import { expect, type Browser, type Locator, type Page } from "@playwright/test";
import { backendFixture as test } from "../../fixtures/backend";
import type { BackendContext } from "../../fixtures/backend";
import { WORKBENCH_ENV } from "../../helpers/workbench-mode";
import {
  applyDraft,
  createSoloChat,
  createSoloWorkspace,
  openSoloHome,
  setupSoloAdmin,
} from "../../helpers/chat-plugin-solo";

const ADMIN = {
  email: "card-open-chat-browser@demo.dev",
  password: "adminpass123",
  displayName: "Open Chat Owner",
};

const CARD_TITLE = "Weekly notes";

const CARD_SOURCE = `export default function WeeklyNotes() {
  const [note] = useSaved("notes.body", "Shipped Open chat and wide view for all live cards.");
  return (
    <Card>
      <CardHeader>
        <CardTitle>${CARD_TITLE}</CardTitle>
      </CardHeader>
      <CardContent>
        <Stack>
          <p>{note}</p>
        </Stack>
      </CardContent>
    </Card>
  );
}
`;

const CARD_JS = `export default function WeeklyNotes() {
  const [note] = useSaved("notes.body", "Shipped Open chat and wide view for all live cards.");
  return React.createElement(
    Card,
    null,
    React.createElement(CardHeader, null, React.createElement(CardTitle, null, ${JSON.stringify(CARD_TITLE)})),
    React.createElement(
      CardContent,
      null,
      React.createElement(Stack, null, React.createElement("p", { className: "text-sm" }, note)),
    ),
  );
}
`;

function installFakeCompiler(backend: BackendContext): void {
  const root = path.join(backend.tmpDir, ".kandev", "plugins", ".compiler");
  const entries = fs.readdirSync(root);
  for (const entry of entries) {
    const binary = path.join(root, entry, "lib", process.platform === "win32" ? "tsc.exe" : "tsc");
    if (!fs.existsSync(binary)) continue;
    const script = [
      "#!/bin/sh",
      "/bin/mkdir -p out",
      "cat > out/view.js <<'__CARD_OPEN_CHAT__'",
      CARD_JS.trimEnd(),
      "__CARD_OPEN_CHAT__",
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

test("Open chat and desktop expand work for non-task cards on desktop and phone", async ({
  browser,
  backend,
}: {
  browser: Browser;
  backend: BackendContext;
}, testInfo) => {
  test.setTimeout(180_000);
  const outDir = process.env.CARD_OPEN_CHAT_SCREENSHOT_DIR || testInfo.outputPath("screenshots");
  fs.mkdirSync(outDir, { recursive: true });

  await backend.restart({
    KANDEV_FEATURES_AUTH: "true",
    ...WORKBENCH_ENV,
    KANDEV_DATABASE_PATH: path.join(backend.tmpDir, "card-open-chat-browser.db"),
  });

  const desktopContext = await browser.newContext({
    viewport: { width: 1440, height: 900 },
  });
  await desktopContext.addInitScript(() => {
    localStorage.setItem("kandev.onboarding.completed", "true");
    localStorage.setItem("theme", "light");
  });
  await setupSoloAdmin(desktopContext, backend, ADMIN);
  const workspace = await createSoloWorkspace(desktopContext, backend, "Open chat browser");

  const card = await createSoloChat(
    desktopContext,
    backend,
    workspace.workspaceId,
    workspace.profileId,
    { recipe: "notes", title: CARD_TITLE },
  );

  const desktopPage = await openSoloHome(desktopContext, backend, workspace.workspaceId);
  desktopPage.setDefaultTimeout(10_000);
  installFakeCompiler(backend);

  await applyDraft(desktopPage, backend, card, CARD_TITLE, CARD_SOURCE);

  const desktopCard = cardPanel(desktopPage, CARD_TITLE);
  await expect(
    desktopCard.getByText("Shipped Open chat and wide view for all live cards."),
  ).toBeVisible();

  // Desktop card menu shows Open chat pointing at the originating task and session.
  const expectedHref = `/t/${encodeURIComponent(card.taskId)}?from=card&sessionId=${encodeURIComponent(card.sessionId)}`;
  await desktopCard.getByRole("button", { name: "Card actions" }).click();
  const openChatItem = desktopPage.getByRole("menuitem", { name: "Open chat" });
  await expect(openChatItem).toBeVisible();
  await expect(openChatItem).toHaveAttribute("href", expectedHref);

  await setTheme(desktopPage, "light");
  await desktopPage.screenshot({
    path: path.join(outDir, "menu-1440-light.png"),
    fullPage: true,
    animations: "disabled",
  });
  await setTheme(desktopPage, "dark");
  await desktopPage.screenshot({
    path: path.join(outDir, "menu-1440-dark.png"),
    fullPage: true,
    animations: "disabled",
  });

  await desktopPage.keyboard.press("Escape");

  // Non-task card can expand wider on desktop.
  await setTheme(desktopPage, "light");
  await desktopCard.getByRole("button", { name: "Open larger" }).click();
  const expandDialog = desktopPage.getByTestId("chat-card-expand-dialog");
  await expect(expandDialog).toBeVisible();
  await expect(
    expandDialog.getByText("Shipped Open chat and wide view for all live cards."),
  ).toBeVisible();

  await desktopPage.screenshot({
    path: path.join(outDir, "expanded-1440-light.png"),
    fullPage: true,
    animations: "disabled",
  });
  await setTheme(desktopPage, "dark");
  await desktopPage.screenshot({
    path: path.join(outDir, "expanded-1440-dark.png"),
    fullPage: true,
    animations: "disabled",
  });

  await desktopPage.keyboard.press("Escape");

  // Promote to page and verify Open chat in page menu navigates to the origin chat.
  await setTheme(desktopPage, "light");
  await desktopCard.getByRole("button", { name: "Card actions" }).click();
  await desktopPage.getByRole("menuitem", { name: "Open as page" }).click();
  await expect(desktopPage).toHaveURL(new RegExp(`/pages/`));

  await desktopPage.getByRole("button", { name: "Card actions" }).click();
  const pageOpenChat = desktopPage.getByRole("menuitem", { name: "Open chat" });
  await expect(pageOpenChat).toBeVisible();
  await expect(pageOpenChat).toHaveAttribute("href", expectedHref);
  await desktopPage.screenshot({
    path: path.join(outDir, "page-menu-1440-light.png"),
    fullPage: true,
    animations: "disabled",
  });

  await pageOpenChat.click();
  await expect(desktopPage).toHaveURL(
    new RegExp(`/t/${card.taskId}\\?from=card&sessionId=${card.sessionId}`),
  );

  // Phone viewport with 44px touch targets in card menu.
  const phoneContext = await browser.newContext({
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

  await phonePage.getByRole("button", { name: CARD_TITLE }).click();
  const phoneCard = cardPanel(phonePage, CARD_TITLE);
  await phoneCard.getByRole("button", { name: "Card actions" }).click();
  const phoneOpenChat = phonePage.getByRole("menuitem", { name: "Open chat" });
  await expect(phoneOpenChat).toBeVisible();
  await expect(phoneOpenChat).toHaveAttribute("href", expectedHref);
  await expect
    .poll(async () => (await phoneOpenChat.boundingBox())?.height ?? 0)
    .toBeGreaterThanOrEqual(44);

  await setTheme(phonePage, "light");
  await phonePage.screenshot({
    path: path.join(outDir, "phone-menu-390-light.png"),
    fullPage: true,
    animations: "disabled",
  });
  await setTheme(phonePage, "dark");
  await phonePage.screenshot({
    path: path.join(outDir, "phone-menu-390-dark.png"),
    fullPage: true,
    animations: "disabled",
  });

  await phoneContext.close();
  await desktopContext.close();
});
