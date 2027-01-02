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

func TestCardRecipeDTSDeclaresChart(t *testing.T) {
	dts := string(cardRecipeDTS)
	require.Contains(t, dts, "declare function Chart(")
	require.Contains(t, dts, `type: "bar" | "line"`)
	require.Contains(t, dts, `orientation?: "vertical" | "horizontal"`)
}

func TestChartCardPassesRealCompiler(t *testing.T) {
	if os.Getenv("KANDEV_TSC_REAL") != "1" {
		t.Skip("set KANDEV_TSC_REAL=1 to download the real compiler")
	}
	source := []byte(`
export default function TaskChartCard() {
  return (
    <Card>
      <CardHeader>
        <CardTitle>Tasks by step</CardTitle>
      </CardHeader>
      <CardContent>
        <TasksFrame renderWhenEmpty>
          {(view) => (
            <Stack>
              <Chart
                type="bar"
                title="Open tasks"
                valueLabel="Tasks"
                orientation="horizontal"
                emptyText="No tasks yet"
                data={view.steps.map((step) => ({
                  label: step.name,
                  value: step.tasks.length,
                }))}
              />
              <Chart
                type="line"
                title="Trend"
                data={[
                  { label: "Mon", value: 2 },
                  { label: "Tue", value: 5 },
                ]}
              />
            </Stack>
          )}
        </TasksFrame>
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

	res, err := checker.Check(ctx, "task-chart-card", draftRecipeTasks, source)
	require.NoError(t, err)
	require.True(t, res.OK, "diagnostics: %+v", res.Diagnostics)
	require.Contains(t, string(res.Module), "ListItem, Chart, Table, Tabs, Markdown, FilePicker, Switch, ConfirmButton, CopyButton } = host.ui;")
}
