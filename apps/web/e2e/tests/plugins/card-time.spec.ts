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
  email: "card-time-browser@demo.dev",
  password: "adminpass123",
  displayName: "Card Time Owner",
};

const TIMER_TITLE = "Focus timer";
const DATE_TITLE = "Launch date";

const TIMER_SOURCE = `export default function FocusTimer() {
  const [running, setRunning] = useState(false);
  const [secondsLeft, setSecondsLeft] = useState(3);
  const [sessions, setSessions, saved] = useSaved<number>("focus.sessions", 0);
  const now = useNow(1000);
  useInterval(
    () => {
      setSecondsLeft((previous) => {
        if (previous <= 1) {
          setRunning(false);
          setSessions((count) => count + 1);
          return 3;
        }
        return previous - 1;
      });
    },
    running ? 1000 : null,
  );
  const mins = Math.floor(secondsLeft / 60);
  const secs = String(secondsLeft % 60).padStart(2, "0");
  const clock = new Date(now).toISOString().slice(11, 19);
  return (
    <Card>
      <CardHeader>
        <CardTitle>Focus timer</CardTitle>
      </CardHeader>
      <CardContent>
        <Stack>
          <Row>
            <Badge>{mins}:{secs}</Badge>
            <Badge variant="outline">{sessions} done</Badge>
          </Row>
          <p>Clock: {clock} UTC</p>
          {saved.error ? <p role="alert">{saved.error}</p> : null}
          <Row>
            <Button onClick={() => setRunning((on) => !on)}>{running ? "Pause" : "Start"}</Button>
            <Button
              variant="outline"
              onClick={() => {
                setRunning(false);
                setSecondsLeft(3);
              }}
            >
              Reset
            </Button>
          </Row>
        </Stack>
      </CardContent>
    </Card>
  );
}
`;

const DATE_SOURCE = `export default function LaunchDate() {
  const [date, setDate, saved] = useSaved<string>("launch.date", "2027-03-15");
  const [submitted, setSubmitted] = useState("2027-03-15");
  return (
    <Card>
      <CardHeader>
        <CardTitle>Launch date</CardTitle>
      </CardHeader>
      <CardContent>
        <Stack>
          <Form onSubmit={() => setSubmitted(date)}>
            <Input label="Target date" type="date" value={date} onValueChange={setDate} />
            <Button type="submit">Save date</Button>
          </Form>
          <p>Saved: {submitted}</p>
          {saved.error ? <p role="alert">{saved.error}</p> : null}
        </Stack>
      </CardContent>
    </Card>
  );
}
`;

const TIMER_JS = `export default function FocusTimer() {
  const [running, setRunning] = useState(false);
  const [secondsLeft, setSecondsLeft] = useState(3);
  const [sessions, setSessions, saved] = useSaved("focus.sessions", 0);
  const now = useNow(1000);
  useInterval(
    () => {
      setSecondsLeft((previous) => {
        if (previous <= 1) {
          setRunning(false);
          setSessions((count) => count + 1);
          return 3;
        }
        return previous - 1;
      });
    },
    running ? 1000 : null,
  );
  const mins = Math.floor(secondsLeft / 60);
  const secs = String(secondsLeft % 60).padStart(2, "0");
  const clock = new Date(now).toISOString().slice(11, 19);
  return React.createElement(
    Card,
    null,
    React.createElement(
      CardHeader,
      null,
      React.createElement(CardTitle, null, "Focus timer"),
    ),
    React.createElement(
      CardContent,
      null,
      React.createElement(
        Stack,
        null,
        React.createElement(
          Row,
          null,
          React.createElement(Badge, null, mins, ":", secs),
          React.createElement(Badge, { variant: "outline" }, sessions, " done"),
        ),
        React.createElement("p", null, "Clock: ", clock, " UTC"),
        saved.error ? React.createElement("p", { role: "alert" }, saved.error) : null,
        React.createElement(
          Row,
          null,
          React.createElement(
            Button,
            { onClick: () => setRunning((on) => !on) },
            running ? "Pause" : "Start",
          ),
          React.createElement(
            Button,
            {
              variant: "outline",
              onClick: () => {
                setRunning(false);
                setSecondsLeft(3);
              },
            },
            "Reset",
          ),
        ),
      ),
    ),
  );
}
`;

const DATE_JS = `export default function LaunchDate() {
  const [date, setDate, saved] = useSaved("launch.date", "2027-03-15");
  const [submitted, setSubmitted] = useState("2027-03-15");
  return React.createElement(
    Card,
    null,
    React.createElement(
      CardHeader,
      null,
      React.createElement(CardTitle, null, "Launch date"),
    ),
    React.createElement(
      CardContent,
      null,
      React.createElement(
        Stack,
        null,
        React.createElement(
          Form,
          { onSubmit: () => setSubmitted(date) },
          React.createElement(Input, {
            label: "Target date",
            type: "date",
            value: date,
            onValueChange: setDate,
          }),
          React.createElement(Button, { type: "submit" }, "Save date"),
        ),
        React.createElement("p", null, "Saved: ", submitted),
        saved.error ? React.createElement("p", { role: "alert" }, saved.error) : null,
      ),
    ),
  );
}
`;

function installCardTimeFakeCompiler(backend: BackendContext): void {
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
      "  *focus.sessions*)",
      "    cat > out/view.js <<'__CARD_TIME_TIMER__'",
      TIMER_JS.trimEnd(),
      "__CARD_TIME_TIMER__",
      "    exit 0",
      "    ;;",
      "  *launch.date*)",
      "    cat > out/view.js <<'__CARD_TIME_DATE__'",
      DATE_JS.trimEnd(),
      "__CARD_TIME_DATE__",
      "    exit 0",
      "    ;;",
      "esac",
      "cat > out/view.js <<'__CARD_TIME_FALLBACK__'",
      TIMER_JS.trimEnd(),
      "__CARD_TIME_FALLBACK__",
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

test("focus timer and date input work on desktop and phone", async ({
  browser,
  backend,
}: {
  browser: Browser;
  backend: BackendContext;
}) => {
  test.setTimeout(180_000);
  const outDir =
    process.env.CARD_TIME_SCREENSHOT_DIR ||
    "/root/.cache/kdev-control/runs/workbench/card-time-6215/screenshots";
  fs.mkdirSync(outDir, { recursive: true });

  await backend.restart({
    KANDEV_FEATURES_AUTH: "true",
    ...WORKBENCH_ENV,
    KANDEV_DATABASE_PATH: path.join(backend.tmpDir, "card-time-browser.db"),
  });

  const desktopContext = await browser.newContext({ viewport: { width: 1440, height: 900 } });
  await desktopContext.addInitScript(() => {
    localStorage.setItem("kandev.onboarding.completed", "true");
    localStorage.setItem("theme", "light");
  });
  await setupSoloAdmin(desktopContext, backend, ADMIN);
  const workspace = await createSoloWorkspace(desktopContext, backend, "Card time browser");

  const timer = await createSoloChat(
    desktopContext,
    backend,
    workspace.workspaceId,
    workspace.profileId,
    { recipe: "notes", title: TIMER_TITLE },
  );
  const dateCard = await createSoloChat(
    desktopContext,
    backend,
    workspace.workspaceId,
    workspace.profileId,
    { recipe: "notes", title: DATE_TITLE },
  );

  const desktopPage = await openSoloHome(desktopContext, backend, workspace.workspaceId);
  desktopPage.setDefaultTimeout(10_000);
  installCardTimeFakeCompiler(backend);

  await applyDraft(desktopPage, backend, timer, TIMER_TITLE, TIMER_SOURCE);
  await applyDraft(desktopPage, backend, dateCard, DATE_TITLE, DATE_SOURCE);

  const desktopTimer = cardPanel(desktopPage, TIMER_TITLE);
  const desktopDate = cardPanel(desktopPage, DATE_TITLE);

  await expect(desktopTimer.getByText("0:03")).toBeVisible();
  await expect(desktopTimer.getByText("0 done")).toBeVisible();

  await desktopTimer.getByRole("button", { name: "Start", exact: true }).click();
  await expect(desktopTimer.getByText("0:02")).toBeVisible({ timeout: 3_000 });
  await expect(desktopTimer.getByText("1 done")).toBeVisible({ timeout: 5_000 });

  const dateInput = desktopDate.getByLabel("Target date");
  await expect(dateInput).toHaveAttribute("type", "date");
  await dateInput.fill("2027-04-20");
  await desktopDate.getByRole("button", { name: "Save date", exact: true }).click();
  await expect(desktopDate.getByText("Saved: 2027-04-20")).toBeVisible();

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

  const timerRow = phonePage.getByRole("button", { name: TIMER_TITLE });
  const dateRow = phonePage.getByRole("button", { name: DATE_TITLE });
  await expect(timerRow).toBeVisible();
  await expect(dateRow).toBeVisible();

  await timerRow.click();
  const phoneTimer = cardPanel(phonePage, TIMER_TITLE);
  await expect(phoneTimer.getByText("0:03")).toBeVisible();
  await setTheme(phonePage, "light");
  await phonePage.screenshot({
    path: path.join(outDir, "phone-timer-390-light.png"),
    fullPage: true,
    animations: "disabled",
  });
  await setTheme(phonePage, "dark");
  await phonePage.screenshot({
    path: path.join(outDir, "phone-timer-390-dark.png"),
    fullPage: true,
    animations: "disabled",
  });

  await setTheme(phonePage, "light");
  await phonePage
    .getByRole("button", { name: /back|close/i })
    .first()
    .click()
    .catch(async () => {
      await phonePage.keyboard.press("Escape");
    });
  await expect(dateRow).toBeVisible();
  await dateRow.click();
  const phoneDate = cardPanel(phonePage, DATE_TITLE);
  await expect(phoneDate.getByLabel("Target date")).toBeVisible();
  await phonePage.screenshot({
    path: path.join(outDir, "phone-date-390-light.png"),
    fullPage: true,
    animations: "disabled",
  });
  await setTheme(phonePage, "dark");
  await phonePage.screenshot({
    path: path.join(outDir, "phone-date-390-dark.png"),
    fullPage: true,
    animations: "disabled",
  });

  await phoneContext.close();
  await desktopContext.close();
});
