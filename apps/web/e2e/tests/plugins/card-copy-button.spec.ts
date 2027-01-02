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
  email: "card-copy-button-browser@demo.dev",
  password: "adminpass123",
  displayName: "Copy Button Owner",
};

const CARD_TITLE = "Daily standup";
const STANDUP_TEXT = "Yesterday: shipped CopyButton\nToday: review PR\nBlockers: none";

const CARD_SOURCE = `export default function DailyStandup() {
  const [notes] = useSaved("standup.notes", ${JSON.stringify(STANDUP_TEXT)});
  const [oversized] = useSaved("standup.oversized", "x".repeat(131073));
  return (
    <Card>
      <CardHeader>
        <CardTitle>${CARD_TITLE}</CardTitle>
      </CardHeader>
      <CardContent>
        <Stack>
          <p>{notes}</p>
          <Row>
            <CopyButton label="Copy standup" text={notes} copiedLabel="Copied" />
            <Button variant="outline" onClick={() => {}}>Refresh</Button>
          </Row>
          <CopyButton label="Copy oversized" text={oversized} />
        </Stack>
      </CardContent>
    </Card>
  );
}
`;

const CARD_JS = `export default function DailyStandup() {
  const [notes] = useSaved("standup.notes", ${JSON.stringify(STANDUP_TEXT)});
  const [oversized] = useSaved("standup.oversized", "x".repeat(131073));
  return React.createElement(
    Card,
    null,
    React.createElement(CardHeader, null, React.createElement(CardTitle, null, ${JSON.stringify(CARD_TITLE)})),
    React.createElement(
      CardContent,
      null,
      React.createElement(
        Stack,
        null,
        React.createElement("p", { className: "whitespace-pre-line text-sm" }, notes),
        React.createElement(
          Row,
          null,
          React.createElement(CopyButton, {
            label: "Copy standup",
            text: notes,
            copiedLabel: "Copied",
          }),
          React.createElement(Button, { variant: "outline", onClick: () => {} }, "Refresh"),
        ),
        React.createElement(CopyButton, {
          label: "Copy oversized",
          text: oversized,
        }),
      ),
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
      "cat > out/view.js <<'__CARD_COPY_BUTTON__'",
      CARD_JS.trimEnd(),
      "__CARD_COPY_BUTTON__",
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

test("CopyButton works with real clicks on plain HTTP on desktop and phone", async ({
  browser,
  backend,
}: {
  browser: Browser;
  backend: BackendContext;
}, testInfo) => {
  test.setTimeout(180_000);
  const outDir = process.env.CARD_COPY_BUTTON_SCREENSHOT_DIR || testInfo.outputPath("screenshots");
  fs.mkdirSync(outDir, { recursive: true });

  await backend.restart({
    KANDEV_FEATURES_AUTH: "true",
    ...WORKBENCH_ENV,
    KANDEV_DATABASE_PATH: path.join(backend.tmpDir, "card-copy-button-browser.db"),
  });

  const desktopContext = await browser.newContext({
    viewport: { width: 1440, height: 900 },
  });
  await desktopContext.addInitScript(() => {
    localStorage.setItem("kandev.onboarding.completed", "true");
    localStorage.setItem("theme", "light");
  });
  await setupSoloAdmin(desktopContext, backend, ADMIN);
  const workspace = await createSoloWorkspace(desktopContext, backend, "Copy button browser");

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
  const copyButton = desktopCard.getByRole("button", { name: "Copy standup" });
  await expect(copyButton).toBeVisible();

  // Verify CopyButton + Button pack together from the start in Row.
  const actionRowClass = await copyButton.locator("..").locator("..").getAttribute("class");
  expect(actionRowClass).toContain("justify-start");

  await setTheme(desktopPage, "light");
  await desktopPage.screenshot({
    path: path.join(outDir, "home-1440-light.png"),
    fullPage: true,
    animations: "disabled",
  });
  await setTheme(desktopPage, "dark");
  await desktopPage.screenshot({
    path: path.join(outDir, "home-1440-dark.png"),
    fullPage: true,
    animations: "disabled",
  });

  // Real click inside CardUserGestureBoundary copies text and announces Copied.
  await setTheme(desktopPage, "light");
  await copyButton.click();
  await expect(desktopCard.getByRole("button", { name: "Copied" })).toBeVisible();
  await expect(desktopCard.locator('[aria-live="polite"]').first()).toHaveText("Copied");

  // Click oversized copy button to trigger inline size-cap alert.
  await desktopCard.getByRole("button", { name: "Copy oversized" }).click();
  await expect(desktopCard.getByRole("alert")).toContainText("128 KB");

  await desktopPage.screenshot({
    path: path.join(outDir, "copied-error-1440-light.png"),
    fullPage: true,
    animations: "disabled",
  });
  await setTheme(desktopPage, "dark");
  await desktopPage.screenshot({
    path: path.join(outDir, "copied-error-1440-dark.png"),
    fullPage: true,
    animations: "disabled",
  });

  // Wait for copied confirmation to reset back to label.
  await expect(desktopCard.getByRole("button", { name: "Copy standup" })).toBeVisible({
    timeout: 5_000,
  });

  // Phone viewport with 44px touch targets.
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
  const phoneCopyButton = phoneCard.getByRole("button", { name: "Copy standup" });
  const phoneCopyBox = await phoneCopyButton.boundingBox();
  expect(phoneCopyBox?.height ?? 0).toBeGreaterThanOrEqual(44);

  await setTheme(phonePage, "light");
  await phonePage.screenshot({
    path: path.join(outDir, "phone-390-light.png"),
    fullPage: true,
    animations: "disabled",
  });
  await setTheme(phonePage, "dark");
  await phonePage.screenshot({
    path: path.join(outDir, "phone-390-dark.png"),
    fullPage: true,
    animations: "disabled",
  });

  await setTheme(phonePage, "light");
  await phoneCopyButton.click();
  await expect(phoneCard.getByRole("button", { name: "Copied" })).toBeVisible();

  await phoneContext.close();
  await desktopContext.close();
});
