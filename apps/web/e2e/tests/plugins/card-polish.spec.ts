import fs from "node:fs";
import path from "node:path";
import { expect, type Browser, type Page } from "@playwright/test";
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
  email: "card-polish-browser@demo.dev",
  password: "adminpass123",
  displayName: "Card Polish Owner",
};

const TITLE = "Meal planner";

const MEAL_SOURCE = `export default function MealPlanner() {
  const [date, setDate] = useSaved<string>("meal.date", "2027-04-20");
  const [prep, setPrep] = useState("");
  return (
    <Card>
      <CardHeader>
        <CardTitle>Meal planner</CardTitle>
      </CardHeader>
      <CardContent>
        <Stack>
          <Form onSubmit={() => {}}>
            <Input label="Target date" type="date" value={date} onValueChange={setDate} />
            <Button type="submit">Save date</Button>
          </Form>
          <ListItem>
            <Row>
              <Input label="Prep time" placeholder="e.g. 30 min" value={prep} onValueChange={setPrep} />
              <Button>Save</Button>
            </Row>
          </ListItem>
          <ListItem>
            <Row>
              <p>Quick stir fry with tofu</p>
              <Badge>Dinner</Badge>
              <Button>Edit</Button>
            </Row>
          </ListItem>
          <Row>
            <Badge variant="outline">Waiting for approval</Badge>
            <Button variant="outline">Details</Button>
          </Row>
          <Progress label="3 of 5 meals planned" value={3} max={5} />
          <EmptyState title="No meals yet" description="Add your first meal for the week." />
        </Stack>
      </CardContent>
    </Card>
  );
}
`;

const MEAL_JS = `export default function MealPlanner() {
  const [date, setDate] = useSaved("meal.date", "2027-04-20");
  const [prep, setPrep] = useState("");
  return React.createElement(
    Card,
    null,
    React.createElement(
      CardHeader,
      null,
      React.createElement(CardTitle, null, "Meal planner"),
    ),
    React.createElement(
      CardContent,
      null,
      React.createElement(
        Stack,
        null,
        React.createElement(
          Form,
          { onSubmit: () => {} },
          React.createElement(Input, {
            label: "Target date",
            type: "date",
            value: date,
            onValueChange: setDate,
          }),
          React.createElement(Button, { type: "submit" }, "Save date"),
        ),
        React.createElement(
          ListItem,
          null,
          React.createElement(
            Row,
            null,
            React.createElement(Input, {
              label: "Prep time",
              placeholder: "e.g. 30 min",
              value: prep,
              onValueChange: setPrep,
            }),
            React.createElement(Button, null, "Save"),
          ),
        ),
        React.createElement(
          ListItem,
          null,
          React.createElement(
            Row,
            null,
            React.createElement("p", null, "Quick stir fry with tofu"),
            React.createElement(Badge, null, "Dinner"),
            React.createElement(Button, null, "Edit"),
          ),
        ),
        React.createElement(
          Row,
          null,
          React.createElement(Badge, { variant: "outline" }, "Waiting for approval"),
          React.createElement(Button, { variant: "outline" }, "Details"),
        ),
        React.createElement(Progress, { label: "3 of 5 meals planned", value: 3, max: 5 }),
        React.createElement(EmptyState, {
          title: "No meals yet",
          description: "Add your first meal for the week.",
        }),
      ),
    ),
  );
}
`;

function installPolishFakeCompiler(backend: BackendContext): void {
  const root = path.join(backend.tmpDir, ".kandev", "plugins", ".compiler");
  for (const entry of fs.readdirSync(root)) {
    const binary = path.join(root, entry, "lib", process.platform === "win32" ? "tsc.exe" : "tsc");
    if (!fs.existsSync(binary)) continue;
    const script = [
      "#!/bin/sh",
      "/bin/mkdir -p out",
      "cat > out/view.js <<'__CARD_POLISH__'",
      MEAL_JS.trimEnd(),
      "__CARD_POLISH__",
      "exit 0",
      "",
    ].join("\n");
    fs.writeFileSync(binary, script, { mode: 0o700 });
    fs.chmodSync(binary, 0o700);
  }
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

test("card controls stay readable and wrap cleanly at 300px in light and dark mode", async ({
  browser,
  backend,
}: {
  browser: Browser;
  backend: BackendContext;
}, testInfo) => {
  test.setTimeout(180_000);
  const outDir = process.env.CARD_POLISH_SCREENSHOT_DIR || testInfo.outputPath("screenshots");
  const prefix = process.env.CARD_POLISH_PREFIX || "card";
  fs.mkdirSync(outDir, { recursive: true });

  await backend.restart({
    KANDEV_FEATURES_AUTH: "true",
    ...WORKBENCH_ENV,
    KANDEV_DATABASE_PATH: path.join(backend.tmpDir, "card-polish-browser.db"),
  });

  const desktopContext = await browser.newContext({ viewport: { width: 1440, height: 900 } });
  await desktopContext.addInitScript(() => {
    localStorage.setItem("kandev.onboarding.completed", "true");
    localStorage.setItem("theme", "light");
  });
  await setupSoloAdmin(desktopContext, backend, ADMIN);
  const workspace = await createSoloWorkspace(desktopContext, backend, "Card polish browser");
  const mealChat = await createSoloChat(
    desktopContext,
    backend,
    workspace.workspaceId,
    workspace.profileId,
    { recipe: "notes", title: TITLE },
  );

  const page = await openSoloHome(desktopContext, backend, workspace.workspaceId);
  page.setDefaultTimeout(10_000);
  installPolishFakeCompiler(backend);
  await applyDraft(page, backend, mealChat, TITLE, MEAL_SOURCE);

  const panel = page.getByTestId("chat-card-panel").filter({ hasText: TITLE }).first();
  await expect(panel.getByLabel("Prep time")).toBeVisible();
  await expect(panel.getByLabel("Target date")).toBeVisible();

  await page.evaluate(() => {
    const el = document.querySelector('[data-testid="chat-card-panel"]') as HTMLElement | null;
    if (el) {
      el.style.width = "300px";
      el.style.maxWidth = "300px";
    }
  });

  await setTheme(page, "light");
  await panel.screenshot({
    path: path.join(outDir, `${prefix}-300-light.png`),
    animations: "disabled",
  });
  await setTheme(page, "dark");
  await panel.screenshot({
    path: path.join(outDir, `${prefix}-300-dark.png`),
    animations: "disabled",
  });

  const metrics = await panel.evaluate((el) => {
    const prepInput = Array.from(el.querySelectorAll("input")).find(
      (input) => input.placeholder === "e.g. 30 min",
    );
    const dateInput = Array.from(el.querySelectorAll("input")).find(
      (input) => input.type === "date",
    );
    const overflow = el.scrollWidth > el.clientWidth + 1;
    return {
      cardWidth: el.getBoundingClientRect().width,
      cardScrollWidth: el.scrollWidth,
      overflow,
      prepInputWidth: prepInput?.getBoundingClientRect().width ?? 0,
      dateInputWidth: dateInput?.getBoundingClientRect().width ?? 0,
      dateColorScheme: dateInput ? getComputedStyle(dateInput).colorScheme : "",
    };
  });
  fs.writeFileSync(path.join(outDir, `${prefix}-metrics.json`), JSON.stringify(metrics, null, 2));
  if (process.env.CARD_POLISH_ASSERT === "1") {
    expect(metrics.overflow).toBe(false);
    expect(metrics.dateColorScheme).toBe("dark");
    expect(metrics.prepInputWidth).toBeGreaterThanOrEqual(144);
  }

  await desktopContext.close();
});
