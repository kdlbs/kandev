package plugins

import (
	"context"
	"testing"

	"github.com/stretchr/testify/require"
)

func TestCardRecipeDTSDeclaresCopyButton(t *testing.T) {
	dts := string(cardRecipeDTS)
	require.Contains(t, dts, "declare function CopyButton(")
	require.Contains(t, dts, "text: string;")
	require.Contains(t, dts, "copiedLabel?: string;")
}

func TestCopyButtonNameIsReserved(t *testing.T) {
	require.True(t, reservedViewNames["CopyButton"])
	require.False(t, validViewFunctionName("CopyButton"))
}

func TestCopyButtonModuleBindsHostUIAndActionRow(t *testing.T) {
	source := []byte(`export default function StandupCard() {
  return (
    <Card>
      <CardContent>
        <Row>
          <CopyButton label="Copy standup" text="Yesterday: shipped tests" copiedLabel="Copied" />
          <Button variant="outline" onClick={() => {}}>Refresh</Button>
        </Row>
      </CardContent>
    </Card>
  );
}
`)
	result, err := NewRecipeChecker(viewCompiler(validEmittedView)).Check(
		context.Background(), "kandev-plugin-copy-button", draftRecipeTasks, source,
	)
	require.NoError(t, err)
	require.True(t, result.OK, "diagnostics: %+v", result.Diagnostics)
	require.Contains(t, string(result.Module), "Markdown, FilePicker, Switch, ConfirmButton, CopyButton } = host.ui;")
	require.Contains(t, string(result.Module), "child.type === CopyButton")
}
