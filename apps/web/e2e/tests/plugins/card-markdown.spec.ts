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
  email: "card-markdown-browser@demo.dev",
  password: "adminpass123",
  displayName: "Card Markdown Owner",
};

const CARD_TITLE = "Weekly brief";

const BRIEF_MARKDOWN = [
  "# Weekly brief",
  "",
  "Status is **on track** with `2` open items.",
  "",
  "- Ship Row button packing fix",
  "- Add safe Markdown block",
  "",
  "| Area | Owner |",
  "| --- | --- |",
  "| Cards | Sam |",
  "",
  "[Read docs](https://example.com/docs) and [Blocked](javascript:alert(1))",
  "",
  "![Remote](https://evil.example/pixel.png)",
  "",
  "<script>window.__cardXss = 1;</script>",
].join("\n");

const MARKDOWN_SOURCE = `export default function WeeklyBrief() {
  const [content] = useSaved("brief.content", ${JSON.stringify(BRIEF_MARKDOWN)});
  return (
    <Card>
      <CardHeader>
        <CardTitle>${CARD_TITLE}</CardTitle>
      </CardHeader>
      <CardContent>
        <Stack>
          <Row>
            <span>Status</span>
            <Badge variant="secondary">Ready</Badge>
          </Row>
          <Markdown content={content} emptyText="No brief yet" />
          <Row>
            <Button>Edit</Button>
            <Button variant="outline">Share</Button>
            <Button variant="outline">Export</Button>
          </Row>
        </Stack>
      </CardContent>
    </Card>
  );
}
`;

const MARKDOWN_JS = `export default function WeeklyBrief() {
  const [content] = useSaved("brief.content", ${JSON.stringify(BRIEF_MARKDOWN)});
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
        React.createElement(
          Row,
          null,
          React.createElement("span", null, "Status"),
          React.createElement(Badge, { variant: "secondary" }, "Ready"),
        ),
        React.createElement(Markdown, { content: content, emptyText: "No brief yet" }),
        React.createElement(
          Row,
          null,
          React.createElement(Button, null, "Edit"),
          React.createElement(Button, { variant: "outline" }, "Share"),
          React.createElement(Button, { variant: "outline" }, "Export"),
        ),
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
      "cat > out/view.js <<'__CARD_MARKDOWN__'",
      MARKDOWN_JS.trimEnd(),
      "__CARD_MARKDOWN__",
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

async function expectCardSafeAndPacked(card: Locator, page: Page): Promise<void> {
  await expect(card.getByRole("heading", { level: 1, name: CARD_TITLE })).toBeVisible();
  await expect(card.getByText("on track")).toBeVisible();
  await expect(card.getByRole("cell", { name: "Sam" })).toBeVisible();

  const docsLink = card.getByRole("link", { name: "Read docs" });
  await expect(docsLink).toHaveAttribute("href", "https://example.com/docs");
  await expect(docsLink).toHaveAttribute("rel", "noopener noreferrer");
  await expect(card.getByRole("link", { name: "Blocked" })).toHaveCount(0);
  await expect(card.locator("img")).toHaveCount(0);
  await expect(card.locator("script")).toHaveCount(0);
  expect(await page.evaluate(() => (window as { __cardXss?: number }).__cardXss)).toBeUndefined();

  const editRowClass = await card
    .getByRole("button", { name: "Edit", exact: true })
    .locator("..")
    .getAttribute("class");
  expect(editRowClass).toContain("justify-start");

  const statusRowClass = await card
    .getByText("Status", { exact: true })
    .locator("..")
    .getAttribute("class");
  expect(statusRowClass).toContain("justify-between");
}

test("Markdown block and action-only Row packing work on desktop and phone", async ({
  browser,
  backend,
}: {
  browser: Browser;
  backend: BackendContext;
}, testInfo) => {
  test.setTimeout(180_000);
  const outDir = process.env.CARD_MARKDOWN_SCREENSHOT_DIR || testInfo.outputPath("screenshots");
  fs.mkdirSync(outDir, { recursive: true });

  await backend.restart({
    KANDEV_FEATURES_AUTH: "true",
    ...WORKBENCH_ENV,
    KANDEV_DATABASE_PATH: path.join(backend.tmpDir, "card-markdown-browser.db"),
  });

  const desktopContext = await browser.newContext({
    viewport: { width: 1440, height: 900 },
  });
  await desktopContext.addInitScript(() => {
    localStorage.setItem("kandev.onboarding.completed", "true");
    localStorage.setItem("theme", "light");
  });
  await setupSoloAdmin(desktopContext, backend, ADMIN);
  const workspace = await createSoloWorkspace(desktopContext, backend, "Card markdown browser");

  const briefCard = await createSoloChat(
    desktopContext,
    backend,
    workspace.workspaceId,
    workspace.profileId,
    { recipe: "notes", title: CARD_TITLE },
  );

  const desktopPage = await openSoloHome(desktopContext, backend, workspace.workspaceId);
  desktopPage.setDefaultTimeout(10_000);
  installFakeCompiler(backend);

  await applyDraft(desktopPage, backend, briefCard, CARD_TITLE, MARKDOWN_SOURCE);

  const desktopCard = cardPanel(desktopPage, CARD_TITLE);
  await expectCardSafeAndPacked(desktopCard, desktopPage);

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
  await expectCardSafeAndPacked(phoneCard, phonePage);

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

  await phoneContext.close();
  await desktopContext.close();
});
