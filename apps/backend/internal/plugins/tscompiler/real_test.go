package tscompiler

import (
	"context"
	"os"
	"testing"
	"time"
)

// TestRealCompiler downloads the pinned release from the npm registry. It is
// opt-in so the normal test run never touches the network:
// KANDEV_TSC_REAL=1 go test -run TestRealCompiler -v ./internal/plugins/tscompiler
func TestRealCompiler(t *testing.T) {
	if os.Getenv("KANDEV_TSC_REAL") != "1" {
		t.Skip("set KANDEV_TSC_REAL=1 to download the real compiler")
	}
	m := New(Options{Dir: t.TempDir()})
	start := time.Now()
	binary, err := m.Ensure(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	info, err := os.Stat(binary)
	if err != nil {
		t.Fatal(err)
	}
	t.Logf("download and install %s, binary %d bytes", time.Since(start), info.Size())

	for name, source := range map[string]string{
		"valid":     "const tone: \"ok\" | \"bad\" = \"ok\"; export default function V() { return tone; }",
		"type":      "const tone: \"ok\" = \"oops\"; export default function V() { return tone; }",
		"syntax":    "export default function V() { return (; }",
		"reference": "/// <reference path=\"/etc/hostname\" />\nexport default function V() { return 1; }",
		"import":    "import x from \"/etc/hostname\";\nexport default function V() { return x; }",
		"no dom":    "export default function V() { return window.location; }",
	} {
		start = time.Now()
		result, err := m.Compile(context.Background(), map[string][]byte{"view.tsx": []byte(source)})
		if err != nil {
			t.Fatal(name, err)
		}
		t.Logf("%s: %s ok=%v log=%q out=%q", name, time.Since(start), result.OK, result.Log, result.Output["view.js"])
	}
}
