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
  email: "card-data-views-browser@demo.dev",
  password: "adminpass123",
  displayName: "Card Views Owner",
};

const CARD_TITLE = "Budget";
const TAB_LIST_NAME = "Sections";
const TABLE_SCROLLER = "recipe-table-scroll";

const CARD_SOURCE = `type Expense = {
  id: string;
  date: string;
  item: string;
  category: string;
  note: string;
  amount: number;
};

export default function BudgetCard() {
  const [tab, setTab] = useState("overview");
  const [expenses, setExpenses, saved] = useSaved<Expense[]>("budget.expenses", [
    {
      id: "e1",
      date: "2027-01-02",
      item: "Groceries",
      category: "Food",
      note: "Weekly shop",
      amount: 84.2,
    },
    {
      id: "e2",
      date: "2027-01-03",
      item: "Bus pass",
      category: "Travel",
      note: "Monthly pass",
      amount: 45,
    },
    {
      id: "e3",
      date: "2027-01-05",
      item: "Electricity bill",
      category: "Home",
      note: "January bill",
      amount: 96.4,
    },
  ]);
  const [item, setItem] = useState("");
  const [amount, setAmount] = useState("0");
  const [category, setCategory] = useState("Food");
  const total = expenses.reduce((sum, expense) => sum + expense.amount, 0);
  const byCategory = ["Food", "Travel", "Home"].map((name) => ({
    name,
    spent: expenses
      .filter((expense) => expense.category === name)
      .reduce((sum, expense) => sum + expense.amount, 0),
  }));
  function addExpense() {
    const value = Number(amount);
    if (!item.trim() || !Number.isFinite(value) || value <= 0) return;
    setExpenses((previous) => [
      ...previous,
      {
        id: "e" + Date.now(),
        date: "Today",
        item: item.trim(),
        category,
        note: "Added from card",
        amount: value,
      },
    ]);
    setItem("");
    setAmount("0");
    setTab("expenses");
  }
  return (
    <Card>
      <CardHeader>
        <CardTitle>Budget</CardTitle>
      </CardHeader>
      <CardContent>
        <Stack>
          <Tabs
            value={tab}
            onValueChange={setTab}
            items={[
              {
                value: "overview",
                label: "Overview",
                content: (
                  <Stack>
                    <Row>
                      <span>Total spent</span>
                      <Badge>{total.toFixed(2)}</Badge>
                    </Row>
                    <Table
                      columns={[
                        { key: "category", label: "Category" },
                        { key: "spent", label: "Spent", align: "right" },
                      ]}
                      rows={byCategory.map((entry) => ({
                        category: entry.name,
                        spent: entry.spent.toFixed(2),
                      }))}
                      emptyText="No spending yet"
                    />
                    <Table
                      columns={[{ key: "item", label: "Pending" }]}
                      rows={[]}
                      emptyText="No pending items"
                    />
                  </Stack>
                ),
              },
              {
                value: "expenses",
                label: "Expenses",
                content: (
                  <Table
                    columns={[
                      { key: "date", label: "Date" },
                      { key: "item", label: "Item" },
                      { key: "category", label: "Category" },
                      { key: "note", label: "Note" },
                      { key: "amount", label: "Amount", align: "right" },
                      { key: "actions", label: "Actions" },
                    ]}
                    rows={expenses.map((expense) => ({
                      date: expense.date,
                      item: expense.item,
                      category: expense.category,
                      note: expense.note,
                      amount: expense.amount.toFixed(2),
                      actions: (
                        <Button
                          variant="outline"
                          onClick={() =>
                            setExpenses((previous) =>
                              previous.filter((row) => row.id !== expense.id),
                            )
                          }
                        >
                          Remove
                        </Button>
                      ),
                    }))}
                    emptyText="No expenses yet"
                  />
                ),
              },
              {
                value: "add",
                label: "Add",
                content: (
                  <Form onSubmit={addExpense}>
                    <Input label="Item" value={item} onValueChange={setItem} />
                    <Input
                      label="Amount"
                      type="number"
                      value={amount}
                      onValueChange={setAmount}
                    />
                    <Select
                      label="Category"
                      value={category}
                      onValueChange={setCategory}
                      options={[
                        { value: "Food", label: "Food" },
                        { value: "Travel", label: "Travel" },
                        { value: "Home", label: "Home" },
                      ]}
                    />
                    <Button type="submit">Add expense</Button>
                  </Form>
                ),
              },
            ]}
          />
          {saved.error ? <p role="alert">{saved.error}</p> : null}
        </Stack>
      </CardContent>
    </Card>
  );
}`;

const CARD_JS = `export default function BudgetCard() {
    const [tab, setTab] = useState("overview");
    const [expenses, setExpenses, saved] = useSaved("budget.expenses", [
        {
            id: "e1",
            date: "2027-01-02",
            item: "Groceries",
            category: "Food",
            note: "Weekly shop",
            amount: 84.2,
        },
        {
            id: "e2",
            date: "2027-01-03",
            item: "Bus pass",
            category: "Travel",
            note: "Monthly pass",
            amount: 45,
        },
        {
            id: "e3",
            date: "2027-01-05",
            item: "Electricity bill",
            category: "Home",
            note: "January bill",
            amount: 96.4,
        },
    ]);
    const [item, setItem] = useState("");
    const [amount, setAmount] = useState("0");
    const [category, setCategory] = useState("Food");
    const total = expenses.reduce((sum, expense) => sum + expense.amount, 0);
    const byCategory = ["Food", "Travel", "Home"].map((name) => ({
        name,
        spent: expenses
            .filter((expense) => expense.category === name)
            .reduce((sum, expense) => sum + expense.amount, 0),
    }));
    function addExpense() {
        const value = Number(amount);
        if (!item.trim() || !Number.isFinite(value) || value <= 0)
            return;
        setExpenses((previous) => [
            ...previous,
            {
                id: "e" + Date.now(),
                date: "Today",
                item: item.trim(),
                category,
                note: "Added from card",
                amount: value,
            },
        ]);
        setItem("");
        setAmount("0");
        setTab("expenses");
    }
    return (React.createElement(Card, null,
        React.createElement(CardHeader, null,
            React.createElement(CardTitle, null, "Budget")),
        React.createElement(CardContent, null,
            React.createElement(Stack, null,
                React.createElement(Tabs, { value: tab, onValueChange: setTab, items: [
                        {
                            value: "overview",
                            label: "Overview",
                            content: (React.createElement(Stack, null,
                                React.createElement(Row, null,
                                    React.createElement("span", null, "Total spent"),
                                    React.createElement(Badge, null, total.toFixed(2))),
                                React.createElement(Table, { columns: [
                                        { key: "category", label: "Category" },
                                        { key: "spent", label: "Spent", align: "right" },
                                    ], rows: byCategory.map((entry) => ({
                                        category: entry.name,
                                        spent: entry.spent.toFixed(2),
                                    })), emptyText: "No spending yet" }),
                                React.createElement(Table, { columns: [{ key: "item", label: "Pending" }], rows: [], emptyText: "No pending items" }))),
                        },
                        {
                            value: "expenses",
                            label: "Expenses",
                            content: (React.createElement(Table, { columns: [
                                    { key: "date", label: "Date" },
                                    { key: "item", label: "Item" },
                                    { key: "category", label: "Category" },
                                    { key: "note", label: "Note" },
                                    { key: "amount", label: "Amount", align: "right" },
                                    { key: "actions", label: "Actions" },
                                ], rows: expenses.map((expense) => ({
                                    date: expense.date,
                                    item: expense.item,
                                    category: expense.category,
                                    note: expense.note,
                                    amount: expense.amount.toFixed(2),
                                    actions: (React.createElement(Button, { variant: "outline", onClick: () => setExpenses((previous) => previous.filter((row) => row.id !== expense.id)) }, "Remove")),
                                })), emptyText: "No expenses yet" })),
                        },
                        {
                            value: "add",
                            label: "Add",
                            content: (React.createElement(Form, { onSubmit: addExpense },
                                React.createElement(Input, { label: "Item", value: item, onValueChange: setItem }),
                                React.createElement(Input, { label: "Amount", type: "number", value: amount, onValueChange: setAmount }),
                                React.createElement(Select, { label: "Category", value: category, onValueChange: setCategory, options: [
                                        { value: "Food", label: "Food" },
                                        { value: "Travel", label: "Travel" },
                                        { value: "Home", label: "Home" },
                                    ] }),
                                React.createElement(Button, { type: "submit" }, "Add expense"))),
                        },
                    ] }),
                saved.error ? React.createElement("p", { role: "alert" }, saved.error) : null))));
}`;

function installBudgetFakeCompiler(backend: BackendContext): void {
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
      "  *budget.expenses*)",
      "    cat > out/view.js <<'__CARD_VIEWS_JS__'",
      CARD_JS.trimEnd(),
      "__CARD_VIEWS_JS__",
      "    exit 0",
      "    ;;",
      "esac",
      "cat > out/view.js <<'__CARD_VIEWS_FALLBACK__'",
      CARD_JS.trimEnd(),
      "__CARD_VIEWS_FALLBACK__",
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

async function pageOverflow(page: Page): Promise<{ scrollWidth: number; innerWidth: number }> {
  return page.evaluate(() => ({
    scrollWidth: document.documentElement.scrollWidth,
    innerWidth: window.innerWidth,
  }));
}

async function scrollMetrics(
  locator: Locator,
): Promise<{ scrollWidth: number; clientWidth: number }> {
  return locator.evaluate((element) => ({
    scrollWidth: element.scrollWidth,
    clientWidth: element.clientWidth,
  }));
}

test("table and tabs card works on desktop and phone", async ({
  browser,
  backend,
}: {
  browser: Browser;
  backend: BackendContext;
}, testInfo) => {
  test.setTimeout(180_000);
  const outDir = process.env.CARD_DATA_VIEWS_SCREENSHOT_DIR || testInfo.outputPath("screenshots");
  fs.mkdirSync(outDir, { recursive: true });

  await backend.restart({
    KANDEV_FEATURES_AUTH: "true",
    ...WORKBENCH_ENV,
    KANDEV_DATABASE_PATH: path.join(backend.tmpDir, "card-data-views-browser.db"),
  });

  const desktopContext = await browser.newContext({ viewport: { width: 1440, height: 900 } });
  await desktopContext.addInitScript(() => {
    localStorage.setItem("kandev.onboarding.completed", "true");
    localStorage.setItem("theme", "light");
  });
  await setupSoloAdmin(desktopContext, backend, ADMIN);
  const workspace = await createSoloWorkspace(desktopContext, backend, "Card views browser");

  const card = await createSoloChat(
    desktopContext,
    backend,
    workspace.workspaceId,
    workspace.profileId,
    { recipe: "notes", title: CARD_TITLE },
  );

  const desktopPage = await openSoloHome(desktopContext, backend, workspace.workspaceId);
  desktopPage.setDefaultTimeout(10_000);
  installBudgetFakeCompiler(backend);
  await applyDraft(desktopPage, backend, card, CARD_TITLE, CARD_SOURCE);

  const panel = cardPanel(desktopPage, CARD_TITLE);
  const desktopTabs = panel.getByRole("tablist", { name: TAB_LIST_NAME });
  await expect(desktopTabs).toBeVisible();
  await expect(panel.getByRole("tab", { name: "Overview" })).toHaveAttribute(
    "aria-selected",
    "true",
  );
  await expect(panel.getByText("Total spent")).toBeVisible();
  await expect(panel.getByText("225.60")).toBeVisible();
  await expect(panel.getByRole("columnheader", { name: "Spent" }).first()).toBeVisible();
  await expect(panel.getByRole("cell", { name: "84.20" })).toBeVisible();
  await expect(panel.getByText("No pending items")).toBeVisible();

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
  await setTheme(desktopPage, "light");

  await panel.getByRole("tab", { name: "Expenses" }).click();
  await expect(panel.getByRole("tab", { name: "Expenses" })).toHaveAttribute(
    "aria-selected",
    "true",
  );
  await expect(panel.getByRole("cell", { name: "Electricity bill" })).toBeVisible();
  const desktopScroller = panel.getByTestId(TABLE_SCROLLER).first();
  const desktopScroll = await scrollMetrics(desktopScroller);
  expect(desktopScroll.scrollWidth).toBeGreaterThan(desktopScroll.clientWidth);
  const desktopOverflow = await pageOverflow(desktopPage);
  expect(desktopOverflow.scrollWidth).toBeLessThanOrEqual(desktopOverflow.innerWidth);

  await desktopPage.screenshot({
    path: path.join(outDir, "home-expenses-1440-light.png"),
    fullPage: true,
    animations: "disabled",
  });
  await setTheme(desktopPage, "dark");
  await desktopPage.screenshot({
    path: path.join(outDir, "home-expenses-1440-dark.png"),
    fullPage: true,
    animations: "disabled",
  });
  await setTheme(desktopPage, "light");

  await panel.getByRole("tab", { name: "Add" }).click();
  await panel.getByLabel("Item").fill("Coffee beans");
  await panel.getByLabel("Amount").fill("12.5");
  await panel.getByRole("button", { name: "Add expense", exact: true }).click();
  await expect(panel.getByRole("tab", { name: "Expenses" })).toHaveAttribute(
    "aria-selected",
    "true",
  );
  await expect(panel.getByRole("cell", { name: "Coffee beans" })).toBeVisible();
  await panel.getByRole("tab", { name: "Overview" }).click();
  await expect(panel.getByText("238.10")).toBeVisible();
  await panel.getByRole("tab", { name: "Expenses" }).click();
  const busPassRow = panel.getByRole("row").filter({ hasText: "Bus pass" });
  await busPassRow.getByRole("button", { name: "Remove", exact: true }).click();
  await expect(panel.getByRole("cell", { name: "Bus pass" })).toHaveCount(0);
  await expect(panel.getByRole("cell", { name: "Coffee beans" })).toBeVisible();

  await panel.getByRole("tab", { name: "Overview" }).click();
  await panel.getByRole("tab", { name: "Add" }).click();
  await desktopPage.screenshot({
    path: path.join(outDir, "home-add-1440-light.png"),
    fullPage: true,
    animations: "disabled",
  });
  await panel.getByRole("tab", { name: "Overview" }).click();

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

  const cardRow = phonePage.getByRole("button", { name: CARD_TITLE });
  await expect(cardRow).toBeVisible();
  await cardRow.click();

  const phonePanel = cardPanel(phonePage, CARD_TITLE);
  const phoneTabs = phonePanel.getByRole("tablist", { name: TAB_LIST_NAME });
  await expect(phoneTabs).toBeVisible();
  await expect(phonePanel.getByText("Total spent")).toBeVisible();
  await expect(phonePanel.getByText("193.10")).toBeVisible();
  await expect(phonePanel.getByRole("cell", { name: "96.70" })).toBeVisible();

  const tabListBox = await phoneTabs.boundingBox();
  expect(tabListBox?.height).toBe(44);
  for (const name of ["Overview", "Expenses", "Add"]) {
    const tabBox = await phonePanel.getByRole("tab", { name }).boundingBox();
    expect(tabBox?.height, `tab ${name} height`).toBe(44);
  }

  const phoneOverflowHome = await pageOverflow(phonePage);
  expect(phoneOverflowHome.scrollWidth).toBeLessThanOrEqual(phoneOverflowHome.innerWidth);
  const phonePanelBox = await phonePanel.boundingBox();
  expect(phonePanelBox).toBeTruthy();
  expect(phonePanelBox!.x).toBeGreaterThanOrEqual(0);
  expect(phonePanelBox!.x + phonePanelBox!.width).toBeLessThanOrEqual(390);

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

  await phonePanel.getByRole("tab", { name: "Expenses" }).click();
  await expect(phonePanel.getByRole("cell", { name: "Electricity bill" })).toBeVisible();
  const phoneScroller = phonePanel.getByTestId(TABLE_SCROLLER).first();
  const phoneScroll = await scrollMetrics(phoneScroller);
  expect(phoneScroll.scrollWidth).toBeGreaterThan(phoneScroll.clientWidth);
  const scrolledLeft = await phoneScroller.evaluate((element) => {
    element.scrollLeft = 60;
    return element.scrollLeft;
  });
  expect(scrolledLeft).toBeGreaterThan(0);
  const phoneOverflowExpenses = await pageOverflow(phonePage);
  expect(phoneOverflowExpenses.scrollWidth).toBeLessThanOrEqual(phoneOverflowExpenses.innerWidth);
  await phoneScroller.evaluate((element) => {
    element.scrollLeft = 0;
  });

  await phonePage.screenshot({
    path: path.join(outDir, "phone-expenses-390-light.png"),
    fullPage: true,
    animations: "disabled",
  });
  await setTheme(phonePage, "dark");
  await phonePage.screenshot({
    path: path.join(outDir, "phone-expenses-390-dark.png"),
    fullPage: true,
    animations: "disabled",
  });
  await setTheme(phonePage, "light");

  await phonePanel.getByRole("tab", { name: "Add" }).click();
  await expect(phonePanel.getByLabel("Item")).toBeVisible();
  await phonePage.screenshot({
    path: path.join(outDir, "phone-add-390-light.png"),
    fullPage: true,
    animations: "disabled",
  });

  await phoneContext.close();
  await desktopContext.close();
});
