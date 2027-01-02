//revive:disable:file-length-limit // Checker contract tests stay grouped with the rules they verify.
package plugins

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/kandev/kandev/internal/plugins/tscompiler"
)

const validEmittedView = `export default function MyAgent({ openChat }) {
    return React.createElement(StatusFrame, null, (status) => React.createElement(Card, null,
        React.createElement(Badge, { variant: "secondary" }, status.state),
        React.createElement(Action, { label: "Open chat", onClick: openChat })));
}
`

type fakeRecipeCompiler struct {
	mu      sync.Mutex
	calls   int
	last    map[string][]byte
	compile func(ctx context.Context, files map[string][]byte) (tscompiler.Result, error)
}

func (f *fakeRecipeCompiler) Compile(ctx context.Context, files map[string][]byte) (tscompiler.Result, error) {
	f.mu.Lock()
	f.calls++
	f.last = files
	fn := f.compile
	f.mu.Unlock()
	if fn != nil {
		return fn(ctx, files)
	}
	return okCompileResult(validEmittedView), nil
}

func (f *fakeRecipeCompiler) count() int {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.calls
}

func okCompileResult(viewJS string) tscompiler.Result {
	return tscompiler.Result{OK: true, Output: map[string][]byte{"view.js": []byte(viewJS)}}
}

func viewCompiler(viewJS string) *fakeRecipeCompiler {
	return &fakeRecipeCompiler{compile: func(context.Context, map[string][]byte) (tscompiler.Result, error) {
		return okCompileResult(viewJS), nil
	}}
}

func hasDiagnosticCode(diags []CheckDiagnostic, code string) bool {
	for _, diag := range diags {
		if diag.Code == code {
			return true
		}
	}
	return false
}

func firstDiagnostic(diags []CheckDiagnostic) CheckDiagnostic {
	if len(diags) == 0 {
		return CheckDiagnostic{}
	}
	return diags[0]
}

func TestCardModuleTemplateIsValidJS(t *testing.T) {
	for _, marker := range []string{"<<<<<<<", "=======", ">>>>>>>"} {
		if strings.Contains(cardModuleTemplate, marker) {
			t.Fatalf("cardModuleTemplate contains merge conflict marker %q", marker)
		}
	}
	views := []struct {
		name string
		js   string
	}{
		{"minimal", validEmittedView},
		{"with task hooks", `export default function FullCard({ openChat }) {
    const create = useCreateTask();
    const move = useMoveTask();
    return React.createElement(TasksFrame, null, ({ tasks }) => React.createElement(Card, null, tasks.length, create.done, move.done));
}`},
	}
	node, err := exec.LookPath("node")
	if err != nil {
		t.Skip("node not available for JS syntax check")
	}
	for _, tc := range views {
		t.Run(tc.name, func(t *testing.T) {
			module, diags := buildRecipeModule("kandev-plugin-demo", []byte(tc.js))
			if len(diags) != 0 {
				t.Fatalf("buildRecipeModule diagnostics = %+v", diags)
			}
			tmp := filepath.Join(t.TempDir(), "plugin.mjs")
			if err := os.WriteFile(tmp, module, 0o600); err != nil {
				t.Fatalf("write temp module: %v", err)
			}
			out, err := exec.Command(node, "--check", tmp).CombinedOutput()
			if err != nil {
				t.Fatalf("node --check failed: %v\n%s\n%s", err, out, module)
			}
		})
	}
}

func TestRecipeCheckBuildsModuleAndVersions(t *testing.T) {
	compiler := &fakeRecipeCompiler{}
	source := []byte("export default function MyAgent({ openChat }: ViewProps) { return <StatusFrame>{() => null}</StatusFrame>; }")
	result, err := NewRecipeChecker(compiler).Check(context.Background(), "kandev-plugin-demo", "status", source)
	if err != nil {
		t.Fatalf("Check: %v", err)
	}
	if !result.OK || len(result.Diagnostics) != 0 {
		t.Fatalf("Check = %+v, want OK", result)
	}
	module := string(result.Module)
	for _, want := range []string{
		`window.registerKandevPlugin("kandev-plugin-demo", {`,
		"const React = host.React;",
		"Card, CardHeader, CardTitle, CardContent, Badge, Action, Button, TaskList, TaskRow, Columns, Column, Form, Input, Textarea, Checkbox, Select, Progress, EmptyState, ListItem",
		`const Row = (props) => React.createElement("div", { className: "flex min-w-0 flex-wrap items-center " + (isActionRow(props.children) ? "justify-start" : "justify-between") + " gap-x-3 gap-y-2" }, props.children);`,
		"const openChat = () => host.dataV1.openChat();",
		"const statusResource = host.dataV1.selectedAgent();",
		"resource: statusResource, onStart: openChat",
		"function MyAgent({ openChat }) {",
		`registry.registerRoute("/plugins/kandev-plugin-demo", function PluginView() {`,
		"React.createElement(MyAgent, { openChat })",
		"}, import.meta.url);",
	} {
		if !strings.Contains(module, want) {
			t.Errorf("module missing %q:\n%s", want, module)
		}
	}
	if strings.Contains(module, "export default") {
		t.Error("module must strip export default")
	}
	if strings.Count(module, "host.dataV1.selectedAgent()") != 1 {
		t.Errorf("selectedAgent resource must be created once:\n%s", module)
	}
	if strings.Contains(module, "host.dataV1.openTasks()") || strings.Contains(module, "const TasksFrame") {
		t.Errorf("status-only module must not open the tasks resource:\n%s", module)
	}
	if result.Digest != sha256Hex(result.Module) {
		t.Errorf("Digest = %q, want module sha256", result.Digest)
	}
	if result.CompilerVersion != tscompiler.Version {
		t.Errorf("CompilerVersion = %q, want %q", result.CompilerVersion, tscompiler.Version)
	}
	if result.RecipeVersion != cardRecipeVersion {
		t.Errorf("RecipeVersion = %q, want recipe hash", result.RecipeVersion)
	}
	if compiler.count() != 1 {
		t.Fatalf("compiler calls = %d, want 1", compiler.count())
	}
	if !bytes.Equal(compiler.last["env.d.ts"], cardRecipeEnvDTS) ||
		!bytes.Equal(compiler.last["card.d.ts"], cardRecipeDTS) || !bytes.Equal(compiler.last["view.tsx"], source) {
		t.Fatalf("compiler files = %v", compiler.last)
	}
}

func TestRecipeRowPacksActionOnlyRowsFromStart(t *testing.T) {
	node, err := exec.LookPath("node")
	if err != nil {
		t.Skip("node not installed")
	}
	source := []byte("export default function DemoRow() { return null; }")
	result, err := NewRecipeChecker(&fakeRecipeCompiler{}).Check(context.Background(), "kandev-plugin-demo", "status", source)
	if err != nil {
		t.Fatalf("Check: %v", err)
	}
	if !result.OK {
		t.Fatalf("Check = %+v, want OK", result)
	}
	script := fmt.Sprintf(`
const assert = require("node:assert/strict");
const Button = function Button() {};
const Action = function Action() {};
const ConfirmButton = function ConfirmButton() {};
const CopyButton = function CopyButton() {};
const Badge = function Badge() {};
const React = {
  createElement(type, props, ...children) {
    return { type, props: { ...(props || {}), children: children.length <= 1 ? children[0] : children } };
  },
  isValidElement(value) {
    return Boolean(value && typeof value === "object" && "type" in value);
  },
  Children: {
    toArray(children) {
      if (children == null) return [];
      return (Array.isArray(children) ? children.flat(Infinity) : [children]).filter((c) => c != null && typeof c !== "boolean");
    },
  },
};
const moduleSrc = %q;
const rowSrc = moduleSrc.match(/const isActionRow[\s\S]*?const Row = [^\n]+/)?.[0];
assert.ok(rowSrc, "Row helper not found in generated module");
const run = new Function("React", "Button", "Action", "ConfirmButton", "CopyButton", rowSrc + "\nreturn { Row };");
const { Row } = run(React, Button, Action, ConfirmButton, CopyButton);
const b = () => React.createElement(Button, null, "B");
const a = () => React.createElement(Action, { label: "A" });
const c = () => React.createElement(ConfirmButton, { label: "Reset", title: "Reset?", onConfirm() {} });
const cp = () => React.createElement(CopyButton, { label: "Copy", text: "Hello" });
const badge = () => React.createElement(Badge, null, "1");
assert.ok(Row({ children: [b(), b(), b()] }).props.className.includes("justify-start"));
assert.ok(Row({ children: [b(), false, null, a()] }).props.className.includes("justify-start"));
assert.ok(Row({ children: [c(), b()] }).props.className.includes("justify-start"));
assert.ok(Row({ children: [cp(), b()] }).props.className.includes("justify-start"));
assert.ok(Row({ children: [a(), a()] }).props.className.includes("justify-start"));
assert.ok(Row({ children: ["Total", b()] }).props.className.includes("justify-between"));
assert.ok(Row({ children: [badge(), a()] }).props.className.includes("justify-between"));
assert.ok(Row({ children: [React.createElement("span", null, "Label"), b()] }).props.className.includes("justify-between"));
assert.ok(Row({ children: [] }).props.className.includes("justify-between"));
`, string(result.Module))
	if out, err := exec.Command(node, "-e", script).CombinedOutput(); err != nil {
		t.Fatalf("node Row test failed: %v\n%s", err, out)
	}
}

func TestRecipeCheckBindsMarkdown(t *testing.T) {
	if !strings.Contains(string(cardRecipeDTS), "declare function Markdown(props: { content: string; emptyText?: string }): React.ReactElement;") {
		t.Fatalf("card.d.ts missing Markdown declaration")
	}
	if !reservedViewNames["Markdown"] {
		t.Fatalf("reservedViewNames missing Markdown")
	}
	source := []byte("export default function Notes() { return null; }")
	result, err := NewRecipeChecker(&fakeRecipeCompiler{}).Check(context.Background(), "kandev-plugin-notes", "status", source)
	if err != nil {
		t.Fatalf("Check: %v", err)
	}
	if !result.OK {
		t.Fatalf("Check = %+v, want OK", result)
	}
	if !strings.Contains(string(result.Module), "EmptyState, ListItem, Chart, Table, Tabs, Markdown, FilePicker, Switch, ConfirmButton, CopyButton } = host.ui;") {
		t.Fatalf("module missing Markdown in host.ui destructuring:\n%s", string(result.Module))
	}
}

func TestRecipeCheckBindsFilePicker(t *testing.T) {
	if !strings.Contains(string(cardRecipeDTS), "declare function FilePicker(") {
		t.Fatalf("card.d.ts missing FilePicker declaration")
	}
	dts := string(cardRecipeDTS)
	for _, want := range []string{
		"--strict",
		`useSaved<Item[]>("items", [])`,
		"useState<string[]>([])",
		"Record<string, number>",
		"replaceAll",
	} {
		if !strings.Contains(dts, want) {
			t.Fatalf("card.d.ts missing first-try guidance %q", want)
		}
	}
	if !reservedViewNames["FilePicker"] {
		t.Fatalf("reservedViewNames missing FilePicker")
	}
	source := []byte("export default function Importer() { return null; }")
	result, err := NewRecipeChecker(&fakeRecipeCompiler{}).Check(context.Background(), "kandev-plugin-importer", "status", source)
	if err != nil {
		t.Fatalf("Check: %v", err)
	}
	if !result.OK {
		t.Fatalf("Check = %+v, want OK", result)
	}
	if !strings.Contains(string(result.Module), "EmptyState, ListItem, Chart, Table, Tabs, Markdown, FilePicker, Switch, ConfirmButton, CopyButton } = host.ui;") {
		t.Fatalf("module missing FilePicker in host.ui destructuring:\n%s", string(result.Module))
	}
}

func TestRecipeCheckRejectsInvalidPluginIDs(t *testing.T) {
	for _, id := range []string{"", "Upper", "has space", "slash/id", "-leading", "plugin.config"} {
		compiler := &fakeRecipeCompiler{}
		if _, err := NewRecipeChecker(compiler).Check(context.Background(), id, "status", statusRecipeStarter); !errors.Is(err, ErrInvalidPluginID) {
			t.Errorf("id %q error = %v, want ErrInvalidPluginID", id, err)
		}
		if compiler.count() != 0 {
			t.Errorf("id %q called compiler %d times", id, compiler.count())
		}
	}
	compiler := &fakeRecipeCompiler{}
	result, err := NewRecipeChecker(compiler).Check(context.Background(), "my.plugin_1-a", "status", statusRecipeStarter)
	if err != nil || !result.OK {
		t.Fatalf("valid id result = %+v, %v", result, err)
	}
}

func TestRecipeCheckSourceRules(t *testing.T) {
	tooLarge := bytes.Repeat([]byte("a"), maxRecipeSourceBytes+1)
	cases := []struct {
		name   string
		source []byte
		code   string
	}{
		{"too large", tooLarge, "source_too_large"},
		{"invalid utf8", []byte{0xff, 0xfe}, "invalid_utf8"},
		{"reference directive", []byte("/// <reference path=\"/etc/hostname\" />\nexport default function A() {}"), "forbidden_directive"},
		{"jsx pragma", []byte("/* @jsx h */\nexport default function A() {}"), "forbidden_comment"},
		{"ts ignore", []byte("// @ts-ignore\nexport default function A() {}"), "forbidden_comment"},
		{"any type", []byte("export default function A({ openChat }: ViewProps) { const x: any = 1; return <StatusFrame>{() => null}</StatusFrame>; }"), "forbidden_any"},
		{"as any", []byte("export default function A({ openChat }: ViewProps) { return <StatusFrame>{() => openChat as any}</StatusFrame>; }"), "forbidden_any"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			compiler := &fakeRecipeCompiler{}
			result, err := NewRecipeChecker(compiler).Check(context.Background(), "kandev-plugin-x", "status", tc.source)
			if err != nil {
				t.Fatalf("Check: %v", err)
			}
			diag := firstDiagnostic(result.Diagnostics)
			if result.OK || diag.Phase != "recipe" || diag.Code != tc.code {
				t.Fatalf("Check = %+v, want recipe diagnostic %s", result, tc.code)
			}
			if compiler.count() != 0 {
				t.Fatalf("compiler calls = %d, want 0", compiler.count())
			}
		})
	}
	for _, allowed := range []string{`const s = "value: any";`, `// value: any`, "const t = `x: any`;"} {
		if diags := sourceRuleDiagnostics([]byte(allowed)); len(diags) != 0 {
			t.Errorf("sourceRuleDiagnostics(%q) = %+v, want none", allowed, diags)
		}
	}
}

func TestRecipeCheckCompilerDiagnostics(t *testing.T) {
	cases := []struct {
		name      string
		log       string
		phase     string
		code      string
		line, col int
	}{
		{"syntax", "view.tsx(1,39): error TS1109: Expression expected.\n", "syntax", "TS1109", 1, 39},
		{"type", "view.tsx(2,12): error TS2322: Type '\"oops\"' is not assignable to type '\"ok\"'.\n", "type", "TS2322", 2, 12},
		{"continuation", "view.tsx(1,2): error TS2322: Bad.\n  Property 'x' does not exist.\n", "type", "TS2322", 1, 2},
		{"status declaration", "status.d.ts(3,1): error TS2304: Cannot find name 'X'.\n", "type", "type_error", 1, 1},
		{"mixed with status declaration", "view.tsx(2,3): error TS2322: Bad.\nstatus.d.ts(1,1): error TS2304: Missing.\n", "type", "TS2322", 2, 3},
		{"unparsable", "something broke\n", "type", "type_error", 1, 1},
		{"empty log", "", "type", "type_error", 1, 1},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			compiler := &fakeRecipeCompiler{compile: func(context.Context, map[string][]byte) (tscompiler.Result, error) {
				return tscompiler.Result{OK: false, Log: tc.log}, nil
			}}
			result, err := NewRecipeChecker(compiler).Check(context.Background(), "kandev-plugin-x", "status", statusRecipeStarter)
			if err != nil {
				t.Fatalf("Check: %v", err)
			}
			if result.OK || len(result.Module) != 0 || result.Digest != "" || len(result.Diagnostics) != 1 {
				t.Fatalf("Check = %+v, want one diagnostic and no module", result)
			}
			first := result.Diagnostics[0]
			if first.Phase != tc.phase || first.Code != tc.code || first.Line != tc.line || first.Column != tc.col || first.File != viewFileName {
				t.Fatalf("diagnostic = %+v, want phase %s code %s at %d:%d", first, tc.phase, tc.code, tc.line, tc.col)
			}
		})
	}
}

func TestRecipeCheckCapsAndTruncatesDiagnostics(t *testing.T) {
	long := strings.Repeat("x", 400)
	var log strings.Builder
	for i := 0; i < 25; i++ {
		fmt.Fprintf(&log, "view.tsx(%d,2): error TS2322: %s\n", i+1, long)
	}
	compiler := &fakeRecipeCompiler{compile: func(context.Context, map[string][]byte) (tscompiler.Result, error) {
		return tscompiler.Result{OK: false, Log: log.String()}, nil
	}}
	result, err := NewRecipeChecker(compiler).Check(context.Background(), "kandev-plugin-x", "status", statusRecipeStarter)
	if err != nil {
		t.Fatalf("Check: %v", err)
	}
	if len(result.Diagnostics) != maxCheckDiagnostics {
		t.Fatalf("diagnostics = %d, want %d", len(result.Diagnostics), maxCheckDiagnostics)
	}
	for _, diag := range result.Diagnostics {
		if len([]rune(diag.Message)) > maxDiagnosticMessage {
			t.Fatalf("message length = %d, want <= %d", len([]rune(diag.Message)), maxDiagnosticMessage)
		}
	}
}

func TestRecipeCheckCompilerErrors(t *testing.T) {
	cases := []struct {
		err       error
		code      string
		retryable bool
	}{
		{tscompiler.ErrUnsupportedPlatform, "compiler_unsupported", false},
		{fmt.Errorf("wrapped: %w", tscompiler.ErrUnavailable), "compiler_unavailable", true},
		{tscompiler.ErrIntegrity, "compiler_integrity", true},
		{fmt.Errorf("run: %w", tscompiler.ErrTimeout), "timeout", true},
		{tscompiler.ErrResourceLimit, "resource_limit", true},
	}
	for _, tc := range cases {
		compiler := &fakeRecipeCompiler{compile: func(context.Context, map[string][]byte) (tscompiler.Result, error) {
			return tscompiler.Result{}, tc.err
		}}
		result, err := NewRecipeChecker(compiler).Check(context.Background(), "kandev-plugin-x", "status", statusRecipeStarter)
		if err != nil {
			t.Fatalf("%s: Check error = %v", tc.code, err)
		}
		if result.OK || len(result.Diagnostics) != 1 {
			t.Fatalf("%s: result = %+v", tc.code, result)
		}
		diag := result.Diagnostics[0]
		if diag.Phase != "compiler" || diag.Code != tc.code || diag.Retryable != tc.retryable || diag.Message == "" {
			t.Fatalf("%s: diagnostic = %+v", tc.code, diag)
		}
	}
	for _, unexpected := range []error{errors.New("unexpected failure"), context.Canceled} {
		compiler := &fakeRecipeCompiler{compile: func(context.Context, map[string][]byte) (tscompiler.Result, error) {
			return tscompiler.Result{}, unexpected
		}}
		if _, err := NewRecipeChecker(compiler).Check(context.Background(), "kandev-plugin-x", "status", statusRecipeStarter); !errors.Is(err, unexpected) {
			t.Fatalf("error = %v, want %v", err, unexpected)
		}
	}
}

func TestRecipeCheckTopLevelDeclarationsAllowed(t *testing.T) {
	node, _ := exec.LookPath("node")
	cases := []struct {
		name string
		view string
	}{
		{
			name: "helper functions before component",
			view: `function dateKey(date) {
  return [date.getFullYear(), String(date.getMonth() + 1).padStart(2, "0"), String(date.getDate()).padStart(2, "0")].join("-");
}
function previousDay(key) {
  const [year, month, day] = key.split("-").map(Number);
  const date = new Date(year, month - 1, day);
  date.setDate(date.getDate() - 1);
  return dateKey(date);
}
export default function HabitTracker() {
  return React.createElement(Card, null, previousDay("2027-01-01"));
}
`,
		},
		{
			name: "pure literal consts",
			view: `const MAX_DAYS = 7;
const DEFAULT_LABEL = "Reading";
const NEG = -1;
const ENABLED = true;
const DISABLED = false;
const EMPTY = null;
const UNSET = undefined;
export default function HabitTracker() {
  return React.createElement(Card, null, MAX_DAYS, DEFAULT_LABEL, NEG, ENABLED, DISABLED, EMPTY, UNSET);
}
`,
		},
		{
			name: "pure array and object consts",
			view: `const DAYS = ["Mon", "Tue", "Wed"];
const LABELS = { done: "Done", pending: "Pending", count: 0 };
const NESTED = [{ id: 1, tags: ["a", "b"] }];
export default function HabitTracker() {
  return React.createElement(Card, null, DAYS.length, LABELS.done, NESTED.length);
}
`,
		},
		{
			name: "arrow and function expression consts",
			view: `const inc = (x) => x + 1;
const trim = (x) => { return x.trim(); };
const single = x => x;
const fmt = function(x) { return x.trim(); };
export default function HabitTracker() {
  return React.createElement(Card, null, inc(1), trim(" a "), single(2), fmt(" b "));
}
`,
		},
		{
			name: "helper function after component",
			view: `export default function HabitTracker() {
  return React.createElement(Card, null, formatCount(3));
}
function formatCount(n) {
  return String(n);
}
`,
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			result, err := NewRecipeChecker(viewCompiler(tc.view)).Check(context.Background(), "kandev-plugin-x", "status", statusRecipeStarter)
			if err != nil {
				t.Fatalf("Check: %v", err)
			}
			if !result.OK || len(result.Diagnostics) != 0 {
				t.Fatalf("Check = %+v, want OK", result)
			}
			if strings.Contains(string(result.Module), "export default") {
				t.Fatalf("module must strip export default:\n%s", result.Module)
			}
			if node != "" {
				tmp := filepath.Join(t.TempDir(), "plugin.mjs")
				if err := os.WriteFile(tmp, result.Module, 0o600); err != nil {
					t.Fatalf("write temp module: %v", err)
				}
				if out, err := exec.Command(node, "--check", tmp).CombinedOutput(); err != nil {
					t.Fatalf("node --check failed: %v\n%s\n%s", err, out, result.Module)
				}
			}
		})
	}
}

func TestRecipeCheckTopLevelDeclarationAttacks(t *testing.T) {
	main := "\nexport default function HabitTracker() { return React.createElement(Card, null, \"ok\"); }\n"
	cases := []struct {
		name string
		view string
		code string
	}{
		{"bare call", `fetch("https://example.com");` + main, "top_level_code"},
		{"const calls function", `const x = foo();` + main, "top_level_code"},
		{"const iife arrow", `const x = (() => 1)();` + main, "top_level_code"},
		{"const iife function", `const x = function() { return 1; }();` + main, "top_level_code"},
		{"const tagged template", "const x = tag`hi`;" + main, "top_level_code"},
		{"const template interpolation", "const x = `${evil()}`;" + main, "top_level_code"},
		{"const new expression", `const x = new Date();` + main, "top_level_code"},
		{"const object getter", `const x = { get a() { return 1; } };` + main, "top_level_code"},
		{"const computed key", `const x = { [foo]: 1 };` + main, "top_level_code"},
		{"const object spread", `const x = { ...other };` + main, "top_level_code"},
		{"const multiple declarators", `const a = 1, b = evil();` + main, "top_level_code"},
		{"const missing semicolon before call", "const x = 1\nevil();" + main, "top_level_code"},
		{"const forbidden identifier", `const x = window;` + main, "forbidden_identifier"},
		{"helper forbidden identifier", `function helper() { return eval("1"); }` + main, "forbidden_identifier"},
		{"helper literal color", `function helper() { return "#fff"; }` + main, "literal_color"},
		{"helper shadows React", `function React() { return null; }` + main, "reserved_name"},
		{"helper shadows useSaved", `function useSaved() { return null; }` + main, "reserved_name"},
		{"helper shadows PluginView", `function PluginView() { return null; }` + main, "reserved_name"},
		{"const shadows Card", `const Card = null;` + main, "reserved_name"},
		{"let declaration", `let x = 1;` + main, "top_level_code"},
		{"var declaration", `var x = 1;` + main, "top_level_code"},
		{"async function helper", `async function helper() {}` + main, "top_level_code"},
		{"generator function helper", `function* helper() {}` + main, "top_level_code"},
		{"non-default export", `export const x = 1;` + main, "top_level_code"},
		{"duplicate default export", `export default function Other() { return null; }` + main, "top_level_code"},
		{"helpers without default export", `function helper() { return 1; }`, "top_level_code"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			result, err := NewRecipeChecker(viewCompiler(tc.view)).Check(context.Background(), "kandev-plugin-x", "status", statusRecipeStarter)
			if err != nil {
				t.Fatalf("Check: %v", err)
			}
			if result.OK || len(result.Module) != 0 || !hasDiagnosticCode(result.Diagnostics, tc.code) {
				t.Fatalf("Check = %+v, want %s", result, tc.code)
			}
		})
	}
}

func TestRecipeCheckStructureRules(t *testing.T) {
	body := func(inner string) string {
		return "export default function MyAgent({ openChat }) {\n" + inner + "\n}\n"
	}
	cases := []struct {
		name string
		view string
		code string
	}{
		{"top level statement", "let x = 1;\n" + body("return React.createElement(StatusFrame);"), "top_level_code"},
		{"trailing statement", body("return React.createElement(StatusFrame);") + "MyAgent();\n", "top_level_code"},
		{"missing export", "function MyAgent() { return React.createElement(StatusFrame); }", "top_level_code"},
		{"arrow default", "export default (props) => React.createElement(StatusFrame);", "top_level_code"},
		{"window", body(`return React.createElement(StatusFrame, null, window.location);`), "forbidden_identifier"},
		{"window with nbsp", body("window\u00A0.x = 1; return React.createElement(StatusFrame);"), "forbidden_identifier"},
		{"escaped identifier", body(`return React.createElement(StatusFrame, null, \u0077indow.location);`), "forbidden_identifier"},
		{"eval", body(`eval("1"); return React.createElement(StatusFrame);`), "forbidden_identifier"},
		{"this", body(`return React.createElement(StatusFrame, null, this);`), "forbidden_identifier"},
		{"constructor", body(`return React.createElement(StatusFrame, null, {}.constructor);`), "forbidden_identifier"},
		{"template window", body("return React.createElement(StatusFrame, null, `${window}`);"), "forbidden_identifier"},
		{"literal hex color", body(`const c = "#fff"; return React.createElement(StatusFrame, null, c);`), "literal_color"},
		{"literal rgb color", body(`const c = "rgb(1, 2, 3)"; return React.createElement(StatusFrame, null, c);`), "literal_color"},
		{"literal oklch color", body("const c = `oklch(0.5 0.1 20)`; return React.createElement(StatusFrame, null, c);"), "literal_color"},
		{"regex", body(`const r = /abc/; return React.createElement(StatusFrame, null, r);`), "forbidden_slash"},
		{"unterminated string", body(`const s = "abc; return React.createElement(StatusFrame);`), "invalid_view"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			result, err := NewRecipeChecker(viewCompiler(tc.view)).Check(context.Background(), "kandev-plugin-x", "status", statusRecipeStarter)
			if err != nil {
				t.Fatalf("Check: %v", err)
			}
			if result.OK || len(result.Module) != 0 || result.Digest != "" {
				t.Fatalf("result = %+v, want failed without module", result)
			}
			if !hasDiagnosticCode(result.Diagnostics, tc.code) {
				t.Fatalf("Diagnostics = %+v, want code %s", result.Diagnostics, tc.code)
			}
		})
	}
}

func TestRecipeCheckDivisionAllowed(t *testing.T) {
	body := func(inner string) string {
		return "export default function MyAgent({ openChat }) {\n" + inner + "\n}\n"
	}
	allowed := []struct {
		name string
		view string
	}{
		{"literal division", body(`const r = 4 / 2; return React.createElement(StatusFrame, null, r);`)},
		{"identifier division", body(`const avg = total / count; return React.createElement(StatusFrame, null, avg);`)},
		{"grouped division", body(`const avg = (a + b) / 2; return React.createElement(StatusFrame, null, avg);`)},
		{"member index division", body(`const mins = items[0] / 60; return React.createElement(StatusFrame, null, mins);`)},
		{"chained division", body(`const r = a / b / c; return React.createElement(StatusFrame, null, r);`)},
		{"percent expression", body(`const p = Math.round((done / total) * 100); return React.createElement(StatusFrame, null, p);`)},
		{"template expression", body("return React.createElement(StatusFrame, null, `${seconds / 60}m`);")},
		{"compound division assignment", body(`let x = 10; x /= 2; return React.createElement(StatusFrame, null, x);`)},
		{"nested paren inside if", body(`if ((a + b) / c > 1) { return React.createElement(StatusFrame); } return null;`)},
		{"call result division", body(`const r = Math.round(x) / 100; return React.createElement(StatusFrame, null, r);`)},
	}
	for _, tc := range allowed {
		t.Run(tc.name, func(t *testing.T) {
			result, err := NewRecipeChecker(viewCompiler(tc.view)).Check(context.Background(), "kandev-plugin-x", "status", statusRecipeStarter)
			if err != nil {
				t.Fatalf("Check: %v", err)
			}
			if !result.OK || len(result.Diagnostics) != 0 {
				t.Fatalf("Check = %+v, want OK", result)
			}
		})
	}
	t.Run("division does not hide forbidden identifier", func(t *testing.T) {
		view := body(`const r = a / b; window.x = 1; return React.createElement(StatusFrame, null, r);`)
		result, err := NewRecipeChecker(viewCompiler(view)).Check(context.Background(), "kandev-plugin-x", "status", statusRecipeStarter)
		if err != nil {
			t.Fatalf("Check: %v", err)
		}
		if result.OK || !hasDiagnosticCode(result.Diagnostics, "forbidden_identifier") {
			t.Fatalf("Check = %+v, want forbidden_identifier", result)
		}
	})
}

func TestRecipeCheckSlashAttackCases(t *testing.T) {
	body := func(inner string) string {
		return "export default function MyAgent({ openChat }) {\n" + inner + "\n}\n"
	}
	cases := []struct {
		name string
		view string
	}{
		{"if condition", body(`if (a) /'/.test(x); window.x='y'; return null;`)},
		{"while condition", body(`while (a) /'/.test(x); window.x='y'; return null;`)},
		{"for header", body(`for (let i = 0; i < 1; i++) /'/.test(x); window.x='y'; return null;`)},
		{"for await header", body(`for await (const i of list) /'/.test(x); window.x='y'; return null;`)},
		{"with header", body(`with (a) /'/.test(x); window.x='y'; return null;`)},
		{"nested if condition", body(`if (a) if (b) /'/.test(x); window.x='y'; return null;`)},
		{"after closing brace", body(`if (a) {} /'/.test(x); window.x='y'; return null;`)},
		{"standalone block brace", body(`{ const k = 1; } /'/.test(x); window.x='y'; return null;`)},
		{"after return", body(`return /'/.test(x); window.x='y';`)},
		{"after typeof", body(`const t = typeof /'/.test(x); window.x='y'; return t;`)},
		{"after case", body(`switch (x) { case /'/: window.x='y'; } return null;`)},
		{"after of", body(`of /'/.test(x); window.x='y'; return null;`)},
		{"after await", body(`const t = await /'/.test(x); window.x='y'; return t;`)},
		{"after yield", body(`const t = yield /'/.test(x); window.x='y'; return t;`)},
		{"after void", body(`void /'/.test(x); window.x='y'; return null;`)},
		{"after delete", body(`delete /'/.test(x); window.x='y'; return null;`)},
		{"after throw", body(`throw /'/.test(x); window.x='y';`)},
		{"after new", body(`new /'/.test(x); window.x='y'; return null;`)},
		{"after else", body(`if (a) return null; else /'/.test(x); window.x='y'; return null;`)},
		{"after do", body(`do /'/.test(x); while (false); window.x='y'; return null;`)},
		{"after bang", body(`if (!/'/.test(x)) window.x='y'; return null;`)},
		{"after greater than", body(`if (a > /'/.test(x)) window.x='y'; return null;`)},
		{"after postfix plusplus", body(`x++ /'/.test(x); window.x='y'; return null;`)},
		{"after postfix minusminus", body(`x-- /'/.test(x); window.x='y'; return null;`)},
		{"after newline from number", body("const a = 1\n/'/.test(x); window.x='y'; return a;")},
		{"after newline from identifier", body("const a = b\n/'/.test(x); window.x='y'; return a;")},
		{"after unicode escaped keyword", body(`ret\u0075rn /'/.test(x); window.x='y';`)},
		{"after semicolon", body(`const a = 1; /'/.test(x); window.x='y'; return a;`)},
		{"after comma", body(`fn(a, /'/.test(x)); window.x='y'; return null;`)},
		{"after equals", body(`const r = /'/.test(x); window.x='y'; return r;`)},
		{"after open paren", body(`fn(/'/.test(x)); window.x='y'; return null;`)},
		{"template start", body("const s = `${/'/.test(x)}`; window.x='y'; return s;")},
		{"line comment", body("// hidden\nwindow.x='y'; return null;")},
		{"block comment", body("/* hidden */ window.x='y'; return null;")},
		{"nbsp before regex", body("const a = \u00A0/'/; window.x = 1; const b = \"'\\\"\"; return null;")},
		{"line separator before regex", body("const a = 1\u2028/'/; window.x = 1; const b = \"'\\\"\"; return null;")},
		{"paragraph separator before regex", body("const a = 1\u2029/'/; window.x = 1; const b = \"'\\\"\"; return null;")},
		{"ideographic space before regex", body("const a = \u3000/'/; window.x = 1; const b = \"'\\\"\"; return null;")},
		{"bom before regex", body("const a = \uFEFF/'/; window.x = 1; const b = \"'\\\"\"; return null;")},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			result, err := NewRecipeChecker(viewCompiler(tc.view)).Check(context.Background(), "kandev-plugin-x", "status", statusRecipeStarter)
			if err != nil {
				t.Fatalf("Check: %v", err)
			}
			if result.OK || len(result.Module) != 0 || result.Digest != "" {
				t.Fatalf("attack %q passed: %+v", tc.name, result)
			}
			if !hasDiagnosticCode(result.Diagnostics, "forbidden_slash") {
				t.Fatalf("attack %q diagnostics = %+v, want forbidden_slash", tc.name, result.Diagnostics)
			}
		})
	}
}

func TestRecipeCheckEnvDTSTags(t *testing.T) {
	dts := string(cardRecipeEnvDTS)
	for _, tag := range []string{
		"strong:", "em:", "small:", "code:", "br:", "hr:",
		"ul:", "ol:", "li:", "h3:", "h4:", "time:",
	} {
		if !strings.Contains(dts, tag) {
			t.Errorf("env.d.ts missing tag %q", tag)
		}
	}
	if !strings.Contains(dts, "dateTime?: string") {
		t.Error("env.d.ts missing dateTime?: string for time")
	}
	for _, forbidden := range []string{"onClick", "onLoad", "onError", "href", "src", "dangerouslySetInnerHTML", "style"} {
		if strings.Contains(dts, forbidden) {
			t.Errorf("env.d.ts must not allow %q", forbidden)
		}
	}
}

func TestRecipeCheckRegexAndTS1127Hints(t *testing.T) {
	view := "export default function CsvCard() {\n  const lines = text.split(/\\r?\\n/);\n  return React.createElement(Card, null, lines.length);\n}\n"
	result, err := NewRecipeChecker(viewCompiler(view)).Check(context.Background(), "kandev-plugin-x", "status", statusRecipeStarter)
	if err != nil {
		t.Fatalf("Check: %v", err)
	}
	if result.OK || !hasDiagnosticCode(result.Diagnostics, "forbidden_slash") {
		t.Fatalf("Check = %+v, want forbidden_slash", result)
	}
	if !strings.Contains(result.Diagnostics[0].Message, `text.split("\n")`) {
		t.Fatalf("forbidden_slash message missing split hint: %q", result.Diagnostics[0].Message)
	}
	diags := compileDiagnostics("view.tsx(12,81): error TS1127: Invalid character.\n")
	if len(diags) != 1 || !strings.Contains(diags[0].Message, `text.split("\n")`) || !strings.Contains(diags[0].Message, `literal \n escapes in edits`) {
		t.Fatalf("TS1127 diagnostic missing split or edit newline hint: %+v", diags)
	}
}

func TestRecipeCheckImplicitAnyAndJSXHints(t *testing.T) {
	anyDiags := compileDiagnostics("view.tsx(20,23): error TS7006: Parameter 'next' implicitly has an 'any' type.\n")
	if len(anyDiags) != 1 || !strings.Contains(anyDiags[0].Message, "Add an explicit type to the parameter") {
		t.Fatalf("TS7006 diagnostic missing explicit type hint: %+v", anyDiags)
	}
	jsxDiags := compileDiagnostics("view.tsx(7,8): error TS17008: JSX element 'TasksFrame' has no corresponding closing tag.\n")
	if len(jsxDiags) != 1 || !strings.Contains(jsxDiags[0].Message, "pass complete source when reordering JSX blocks") {
		t.Fatalf("TS17008 diagnostic missing JSX hint: %+v", jsxDiags)
	}
}

func TestRecipeCheckNoStyleHint(t *testing.T) {
	cases := []struct {
		name     string
		log      string
		wantHint bool
	}{
		{"TS2322 style", "view.tsx(6,16): error TS2322: Type '{ style: { color: string; }; children: ReactElement[]; }' is not assignable to type 'IntrinsicAttributes & RowProps'.\n", true},
		{"TS2322 className", "view.tsx(6,16): error TS2322: Type '{ className: string; children: ReactElement[]; }' is not assignable to type 'IntrinsicAttributes & RowProps'.\n", true},
		{"unrelated TS2322", "view.tsx(3,10): error TS2322: Type 'string' is not assignable to type 'number'.\n", false},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			diags := compileDiagnostics(tc.log)
			if len(diags) != 1 {
				t.Fatalf("diagnostics = %+v, want 1", diags)
			}
			got := strings.Contains(diags[0].Message, "Components take no style or className")
			if got != tc.wantHint {
				t.Fatalf("hint present = %v, want %v (message: %q)", got, tc.wantHint, diags[0].Message)
			}
		})
	}
}

func TestRecipeCheckNeverTypeHint(t *testing.T) {
	cases := []struct {
		name     string
		log      string
		wantHint bool
	}{
		{"TS2339 on never", "view.tsx(3,51): error TS2339: Property 'date' does not exist on type 'never'.\n", true},
		{"TS2345 on never array", "view.tsx(5,16): error TS2345: Argument of type '(previous: never[]) => { id: number; }[]' is not assignable to parameter of type 'never[]'.\n", true},
		{"unrelated TS2339", "view.tsx(3,10): error TS2339: Property 'foo' does not exist on type 'TaskRowData'.\n", false},
		{"unrelated TS2322", "view.tsx(3,10): error TS2322: Type 'string' is not assignable to type 'number'.\n", false},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			diags := compileDiagnostics(tc.log)
			if len(diags) != 1 {
				t.Fatalf("diagnostics = %+v, want 1", diags)
			}
			got := strings.Contains(diags[0].Message, `useSaved<Item[]>("items", [])`)
			if got != tc.wantHint {
				t.Fatalf("hint present = %v, want %v (message: %q)", got, tc.wantHint, diags[0].Message)
			}
		})
	}
}

func TestRecipeCheckRejectsReservedViewNames(t *testing.T) {
	names := []string{
		"host", "React", "registry", "openChat", "statusResource", "StatusFrame", "Card",
		"CardHeader", "CardTitle", "CardContent", "Badge", "Action", "Button", "Row", "myAgent", "a",
		"TasksFrame", "TaskList", "TaskRow", "Columns", "Column", "tasksResource", "openTask",
		"Stack", "Form", "Input", "Textarea", "Checkbox", "Select", "Progress", "EmptyState", "ListItem", "Chart", "Table", "Tabs", "Markdown", "FilePicker",
		"useState", "useSaved", "useInterval", "useNow", "useDownload", "useWorkflows", "useCreateTask", "useMoveTask", "useSendToChat", "SaveState", "TaskAction",
	}
	for _, name := range names {
		t.Run(name, func(t *testing.T) {
			view := "export default function " + name + "({ openChat }) {\nreturn React.createElement(StatusFrame, null, \"ok\");\n}\n"
			result, err := NewRecipeChecker(viewCompiler(view)).Check(context.Background(), "kandev-plugin-x", "status", statusRecipeStarter)
			if err != nil {
				t.Fatalf("Check: %v", err)
			}
			if result.OK || len(result.Module) != 0 || !hasDiagnosticCode(result.Diagnostics, "reserved_name") {
				t.Fatalf("Check = %+v, want reserved_name diagnostic", result)
			}
		})
	}
}

func TestRecipeCheckSerializesAndCancels(t *testing.T) {
	started := make(chan struct{})
	release := make(chan struct{})
	var once sync.Once
	var mu sync.Mutex
	active, maxActive, calls := 0, 0, 0
	compiler := &fakeRecipeCompiler{compile: func(context.Context, map[string][]byte) (tscompiler.Result, error) {
		mu.Lock()
		calls++
		active++
		if active > maxActive {
			maxActive = active
		}
		mu.Unlock()
		once.Do(func() { close(started) })
		<-release
		mu.Lock()
		active--
		mu.Unlock()
		return okCompileResult(validEmittedView), nil
	}}
	checker := NewRecipeChecker(compiler)
	firstDone := make(chan error, 1)
	go func() {
		_, err := checker.Check(context.Background(), "kandev-plugin-x", "status", statusRecipeStarter)
		firstDone <- err
	}()
	<-started
	waitCtx, cancel := context.WithCancel(context.Background())
	secondDone := make(chan error, 1)
	go func() {
		_, err := checker.Check(waitCtx, "kandev-plugin-x", "status", statusRecipeStarter)
		secondDone <- err
	}()
	time.Sleep(30 * time.Millisecond)
	cancel()
	if err := <-secondDone; !errors.Is(err, context.Canceled) {
		t.Fatalf("canceled waiter error = %v, want context.Canceled", err)
	}
	mu.Lock()
	callsWhileBlocked := calls
	mu.Unlock()
	if callsWhileBlocked != 1 {
		t.Fatalf("compiler calls while blocked = %d, want 1", callsWhileBlocked)
	}
	close(release)
	if err := <-firstDone; err != nil {
		t.Fatalf("first check: %v", err)
	}
	mu.Lock()
	max, total := maxActive, calls
	mu.Unlock()
	if max != 1 || total != 1 {
		t.Fatalf("max concurrent = %d, calls = %d, want 1 and 1", max, total)
	}
	result, err := checker.Check(context.Background(), "kandev-plugin-x", "status", statusRecipeStarter)
	if err != nil || !result.OK {
		t.Fatalf("after release result = %+v, %v", result, err)
	}
}

func TestRecipeCheckTasksRecipe(t *testing.T) {
	tasksEmitted := `export default function MyTasks({ openChat }) {
    return React.createElement(TasksFrame, null, ({ tasks, openTask }) => React.createElement(TaskList, null,
        tasks.map((task) => React.createElement(TaskRow, { key: task.id, task, onOpen: openTask }))));
}
`
	compiler := viewCompiler(tasksEmitted)
	source := []byte("export default function MyTasks({ openChat }: ViewProps) { return <TasksFrame>{() => null}</TasksFrame>; }")
	result, err := NewRecipeChecker(compiler).Check(context.Background(), "kandev-plugin-demo", "tasks", source)
	if err != nil {
		t.Fatalf("Check: %v", err)
	}
	if !result.OK || len(result.Diagnostics) != 0 {
		t.Fatalf("Check = %+v, want OK", result)
	}
	module := string(result.Module)
	for _, want := range []string{
		`window.registerKandevPlugin("kandev-plugin-demo", {`,
		"const React = host.React;",
		"TaskList, TaskRow, Columns, Column, Form, Input, Textarea, Checkbox, Select, Progress, EmptyState, ListItem",
		"const tasksResource = host.dataV1.openTasks();",
		"const openTask = (id) => host.dataV1.openTask(id);",
		"const openChat = () => host.dataV1.openChat();",
		"resource: tasksResource, onOpenTask: openTask, onStart: openChat",
		"function MyTasks({ openChat }) {",
		`registry.registerRoute("/plugins/kandev-plugin-demo", function PluginView() {`,
		"React.createElement(MyTasks, { openChat })",
	} {
		if !strings.Contains(module, want) {
			t.Errorf("module missing %q:\n%s", want, module)
		}
	}
	if !strings.Contains(module, "StatusFrame") || !strings.Contains(module, "selectedAgent") {
		t.Errorf("shared module must bind the status frame too:\n%s", module)
	}
	if result.Data != cardDataTasks {
		t.Errorf("Data = %q, want tasks", result.Data)
	}
	if result.RecipeVersion != cardRecipeVersion {
		t.Errorf("RecipeVersion = %q, want tasks recipe hash", result.RecipeVersion)
	}
	if !bytes.Equal(compiler.last["env.d.ts"], cardRecipeEnvDTS) ||
		!bytes.Equal(compiler.last["card.d.ts"], cardRecipeDTS) || !bytes.Equal(compiler.last["view.tsx"], source) {
		t.Fatalf("compiler files = %v", compiler.last)
	}

	statusCompiler := &fakeRecipeCompiler{}
	statusResult, err := NewRecipeChecker(statusCompiler).Check(context.Background(), "kandev-plugin-demo", "status", statusRecipeStarter)
	if err != nil || !statusResult.OK {
		t.Fatalf("status check result = %+v, %v", statusResult, err)
	}
	if statusResult.RecipeVersion != cardRecipeVersion {
		t.Errorf("status RecipeVersion = %q, want status recipe hash", statusResult.RecipeVersion)
	}
	if statusResult.RecipeVersion != result.RecipeVersion {
		t.Error("recipe versions must match for the shared environment")
	}
}

func TestRecipeCheckUnknownRecipe(t *testing.T) {
	compiler := &fakeRecipeCompiler{}
	result, err := NewRecipeChecker(compiler).Check(context.Background(), "kandev-plugin-demo", "calendar", statusRecipeStarter)
	if !errors.Is(err, ErrUnknownRecipe) {
		t.Fatalf("error = %v, want ErrUnknownRecipe", err)
	}
	if result.OK || len(result.Module) != 0 || len(result.Diagnostics) != 0 {
		t.Fatalf("result = %+v, want empty", result)
	}
	if compiler.count() != 0 {
		t.Fatalf("compiler calls = %d, want 0", compiler.count())
	}
}

func TestRecipeCheckHasNoRequiredFrame(t *testing.T) {
	emitted := func(inner string) string {
		return "export default function MyTasks({ openChat }) {\n" + inner + "\n}\n"
	}
	cases := []struct {
		name   string
		view   string
		recipe string
	}{
		{"no frame", emitted(`return React.createElement(Card, null, "hi");`), "status"},
		{"status frame", emitted(`return React.createElement(StatusFrame, null, () => null);`), "status"},
		{"tasks frame", emitted(`return React.createElement(TasksFrame, null, () => null);`), "tasks"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			result, err := NewRecipeChecker(viewCompiler(tc.view)).Check(
				context.Background(), "kandev-plugin-x", tc.recipe, []byte(tc.view),
			)
			if err != nil {
				t.Fatalf("Check: %v", err)
			}
			if !result.OK || len(result.Module) == 0 {
				t.Fatalf("Check = %+v, want a valid module without a frame requirement", result)
			}
		})
	}
}

func TestRecipeTaskActionBindingsAreConditional(t *testing.T) {
	cases := []struct {
		name           string
		view           string
		want           []string
		wantTasksFrame bool
	}{
		{name: "read-only", view: `export default function Tasks() { return React.createElement(TasksFrame); }`, wantTasksFrame: true},
		{name: "workflows only", view: `export default function Summary() { return useWorkflows(); }`},
		{name: "create", view: `export default function Todo() { const action = useCreateTask(); return action; }`, want: []string{"const useCreateTask = host.cardV1.useCreateTask;"}},
		{name: "move", view: `export default function Board() { const action = useMoveTask(); return action; }`, want: []string{"const useMoveTask = host.cardV1.useMoveTask;"}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			module, diags := buildRecipeModule("kandev-plugin-x", []byte(tc.view))
			if len(diags) != 0 {
				t.Fatalf("buildRecipeModule diagnostics = %+v", diags)
			}
			for _, binding := range []string{"const useCreateTask", "const useMoveTask"} {
				want := false
				for _, expected := range tc.want {
					want = want || strings.Contains(expected, binding)
				}
				if strings.Contains(string(module), binding) != want {
					t.Fatalf("module binding %q present = %v, want %v", binding, strings.Contains(string(module), binding), want)
				}
			}
			wantResource := tc.wantTasksFrame
			if strings.Contains(string(module), "host.dataV1.openTasks()") != wantResource || strings.Contains(string(module), "const TasksFrame") != wantResource {
				t.Fatalf("task frame bindings present = %v, want %v:\n%s", strings.Contains(string(module), "const TasksFrame"), wantResource, module)
			}
		})
	}
}

func TestRecipeTodoIDsStayUniqueAfterRemoval(t *testing.T) {
	source := string(recipeRegistry[draftRecipeTodo].starter)
	for _, want := range []string{
		"type TodoItem = { id: string; text: string; done: boolean }",
		"type TodoState = { items: TodoItem[]; nextId: number }",
		`const [text, setText] = useState("")`,
		"setTodo((previous) => ({",
		"id: String(previous.nextId)",
		"nextId: previous.nextId + 1",
		"setText(\"\")",
		"items: previous.items.filter((item) => item.id !== id)",
		"${done} of ${todo.items.length} done",
		"saved.error",
	} {
		if !strings.Contains(source, want) {
			t.Errorf("todo starter missing %q", want)
		}
	}
	if strings.Contains(source, "todo.items.length + 1") {
		t.Fatal("todo ids must not depend on the current item count")
	}
	if strings.Count(source, "setTodo((previous) => ({") != 3 || strings.Contains(source, "setTodo({") {
		t.Fatal("todo list edits must use replayable functional saved-state updates")
	}
	for _, forbidden := range []string{"TasksFrame", "useWorkflows", "useCreateTask", "useMoveTask"} {
		if strings.Contains(source, forbidden) {
			t.Errorf("private todo starter must not use Kandev task API %q", forbidden)
		}
	}
}

func TestRecipeStartersMatchCardKitBehaviors(t *testing.T) {
	cases := []struct {
		name string
		src  string
		want []string
		omit []string
	}{
		{
			name: "todo", src: string(recipeRegistry[draftRecipeTodo].starter),
			want: []string{"onSubmit={add}", `if (value === "") return;`, "<Checkbox", "size=\"xs\"", "Remove"},
			omit: []string{"useCreateTask", "useWorkflows", "TasksFrame"},
		},
		{
			name: "board", src: string(recipeRegistry[draftRecipeBoard].starter),
			want: []string{"useCreateTask()", "useMoveTask()", `if (ok) setTitle("");`, "movingId === task.id", "add.error", "move.error", "failedMoveId === task.id", "nextStep !== undefined"},
		},
		{
			name: "summary", src: string(recipeRegistry[draftRecipeSummary].starter),
			want: []string{"<TasksFrame>", "tasks.length", "<ListItem", "step.tasks.length"},
			omit: []string{"useWorkflows", "useSaved", "<Progress", "<Select"},
		},
		{
			name: "notes", src: string(recipeRegistry[draftRecipeNotes].starter),
			want: []string{"useSaved(", "saved.error"},
			omit: []string{"saved.saving", "Saving…"},
		},
		{
			name: "standup", src: string(recipeRegistry[draftRecipeStandup].starter),
			want: []string{
				`useSaved("standup.whatDid", "")`, `useSaved("standup.whatIsNext", "")`,
				"What I did", "What is next", "In review", `toLowerCase().includes("review")`,
				"renderWhenEmpty", "No tasks in review",
			},
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			for _, want := range tc.want {
				if !strings.Contains(tc.src, want) {
					t.Errorf("starter missing %q", want)
				}
			}
			for _, omit := range tc.omit {
				if strings.Contains(tc.src, omit) {
					t.Errorf("starter contains %q", omit)
				}
			}
		})
	}
}

func TestRecipeCheckRealCompiler(t *testing.T) {
	if os.Getenv("KANDEV_TSC_REAL") != "1" {
		t.Skip("set KANDEV_TSC_REAL=1 to download the real compiler")
	}
	client := &http.Client{Transport: &http.Transport{DisableKeepAlives: true}}
	t.Cleanup(client.CloseIdleConnections)
	manager := tscompiler.New(tscompiler.Options{Dir: t.TempDir(), HTTPClient: client})
	checker := NewRecipeChecker(manager)
	wantAbilities := map[string]string{
		"valid": "", "tasks starter": "tasks", "board starter": "tasks tasks.write",
		"to-do starter": "", "notes starter": "", "summary starter": "tasks", "standup starter": "tasks",
		"combined frames": "tasks", "all building blocks": "tasks tasks.write",
	}
	for _, tc := range realRecipeCases(t) {
		start := time.Now()
		result, err := checker.Check(context.Background(), "kandev-plugin-demo", tc.recipe, []byte(tc.source))
		elapsed := time.Since(start)
		if err != nil {
			t.Fatalf("%s: Check: %v", tc.name, err)
		}
		if result.OK != tc.ok {
			t.Fatalf("%s: OK = %v, want %v (diagnostics %+v)", tc.name, result.OK, tc.ok, result.Diagnostics)
		}
		if tc.ok {
			assertRealSuccess(t, tc.name, result)
			if want, ok := wantAbilities[tc.name]; ok && result.Data != want {
				t.Fatalf("%s: abilities = %q, want %q", tc.name, result.Data, want)
			}
		} else {
			assertRealFailure(t, tc, result)
		}
		if tc.located {
			first := firstDiagnostic(result.Diagnostics)
			if first.File != viewFileName || first.Line <= 0 || first.Column <= 0 {
				t.Fatalf("%s: diagnostic must be located: %+v", tc.name, first)
			}
		}
		if tc.name == "untyped empty useSaved list" {
			first := firstDiagnostic(result.Diagnostics)
			if !strings.Contains(first.Message, `useSaved<Item[]>("items", [])`) {
				t.Fatalf("%s: diagnostic missing empty-list hint: %+v", tc.name, first)
			}
		}
		if tc.name == "style rejected" {
			first := firstDiagnostic(result.Diagnostics)
			if !strings.Contains(first.Message, "Components take no style or className") {
				t.Fatalf("%s: diagnostic missing no-style hint: %+v", tc.name, first)
			}
		}
		t.Logf("%s: ok=%v elapsed=%s module=%d bytes digest=%s diagnostics=%d first=%+v",
			tc.name, result.OK, elapsed.Round(time.Microsecond), len(result.Module), result.Digest, len(result.Diagnostics), firstDiagnostic(result.Diagnostics))
	}
}

func realRecipeCases(t *testing.T) []realRecipeCase {
	t.Helper()
	starter := string(statusRecipeStarter)
	tasksStarter := string(tasksRecipeStarter)
	board := string(recipeRegistry[draftRecipeBoard].starter)
	boardWithClassName := replaceSourceOnce(
		t,
		board,
		"<TaskRow",
		`<TaskRow className="x"`,
	)
	combinedFrames := `export default function Combined() {
  return (
    <>
      <StatusFrame>{(status) => <Badge>{status.stateLabel}</Badge>}</StatusFrame>
      <TasksFrame>{({ tasks, openTask }) => (
        <TaskList>{tasks.map((task) => <TaskRow key={task.id} task={task} onOpen={openTask} />)}</TaskList>
      )}</TasksFrame>
    </>
  );
}
`
	allBuildingBlocks := `export default function CompleteCard({ openChat }: ViewProps) {
  const [title, setTitle] = useState("");
  const [includePrompt, setIncludePrompt] = useState(false);
  const [workflow, setWorkflow] = useSaved("complete.workflow", "");
  const [notes, setNotes, save] = useSaved("complete.notes", "");
  const workflows = useWorkflows();
  const create = useCreateTask();
  const move = useMoveTask();
  return (
    <Stack>
      <Card>
        <CardHeader><CardTitle>Quick work</CardTitle></CardHeader>
        <CardContent>
          <Row><Badge>{create.done ? "Added" : "Ready"}</Badge><Action label="Open chat" onClick={openChat} /></Row>
        </CardContent>
      </Card>
      <Form onSubmit={() => { void create.run({ title, prompt: includePrompt ? notes : undefined, workflow }); }}>
        <Input label="Title" value={title} onValueChange={setTitle} />
        <Textarea label="Notes" value={notes} onValueChange={setNotes} />
        <Checkbox label="Use notes as prompt" checked={includePrompt} onCheckedChange={setIncludePrompt} />
        <Select label="Workflow" value={workflow} onValueChange={setWorkflow} options={workflows.workflows.map((item) => ({ value: item.name, label: item.name }))} />
        <Button type="submit" disabled={create.pending}>Create</Button>
      </Form>
      {save.error && <p>{save.error}</p>}
      <Progress label="Open tasks" value={0} max={1} />
      <EmptyState title="Quick work" />
      <ListItem>Saved input stays with this card.</ListItem>
      <StatusFrame>{(status) => <Badge>{status.stateLabel}</Badge>}</StatusFrame>
      <TasksFrame>{({ tasks, openTask }) => (
        <Columns>
          <Column title="Tasks" count={tasks.length}>
            {tasks.map((task) => (
              <TaskRow key={task.id} task={task} onOpen={openTask}>
                <Button disabled={move.pending} onClick={() => { void move.run({ taskId: task.id, step: task.stepName }); }}>Move</Button>
              </TaskRow>
            ))}
          </Column>
        </Columns>
      )}</TasksFrame>
    </Stack>
  );
}
`
	htmlTagsView := `export default function RichTextCard() {
  return (
    <Stack>
      <h3 className="title">Heading 3</h3>
      <h4 className="subtitle">Heading 4</h4>
      <p>
        <strong>Bold</strong> <em>italic</em> <small>small</small> <code>code</code>
        <br />
        <time dateTime="2027-01-01T00:00:00Z">Today</time>
      </p>
      <hr />
      <ul className="list"><li>One</li></ul>
      <ol className="list"><li>First</li></ol>
    </Stack>
  );
}
`
	untypedEmptySavedList := `export default function DecisionLog() {
  const [entries, setEntries, saved] = useSaved("decisions.entries", []);
  const visible = entries.filter((entry) => entry.date.length > 0);
  const add = () => {
    setEntries((previous) => [...previous, { id: 1, date: "2027-01-01", decision: "Ship", reason: "Ready" }]);
  };
  return <Card><Button onClick={add}>{visible.length} {saved.error}</Button></Card>;
}
`
	typedEmptySavedList := `export default function DecisionLog() {
  type Entry = { id: number; date: string; decision: string; reason: string };
  const [entries, setEntries, saved] = useSaved<Entry[]>("decisions.entries", []);
  const visible = entries.filter((entry) => entry.date.length > 0);
  const add = () => {
    setEntries((previous) => [...previous, { id: 1, date: "2027-01-01", decision: "Ship", reason: "Ready" }]);
  };
  return <Card><Button onClick={add}>{visible.length} {saved.error}</Button></Card>;
}
`
	focusTimerCard := `export default function FocusTimer() {
  const [running, setRunning] = useState(false);
  const [secondsLeft, setSecondsLeft] = useState(1500);
  const [sessions, setSessions, saved] = useSaved<number>("focus.sessions", 0);
  const now = useNow(1000);
  useInterval(() => {
    setSecondsLeft((previous) => {
      if (previous <= 1) {
        setRunning(false);
        setSessions((count) => count + 1);
        return 1500;
      }
      return previous - 1;
    });
  }, running ? 1000 : null);
  const mins = Math.floor(secondsLeft / 60);
  const secs = String(secondsLeft % 60).padStart(2, "0");
  return (
    <Card>
      <CardHeader>
        <CardTitle>Focus timer</CardTitle>
      </CardHeader>
      <CardContent>
        <Stack>
          <p>{mins}:{secs}</p>
          <p>Completed: {sessions}</p>
          <p>Now: {now}</p>
          {saved.error ? <p role="alert">{saved.error}</p> : null}
          <Row>
            <Button onClick={() => setRunning((on) => !on)}>{running ? "Pause" : "Start"}</Button>
            <Button variant="outline" onClick={() => { setRunning(false); setSecondsLeft(1500); }}>Reset</Button>
          </Row>
        </Stack>
      </CardContent>
    </Card>
  );
}
`
	dateFormCard := `export default function LaunchDate() {
  const [date, setDate] = useSaved<string>("launch.date", "2027-03-15");
  const [savedDate, setSavedDate] = useState(date);
  return (
    <Card>
      <CardContent>
        <Form onSubmit={() => setSavedDate(date)}>
          <Input label="Launch date" type="date" value={date} onValueChange={setDate} />
          <Button type="submit">Save</Button>
        </Form>
        <p>{savedDate}</p>
      </CardContent>
    </Card>
  );
}
`
	rawSetInterval := `export default function BadTimer() {
  setInterval(() => {}, 1000);
  return <Card>Bad</Card>;
}
`
	rawSetTimeout := `export default function BadDelay() {
  setTimeout(() => {}, 1000);
  return <Card>Bad</Card>;
}
`
	rawWindowTimer := `export default function BadWindow() {
  window.setInterval(() => {}, 1000);
  return <Card>Bad</Card>;
}
`
	topLevelHabitView := `type Habit = { id: string; name: string; days: string[] };
interface HabitState { habits: Habit[]; nextId: number }
const DEFAULT_HABIT = "Reading";
function countDays(days: string[]) {
  return days.length;
}
export default function HabitTracker() {
  const [state] = useSaved<HabitState>("habits.state", { habits: [{ id: "1", name: DEFAULT_HABIT, days: [] }], nextId: 2 });
  return <Card>{state.habits.map((h) => <p key={h.id}>{h.name}: {countDays(h.days)}</p>)}</Card>;
}
`
	exportCard := `export default function ExportCard() {
  const [rows] = useSaved<{ name: string; note: string }[]>("rows", [
    { name: "Rent", note: "=SUM(A1:A2)" },
  ]);
  const download = useDownload();
  const exportCsv = () => {
    const csv = ["name,note", ...rows.map((r) => r.name + "," + r.note)].join("\n");
    void download.run({ filename: "budget.csv", content: csv, mime: "text/csv" });
  };
  const exportJson = () => {
    void download.run({ filename: "budget.json", content: JSON.stringify(rows, null, 2), mime: "application/json" });
  };
  const exportText = () => {
    void download.run({ filename: "budget.txt", content: rows.map((r) => r.name).join("\n") });
  };
  return (
    <Card>
      <CardContent>
        <Stack>
          <Row>
            <Button onClick={exportCsv} disabled={download.pending}>CSV</Button>
            <Button variant="outline" onClick={exportJson} disabled={download.pending}>JSON</Button>
            <Button variant="outline" onClick={exportText} disabled={download.pending}>Text</Button>
          </Row>
          {download.error ? <p role="alert">{download.error}</p> : null}
        </Stack>
      </CardContent>
    </Card>
  );
}
`
	badDownloadMime := `export default function BadMime() {
  const download = useDownload();
  return <Card><Button onClick={() => { void download.run({ filename: "a.html", content: "<b>x</b>", mime: "text/html" }); }}>Export</Button></Card>;
}
`
	return []realRecipeCase{
		{"valid", "status", starter, true, "", "", false},
		{"wrong prop", "status", replaceSourceOnce(t, starter, `<Badge variant="secondary">`, `<Badge variant="loud">`), false, "type", "TS", false},
		{"no required frame", "status", "export default function PlainCard() { return <Card>Hello</Card>; }", true, "", "", false},
		{"broken syntax", "status", replaceSourceOnce(t, starter, "{status.agentLabel}", "{status.agentLabel"), false, "syntax", "TS1", false},
		{"style rejected", "status", replaceSourceOnce(t, starter, "<Row>", `<Row style={{ color: "red" }}>`), false, "type", "TS", false},
		{"className rejected", "status", replaceSourceOnce(t, starter, "<Row>", `<Row className="x">`), false, "type", "TS", false},
		{"import rejected", "status", "import x from \"fs\";\n" + starter, false, "", "TS", false},
		{"tasks starter", "tasks", tasksStarter, true, "", "", false},
		{"board starter", "board", board, true, "", "", false},
		{"to-do starter", "todo", string(recipeRegistry[draftRecipeTodo].starter), true, "", "", false},
		{"notes starter", "notes", string(recipeRegistry[draftRecipeNotes].starter), true, "", "", false},
		{"summary starter", "summary", string(recipeRegistry[draftRecipeSummary].starter), true, "", "", false},
		{"standup starter", "standup", string(recipeRegistry[draftRecipeStandup].starter), true, "", "", false},
		{"all building blocks", "todo", allBuildingBlocks, true, "", "", false},
		{"tasks row className", "board", boardWithClassName, false, "type", "TS", true},
		{"combined frames", "tasks", combinedFrames, true, "", "", false},
		{"rich html tags", "status", htmlTagsView, true, "", "", false},
		{"strong forbidden onClick", "status", "export default function Bad() { return <strong onClick={() => {}}>x</strong>; }", false, "type", "TS", false},
		{"time forbidden href", "status", `export default function Bad() { return <time href="https://example.com">x</time>; }`, false, "type", "TS", false},
		{"p forbidden dangerouslySetInnerHTML", "status", `export default function Bad() { return <p dangerouslySetInnerHTML={{ __html: "" }} />; }`, false, "type", "TS", false},
		{"untyped empty useSaved list", "status", untypedEmptySavedList, false, "type", "TS2339", true},
		{"typed empty useSaved list", "status", typedEmptySavedList, true, "", "", false},
		{"focus timer card", "status", focusTimerCard, true, "", "", false},
		{"date input form", "status", dateFormCard, true, "", "", false},
		{"raw setInterval rejected", "status", rawSetInterval, false, "type", "TS", true},
		{"raw setTimeout rejected", "status", rawSetTimeout, false, "type", "TS", true},
		{"raw window timer rejected", "status", rawWindowTimer, false, "type", "TS", true},
		{"export card", "status", exportCard, true, "", "", false},
		{"export html mime rejected", "status", badDownloadMime, false, "type", "TS", true},
		{"nbsp regex attack", "status", "export default function Evil() {\n  const a = \u00A0/'/; const b = \"'\\\"\";\n  return <Card>{String(a)}{b}</Card>;\n}\n", false, "", "", false},
		{"top-level helpers and types", "status", topLevelHabitView, true, "", "", false},
	}
}

func replaceSourceOnce(t *testing.T, source, needle, replacement string) string {
	t.Helper()
	updated := strings.Replace(source, needle, replacement, 1)
	if updated == source {
		t.Fatalf("source replacement for %q changed nothing", needle)
	}
	return updated
}

type realRecipeCase struct {
	name       string
	recipe     string
	source     string
	ok         bool
	phase      string
	codePrefix string
	located    bool
}

func assertRealSuccess(t *testing.T, name string, result CheckResult) {
	t.Helper()
	if len(result.Module) == 0 || result.Digest == "" {
		t.Fatalf("%s: missing module", name)
	}
}

func assertRealFailure(t *testing.T, tc realRecipeCase, result CheckResult) {
	t.Helper()
	first := firstDiagnostic(result.Diagnostics)
	if tc.phase != "" && first.Phase != tc.phase {
		t.Fatalf("%s: phase = %s, want %s (%+v)", tc.name, first.Phase, tc.phase, result.Diagnostics)
	}
	if tc.codePrefix != "" && !strings.HasPrefix(first.Code, tc.codePrefix) {
		t.Fatalf("%s: code = %s, want prefix %s (%+v)", tc.name, first.Code, tc.codePrefix, result.Diagnostics)
	}
	if len(result.Module) != 0 || result.Digest != "" {
		t.Fatalf("%s: failure must not emit a module", tc.name)
	}
}
