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
  email: "card-confirm-switch-browser@demo.dev",
  password: "adminpass123",
  displayName: "Confirm Switch Owner",
};

const CARD_TITLE = "Focus settings";

const CARD_SOURCE = `export default function FocusSettings() {
  const [autoArchive, setAutoArchive] = useSaved("focus.autoArchive", true);
  const [completed, setCompleted] = useSaved("focus.completed", 2);
  return (
    <Card>
      <CardHeader>
        <CardTitle>${CARD_TITLE}</CardTitle>
      </CardHeader>
      <CardContent>
        <Stack>
          <Row>
            <span>Status</span>
            <Badge variant="secondary">{autoArchive ? "Auto on" : "Auto off"}</Badge>
          </Row>
          <Switch
            label="Auto archive completed items"
            checked={autoArchive}
            onCheckedChange={setAutoArchive}
          />
          <Row>
            <span>Completed items</span>
            <Badge variant="secondary">{String(completed)}</Badge>
          </Row>
          <Row>
            <ConfirmButton
              label="Clear completed"
              title="Clear completed items?"
              description="This resets the completed counter back to zero."
              confirmLabel="Clear all"
              onConfirm={() => setCompleted(0)}
            />
            <Button variant="outline" onClick={() => setCompleted((n) => n + 1)}>
              Add one
            </Button>
          </Row>
        </Stack>
      </CardContent>
    </Card>
  );
}
`;

const CARD_JS = `export default function FocusSettings() {
  const [autoArchive, setAutoArchive] = useSaved("focus.autoArchive", true);
  const [completed, setCompleted] = useSaved("focus.completed", 2);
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
          React.createElement(Badge, { variant: "secondary" }, autoArchive ? "Auto on" : "Auto off"),
        ),
        React.createElement(Switch, {
          label: "Auto archive completed items",
          checked: autoArchive,
          onCheckedChange: setAutoArchive,
        }),
        React.createElement(
          Row,
          null,
          React.createElement("span", null, "Completed items"),
          React.createElement(Badge, { variant: "secondary" }, String(completed)),
        ),
        React.createElement(
          Row,
          null,
          React.createElement(ConfirmButton, {
            label: "Clear completed",
            title: "Clear completed items?",
            description: "This resets the completed counter back to zero.",
            confirmLabel: "Clear all",
            onConfirm: () => setCompleted(0),
          }),
          React.createElement(
            Button,
            { variant: "outline", onClick: () => setCompleted((n) => n + 1) },
            "Add one",
          ),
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
      "cat > out/view.js <<'__CARD_CONFIRM_SWITCH__'",
      CARD_JS.trimEnd(),
      "__CARD_CONFIRM_SWITCH__",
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

test("Switch and ConfirmButton work with real clicks on desktop and phone", async ({
  browser,
  backend,
}: {
  browser: Browser;
  backend: BackendContext;
}, testInfo) => {
  test.setTimeout(180_000);
  const outDir =
    process.env.CARD_CONFIRM_SWITCH_SCREENSHOT_DIR || testInfo.outputPath("screenshots");
  fs.mkdirSync(outDir, { recursive: true });

  await backend.restart({
    KANDEV_FEATURES_AUTH: "true",
    ...WORKBENCH_ENV,
    KANDEV_DATABASE_PATH: path.join(backend.tmpDir, "card-confirm-switch-browser.db"),
  });

  const desktopContext = await browser.newContext({
    viewport: { width: 1440, height: 900 },
  });
  await desktopContext.addInitScript(() => {
    localStorage.setItem("kandev.onboarding.completed", "true");
    localStorage.setItem("theme", "light");
  });
  await setupSoloAdmin(desktopContext, backend, ADMIN);
  const workspace = await createSoloWorkspace(desktopContext, backend, "Confirm switch browser");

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
  const desktopSwitch = desktopCard.getByRole("switch", { name: "Auto archive completed items" });
  await expect(desktopSwitch).toHaveAttribute("aria-checked", "true");
  await expect(desktopCard.getByText("Auto on")).toBeVisible();

  await desktopSwitch.click();
  await expect(desktopSwitch).toHaveAttribute("aria-checked", "false");
  await expect(desktopCard.getByText("Auto off")).toBeVisible();

  await desktopSwitch.click();
  await expect(desktopSwitch).toHaveAttribute("aria-checked", "true");
  await expect(desktopCard.getByText("Auto on")).toBeVisible();

  // Verify ConfirmButton + Button pack together from the start in Row.
  const actionRowClass = await desktopCard
    .getByRole("button", { name: "Clear completed" })
    .locator("..")
    .getAttribute("class");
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

  // Cancel does not reset count; Confirm resets count to 0.
  await setTheme(desktopPage, "light");
  await expect(desktopCard.getByText("2", { exact: true })).toBeVisible();
  await desktopCard.getByRole("button", { name: "Clear completed" }).click();
  const desktopDialog = desktopPage.getByRole("alertdialog");
  await expect(desktopDialog).toBeVisible();
  await desktopPage.screenshot({
    path: path.join(outDir, "dialog-1440-light.png"),
    fullPage: true,
    animations: "disabled",
  });
  await setTheme(desktopPage, "dark");
  await desktopPage.screenshot({
    path: path.join(outDir, "dialog-1440-dark.png"),
    fullPage: true,
    animations: "disabled",
  });
  await setTheme(desktopPage, "light");
  await desktopDialog.getByRole("button", { name: "Cancel" }).click();
  await expect(desktopDialog).toHaveCount(0);
  await expect(desktopCard.getByText("2", { exact: true })).toBeVisible();

  await desktopCard.getByRole("button", { name: "Clear completed" }).click();
  await desktopPage.getByRole("alertdialog").getByRole("button", { name: "Clear all" }).click();
  await expect(desktopPage.getByRole("alertdialog")).toHaveCount(0);
  await expect(desktopCard.getByText("0", { exact: true })).toBeVisible();

  // Phone viewport with touch targets.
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

  const phoneSwitchLabel = phoneCard.getByText("Auto archive completed items");
  const phoneSwitchBox = await phoneSwitchLabel.boundingBox();
  expect(phoneSwitchBox?.height ?? 0).toBeGreaterThanOrEqual(44);

  const phoneClearButton = phoneCard.getByRole("button", { name: "Clear completed" });
  const phoneClearBox = await phoneClearButton.boundingBox();
  expect(phoneClearBox?.height ?? 0).toBeGreaterThanOrEqual(44);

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
  await phoneClearButton.click();
  const phoneDialog = phonePage.getByRole("alertdialog");
  await expect(phoneDialog).toBeVisible();
  await expect
    .poll(
      async () =>
        (await phoneDialog.getByRole("button", { name: "Cancel" }).boundingBox())?.height ?? 0,
    )
    .toBeGreaterThanOrEqual(44);
  await expect
    .poll(
      async () =>
        (await phoneDialog.getByRole("button", { name: "Clear all" }).boundingBox())?.height ?? 0,
    )
    .toBeGreaterThanOrEqual(44);
  await phonePage.screenshot({
    path: path.join(outDir, "phone-390-dialog-light.png"),
    fullPage: true,
    animations: "disabled",
  });
  await setTheme(phonePage, "dark");
  await phonePage.screenshot({
    path: path.join(outDir, "phone-390-dialog-dark.png"),
    fullPage: true,
    animations: "disabled",
  });
  await phoneDialog.getByRole("button", { name: "Cancel" }).click();

  await phoneContext.close();
  await desktopContext.close();
});
