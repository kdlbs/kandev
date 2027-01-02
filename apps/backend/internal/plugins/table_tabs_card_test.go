package plugins

import (
	"context"
	"net/http"
	"os"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/kandev/kandev/internal/plugins/tscompiler"
)

func TestCardRecipeDTSDeclaresTableAndTabs(t *testing.T) {
	dts := string(cardRecipeDTS)
	require.Contains(t, dts, "declare function Table(")
	require.Contains(t, dts, `columns: readonly { key: string; label: string; align?: "left" | "right" }[];`)
	require.Contains(t, dts, "rows: readonly Record<string, React.ReactNode>[];")
	require.Contains(t, dts, "declare function Tabs(")
	require.Contains(t, dts, "items: readonly { value: string; label: string; content: React.ReactNode }[];")
	require.Contains(t, dts, "defaultValue?: string;")
	require.Contains(t, dts, "onValueChange?: (value: string) => void;")
}

func TestTableTabsCardModuleBindsHostUI(t *testing.T) {
	source := []byte(`export default function BudgetCard() {
  return (
    <Card>
      <CardContent>
        <Tabs items={[]} />
        <Table columns={[]} rows={[]} />
      </CardContent>
    </Card>
  );
}
`)
	result, err := NewRecipeChecker(viewCompiler(validEmittedView)).Check(
		context.Background(), "kandev-plugin-table-tabs", draftRecipeTasks, source,
	)
	require.NoError(t, err)
	require.True(t, result.OK, "diagnostics: %+v", result.Diagnostics)
	require.Contains(t, string(result.Module), "EmptyState, ListItem, Chart, Table, Tabs, Markdown, FilePicker, Switch, ConfirmButton, CopyButton } = host.ui;")
}

func TestTableTabsCardPassesRealCompiler(t *testing.T) {
	if os.Getenv("KANDEV_TSC_REAL") != "1" {
		t.Skip("set KANDEV_TSC_REAL=1 to download the real compiler")
	}
	source := []byte(`
type Expense = { id: string; date: string; category: string; amount: number };

export default function BudgetCard() {
  const [tab, setTab] = useState("overview");
  const [draftCategory, setDraftCategory] = useState("Food");
  const [expenses, setExpenses, saved] = useSaved<Expense[]>("budget.expenses", [
    { id: "1", date: "2027-01-02", category: "Food", amount: 24.5 },
  ]);
  const total = expenses.reduce((sum, expense) => sum + expense.amount, 0);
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
                      <Badge>{total}</Badge>
                    </Row>
                    <Tabs
                      defaultValue="by-category"
                      items={[
                        {
                          value: "by-category",
                          label: "By category",
                          content: (
                            <Table
                              columns={[
                                { key: "category", label: "Category" },
                                { key: "amount", label: "Amount", align: "right" },
                              ]}
                              rows={[{ category: "Food", amount: total.toFixed(2) }]}
                              emptyText="No spending yet"
                            />
                          ),
                        },
                        {
                          value: "recent",
                          label: "Recent",
                          content: <EmptyState title="Nothing recent" />,
                        },
                      ]}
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
                      { key: "category", label: "Category" },
                      { key: "amount", label: "Amount", align: "right" },
                      { key: "actions", label: "Actions" },
                    ]}
                    rows={expenses.map((expense) => ({
                      date: expense.date,
                      category: expense.category,
                      amount: expense.amount.toFixed(2),
                      actions: (
                        <Button
                          variant="outline"
                          onClick={() =>
                            setExpenses((previous) =>
                              previous.filter((item) => item.id !== expense.id),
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
                  <Form onSubmit={() => setTab("expenses")}>
                    <Input label="Category" value={draftCategory} onValueChange={setDraftCategory} />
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
}
`)
	client := &http.Client{Transport: &http.Transport{DisableKeepAlives: true}}
	t.Cleanup(client.CloseIdleConnections)
	compiler := tscompiler.New(tscompiler.Options{Dir: t.TempDir(), HTTPClient: client})
	checker := NewRecipeChecker(compiler)
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
	defer cancel()

	res, err := checker.Check(ctx, "budget-table-tabs-card", draftRecipeTasks, source)
	require.NoError(t, err)
	require.True(t, res.OK, "diagnostics: %+v", res.Diagnostics)
	require.Contains(t, string(res.Module), "EmptyState, ListItem, Chart, Table, Tabs, Markdown, FilePicker, Switch, ConfirmButton, CopyButton } = host.ui;")
}
