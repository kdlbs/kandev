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
  email: "card-file-picker-browser@demo.dev",
  password: "adminpass123",
  displayName: "Card File Picker Owner",
};

const CARD_TITLE = "CSV importer";

const IMPORTER_SOURCE = `export default function CsvImporter() {
  const [imported, setImported] = useSaved<{ name: string; size: number; rows: number; preview: string } | null>(
    "importer.last",
    null,
  );
  const [error, setError] = useState("");
  return (
    <Card>
      <CardHeader>
        <CardTitle>${CARD_TITLE}</CardTitle>
      </CardHeader>
      <CardContent>
        <Stack>
          <FilePicker
            label="Import CSV"
            accept={[".csv", ".json", ".txt", ".md"]}
            onFile={(file) => {
              setError("");
              const lines = file.text.trim().replaceAll("\\r\\n", "\\n").split("\\n").filter(Boolean);
              setImported({
                name: file.name,
                size: file.size,
                rows: Math.max(0, lines.length - 1),
                preview: lines.slice(0, 3).join("\\n"),
              });
            }}
            onError={(message) => setError(message)}
          />
          {error ? <p role="alert">{error}</p> : null}
          {imported ? (
            <Stack>
              <Row>
                <span>{imported.name}</span>
                <Badge variant="secondary">{imported.rows} rows</Badge>
              </Row>
              <pre>{imported.preview}</pre>
            </Stack>
          ) : (
            <EmptyState
              title="No file imported"
              description="Choose a CSV, JSON, TXT, or MD file to read it in this browser."
            />
          )}
        </Stack>
      </CardContent>
    </Card>
  );
}
`;

const IMPORTER_JS = `export default function CsvImporter() {
  const [imported, setImported] = useSaved("importer.last", null);
  const [error, setError] = useState("");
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
        React.createElement(FilePicker, {
          label: "Import CSV",
          accept: [".csv", ".json", ".txt", ".md"],
          onFile: (file) => {
            setError("");
            const lines = file.text.trim().replaceAll("\\r\\n", "\\n").split("\\n").filter(Boolean);
            setImported({
              name: file.name,
              size: file.size,
              rows: Math.max(0, lines.length - 1),
              preview: lines.slice(0, 3).join("\\n"),
            });
          },
          onError: (message) => setError(message),
        }),
        error ? React.createElement("p", { role: "alert" }, error) : null,
        imported
          ? React.createElement(
              Stack,
              null,
              React.createElement(
                Row,
                null,
                React.createElement("span", null, imported.name),
                React.createElement(Badge, { variant: "secondary" }, imported.rows + " rows"),
              ),
              React.createElement("pre", null, imported.preview),
            )
          : React.createElement(EmptyState, {
              title: "No file imported",
              description: "Choose a CSV, JSON, TXT, or MD file to read it in this browser.",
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
      "cat > out/view.js <<'__CARD_FILE_PICKER__'",
      IMPORTER_JS.trimEnd(),
      "__CARD_FILE_PICKER__",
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

test("FilePicker imports local CSV, rejects disallowed types, and meets phone touch target", async ({
  browser,
  backend,
}: {
  browser: Browser;
  backend: BackendContext;
}, testInfo) => {
  test.setTimeout(180_000);
  const outDir = process.env.CARD_FILE_PICKER_SCREENSHOT_DIR || testInfo.outputPath("screenshots");
  fs.mkdirSync(outDir, { recursive: true });

  await backend.restart({
    KANDEV_FEATURES_AUTH: "true",
    ...WORKBENCH_ENV,
    KANDEV_DATABASE_PATH: path.join(backend.tmpDir, "card-file-picker-browser.db"),
  });

  const desktopContext = await browser.newContext({
    viewport: { width: 1440, height: 900 },
  });
  await desktopContext.addInitScript(() => {
    localStorage.setItem("kandev.onboarding.completed", "true");
    localStorage.setItem("theme", "light");
  });
  await setupSoloAdmin(desktopContext, backend, ADMIN);
  const workspace = await createSoloWorkspace(desktopContext, backend, "Card file picker browser");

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

  await applyDraft(desktopPage, backend, card, CARD_TITLE, IMPORTER_SOURCE);

  const desktopCard = cardPanel(desktopPage, CARD_TITLE);
  await expect(desktopCard.getByText("No file imported")).toBeVisible();

  await setTheme(desktopPage, "light");
  await desktopPage.screenshot({
    path: path.join(outDir, "home-empty-1440-light.png"),
    fullPage: true,
    animations: "disabled",
  });

  const fileInput = desktopCard.getByTestId("recipe-file-picker-input");
  await fileInput.setInputFiles({
    name: "bad.html",
    mimeType: "text/html",
    buffer: Buffer.from("<script>alert(1)</script>"),
  });
  await expect(desktopCard.getByRole("alert")).toContainText("CSV, JSON, TXT, or MD");
  await desktopPage.screenshot({
    path: path.join(outDir, "home-error-1440-light.png"),
    fullPage: true,
    animations: "disabled",
  });

  await fileInput.setInputFiles({
    name: "expenses.csv",
    mimeType: "text/csv",
    buffer: Buffer.from("date,category,amount\n2027-01-01,Food,24.50\n2027-01-02,Transit,6.00\n"),
  });
  await expect(desktopCard.getByText("expenses.csv")).toBeVisible();
  await expect(desktopCard.getByText("2 rows")).toBeVisible();
  await expect(desktopCard.getByRole("alert")).toHaveCount(0);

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
  await expect(phoneCard.getByText("expenses.csv")).toBeVisible();
  const importButton = phoneCard.getByRole("button", { name: "Import CSV" });
  const box = await importButton.boundingBox();
  expect(box?.height ?? 0).toBeGreaterThanOrEqual(44);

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
