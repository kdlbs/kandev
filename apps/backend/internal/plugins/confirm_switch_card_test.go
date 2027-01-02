package plugins

import (
	"context"
	"testing"

	"github.com/stretchr/testify/require"
)

func TestCardRecipeDTSDeclaresSwitchAndConfirmButton(t *testing.T) {
	dts := string(cardRecipeDTS)
	require.Contains(t, dts, "declare function Switch(")
	require.Contains(t, dts, "onCheckedChange: (checked: boolean) => void;")
	require.Contains(t, dts, "declare function ConfirmButton(")
	require.Contains(t, dts, "title: string;")
	require.Contains(t, dts, "confirmLabel?: string;")
	require.Contains(t, dts, "onConfirm: () => void;")
}

func TestSwitchAndConfirmButtonNamesAreReserved(t *testing.T) {
	require.True(t, reservedViewNames["Switch"])
	require.True(t, reservedViewNames["ConfirmButton"])
	require.False(t, validViewFunctionName("Switch"))
	require.False(t, validViewFunctionName("ConfirmButton"))
}

func TestSwitchAndConfirmButtonModuleBindsHostUI(t *testing.T) {
	source := []byte(`export default function SettingsCard() {
  const [enabled, setEnabled] = useState(true);
  return (
    <Card>
      <CardContent>
        <Switch label="Auto archive" checked={enabled} onCheckedChange={setEnabled} />
        <Row>
          <ConfirmButton
            label="Reset"
            title="Reset all data?"
            description="This cannot be undone."
            confirmLabel="Reset now"
            onConfirm={() => {}}
          />
        </Row>
      </CardContent>
    </Card>
  );
}
`)
	result, err := NewRecipeChecker(viewCompiler(validEmittedView)).Check(
		context.Background(), "kandev-plugin-confirm-switch", draftRecipeTasks, source,
	)
	require.NoError(t, err)
	require.True(t, result.OK, "diagnostics: %+v", result.Diagnostics)
	require.Contains(t, string(result.Module), "Markdown, FilePicker, Switch, ConfirmButton, CopyButton } = host.ui;")
	require.Contains(t, string(result.Module), "child.type === ConfirmButton")
}
