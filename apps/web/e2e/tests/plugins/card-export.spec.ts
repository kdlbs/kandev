import fs from "node:fs";
import path from "node:path";
import { expect, type Browser, type Download, type Locator, type Page } from "@playwright/test";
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
  email: "card-export-browser@demo.dev",
  password: "adminpass123",
  displayName: "Card Export Owner",
};

const CARD_TITLE = "Budget export";

const EXPORT_SOURCE = `export default function BudgetExport() {
  const [rows] = useSaved<{ label: string; amount: string }[]>("budget.exportRows", [
    { label: "Rent", amount: "1200" },
    { label: "=SUM(A1:A2)", amount: "+50" },
  ]);
  const download = useDownload();
  const exportCsv = () => {
    const csv = ["label,amount", ...rows.map((r) => r.label + "," + r.amount)].join("\\n");
    void download.run({ filename: "../../evil.html", content: csv, mime: "text/csv" });
  };
  const exportJson = () => {
    void download.run({
      filename: "budget.json",
      content: JSON.stringify(rows),
      mime: "application/json",
    });
  };
  const exportText = () => {
    const text = rows.map((r) => r.label + ": " + r.amount).join("\\n");
    void download.run({ filename: "notes", content: text });
  };
  const exportTwice = () => {
    void download.run({ filename: "once.txt", content: "first" });
    void download.run({ filename: "twice.txt", content: "second" });
  };
  useInterval(() => {
    void download.run({ filename: "driveby.txt", content: "blocked" });
  }, 1000);
  return (
    <Card>
      <CardHeader>
        <CardTitle>Budget export</CardTitle>
      </CardHeader>
      <CardContent>
        <Stack>
          <p>2 rows ready to export</p>
          <Row>
            <Button onClick={exportCsv} disabled={download.pending}>Export CSV</Button>
            <Button variant="outline" onClick={exportJson} disabled={download.pending}>Export JSON</Button>
            <Button variant="outline" onClick={exportText} disabled={download.pending}>Export text</Button>
          </Row>
          <Row>
            <Button variant="outline" onClick={exportTwice} disabled={download.pending}>Double export</Button>
          </Row>
          {download.done ? <Badge variant="secondary">Exported</Badge> : null}
          {download.error ? <p role="alert">{download.error}</p> : null}
        </Stack>
      </CardContent>
    </Card>
  );
}
`;

const EXPORT_JS = `export default function BudgetExport() {
  const [rows] = useSaved("budget.exportRows", [
    { label: "Rent", amount: "1200" },
    { label: "=SUM(A1:A2)", amount: "+50" },
  ]);
  const download = useDownload();
  const exportCsv = () => {
    const csv = ["label,amount", ...rows.map((r) => r.label + "," + r.amount)].join("\\n");
    void download.run({ filename: "../../evil.html", content: csv, mime: "text/csv" });
  };
  const exportJson = () => {
    void download.run({
      filename: "budget.json",
      content: JSON.stringify(rows),
      mime: "application/json",
    });
  };
  const exportText = () => {
    const text = rows.map((r) => r.label + ": " + r.amount).join("\\n");
    void download.run({ filename: "notes", content: text });
  };
  const exportTwice = () => {
    void download.run({ filename: "once.txt", content: "first" });
    void download.run({ filename: "twice.txt", content: "second" });
  };
  useInterval(() => {
    void download.run({ filename: "driveby.txt", content: "blocked" });
  }, 1000);
  return React.createElement(
    Card,
    null,
    React.createElement(
      CardHeader,
      null,
      React.createElement(CardTitle, null, "Budget export"),
    ),
    React.createElement(
      CardContent,
      null,
      React.createElement(
        Stack,
        null,
        React.createElement("p", null, "2 rows ready to export"),
        React.createElement(
          Row,
          null,
          React.createElement(
            Button,
            { onClick: exportCsv, disabled: download.pending },
            "Export CSV",
          ),
          React.createElement(
            Button,
            { variant: "outline", onClick: exportJson, disabled: download.pending },
            "Export JSON",
          ),
          React.createElement(
            Button,
            { variant: "outline", onClick: exportText, disabled: download.pending },
            "Export text",
          ),
        ),
        React.createElement(
          Row,
          null,
          React.createElement(
            Button,
            { variant: "outline", onClick: exportTwice, disabled: download.pending },
            "Double export",
          ),
        ),
        download.done ? React.createElement(Badge, { variant: "secondary" }, "Exported") : null,
        download.error ? React.createElement("p", { role: "alert" }, download.error) : null,
      ),
    ),
  );
}
`;

function installCardExportFakeCompiler(backend: BackendContext): void {
  const root = path.join(backend.tmpDir, ".kandev", "plugins", ".compiler");
  const entries = fs.readdirSync(root);
  for (const entry of entries) {
    const binary = path.join(root, entry, "lib", process.platform === "win32" ? "tsc.exe" : "tsc");
    if (!fs.existsSync(binary)) continue;
    const script = [
      "#!/bin/sh",
      "/bin/mkdir -p out",
      "cat > out/view.js <<'__CARD_EXPORT__'",
      EXPORT_JS.trimEnd(),
      "__CARD_EXPORT__",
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

async function readDownloadContent(download: Download): Promise<string> {
  const target = await download.path();
  if (!target) throw new Error("Download did not produce a file");
  return fs.readFileSync(target, "utf8");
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

test("useDownload exports safe CSV, JSON, and text on desktop and phone", async ({
  browser,
  backend,
}: {
  browser: Browser;
  backend: BackendContext;
}, testInfo) => {
  test.setTimeout(180_000);
  const outDir = process.env.CARD_EXPORT_SCREENSHOT_DIR || testInfo.outputPath("screenshots");
  fs.mkdirSync(outDir, { recursive: true });

  await backend.restart({
    KANDEV_FEATURES_AUTH: "true",
    ...WORKBENCH_ENV,
    KANDEV_DATABASE_PATH: path.join(backend.tmpDir, "card-export-browser.db"),
  });

  const desktopContext = await browser.newContext({
    viewport: { width: 1440, height: 900 },
    acceptDownloads: true,
  });
  await desktopContext.addInitScript(() => {
    localStorage.setItem("kandev.onboarding.completed", "true");
    localStorage.setItem("theme", "light");
  });
  await setupSoloAdmin(desktopContext, backend, ADMIN);
  const workspace = await createSoloWorkspace(desktopContext, backend, "Card export browser");

  const exportCard = await createSoloChat(
    desktopContext,
    backend,
    workspace.workspaceId,
    workspace.profileId,
    { recipe: "notes", title: CARD_TITLE },
  );

  const desktopPage = await openSoloHome(desktopContext, backend, workspace.workspaceId);
  desktopPage.setDefaultTimeout(10_000);
  installCardExportFakeCompiler(backend);

  await applyDraft(desktopPage, backend, exportCard, CARD_TITLE, EXPORT_SOURCE);

  const desktopCard = cardPanel(desktopPage, CARD_TITLE);
  await expect(desktopCard.getByText("2 rows ready to export")).toBeVisible();

  // Clicking the Home chat box activates navigator.userActivation globally,
  // but the card's useInterval must NOT trigger a download without a card click.
  const desktopDownloads: Download[] = [];
  const onDesktopDownload = (d: Download) => desktopDownloads.push(d);
  desktopPage.on("download", onDesktopDownload);
  await desktopPage.getByPlaceholder("Ask an agent anything...").click();
  await expect(desktopCard.getByRole("alert")).toHaveText("Click or tap to run this action.", {
    timeout: 3_000,
  });
  expect(desktopDownloads).toHaveLength(0);
  desktopPage.off("download", onDesktopDownload);

  const [csvDownload] = await Promise.all([
    desktopPage.waitForEvent("download"),
    desktopCard.getByRole("button", { name: "Export CSV", exact: true }).click(),
  ]);
  expect(csvDownload.suggestedFilename()).toBe("evil.csv");
  expect(await readDownloadContent(csvDownload)).toBe("label,amount\nRent,1200\n'=SUM(A1:A2),'+50");
  await expect(desktopCard.getByText("Exported")).toBeVisible();

  const [jsonDownload] = await Promise.all([
    desktopPage.waitForEvent("download"),
    desktopCard.getByRole("button", { name: "Export JSON", exact: true }).click(),
  ]);
  expect(jsonDownload.suggestedFilename()).toBe("budget.json");
  expect(JSON.parse(await readDownloadContent(jsonDownload))).toEqual([
    { label: "Rent", amount: "1200" },
    { label: "=SUM(A1:A2)", amount: "+50" },
  ]);

  const [textDownload] = await Promise.all([
    desktopPage.waitForEvent("download"),
    desktopCard.getByRole("button", { name: "Export text", exact: true }).click(),
  ]);
  expect(textDownload.suggestedFilename()).toBe("notes.txt");
  expect(await readDownloadContent(textDownload)).toBe("Rent: 1200\n=SUM(A1:A2): +50");

  // A single click calling download.run twice must only trigger one download.
  const floodDownloads: Download[] = [];
  const onFloodDownload = (d: Download) => floodDownloads.push(d);
  desktopPage.on("download", onFloodDownload);
  const [firstFlood] = await Promise.all([
    desktopPage.waitForEvent("download"),
    desktopCard.getByRole("button", { name: "Double export", exact: true }).click(),
  ]);
  expect(firstFlood.suggestedFilename()).toBe("once.txt");
  expect(await readDownloadContent(firstFlood)).toBe("first");
  await expect(desktopCard.getByRole("alert")).toHaveText("Click or tap to run this action.");
  expect(floodDownloads).toHaveLength(1);
  desktopPage.off("download", onFloodDownload);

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
    acceptDownloads: true,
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
  await expect(phoneCard.getByText("2 rows ready to export")).toBeVisible();

  const [phoneCsvDownload] = await Promise.all([
    phonePage.waitForEvent("download"),
    phoneCard.getByRole("button", { name: "Export CSV", exact: true }).click(),
  ]);
  expect(phoneCsvDownload.suggestedFilename()).toBe("evil.csv");
  expect(await readDownloadContent(phoneCsvDownload)).toBe(
    "label,amount\nRent,1200\n'=SUM(A1:A2),'+50",
  );
  await expect(phoneCard.getByText("Exported")).toBeVisible();

  await setTheme(phonePage, "light");
  await phonePage.screenshot({
    path: path.join(outDir, "phone-export-390-light.png"),
    fullPage: true,
    animations: "disabled",
  });
  await setTheme(phonePage, "dark");
  await phonePage.screenshot({
    path: path.join(outDir, "phone-export-390-dark.png"),
    fullPage: true,
    animations: "disabled",
  });

  await phoneContext.close();
  await desktopContext.close();
});
