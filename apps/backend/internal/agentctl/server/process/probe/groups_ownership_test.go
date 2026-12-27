//go:build unix

package probe

import (
	"fmt"
	"testing"
	"time"
)

type turnProcessGroupFixtureReader struct {
	fakeProcessTableReader
	sessionIDs      map[int]string
	providerIDs     map[int]string
	providerErrors  map[int]error
	startTimeDatums map[int]int64
	commands        map[int][]string
}

func (r *turnProcessGroupFixtureReader) HasSessionID(pid int, sessionID string) (bool, error) {
	return r.sessionIDs[pid] == sessionID, nil
}

func (r *turnProcessGroupFixtureReader) HasProviderWorkloadID(pid int, owner string) (bool, error) {
	if err := r.providerErrors[pid]; err != nil {
		return false, err
	}
	return r.providerIDs[pid] == owner, nil
}

func (r *turnProcessGroupFixtureReader) StartTimeDatum(pid int) (int64, error) {
	datum, ok := r.startTimeDatums[pid]
	if !ok {
		return 0, fmt.Errorf("start-time datum missing for pid %d", pid)
	}
	return datum, nil
}

func (r *turnProcessGroupFixtureReader) ReadCommandLine(pid int) ([]string, error) {
	command, ok := r.commands[pid]
	if !ok {
		return nil, fmt.Errorf("command missing for pid %d", pid)
	}
	return command, nil
}

func TestListTurnProcessGroups_UsesAgentMarkerForDetachedOwnership(t *testing.T) {
	turnStartedAt := time.Unix(1000, 0)
	reader := &turnProcessGroupFixtureReader{
		fakeProcessTableReader: fakeProcessTableReader{
			resolution: time.Millisecond,
			table: []processInfo{
				{PID: 100, PPID: 1, PGID: 100, StartTime: time.Unix(0, 0), StartTimeDatum: 10},
				{PID: 200, PPID: 1, PGID: 200, StartTime: turnStartedAt.Add(time.Second), StartTimeDatum: 20, Name: "fish"},
				{PID: 300, PPID: 1, PGID: 300, StartTime: turnStartedAt.Add(2 * time.Second), StartTimeDatum: 30, Name: "sleep"},
				{PID: 400, PPID: 100, PGID: 100, StartTime: turnStartedAt.Add(3 * time.Second), StartTimeDatum: 40, Name: "fish"},
				{PID: 500, PPID: 100, PGID: 500, StartTime: turnStartedAt.Add(4 * time.Second), StartTimeDatum: 50, Name: "node"},
				{PID: 600, PPID: 1, PGID: 600, StartTime: turnStartedAt.Add(-time.Second), StartTimeDatum: 60, Name: "sleep"},
			},
		},
		sessionIDs: map[int]string{
			200: "session-1",
			300: "session-1",
		},
		providerIDs: map[int]string{
			300: "agent-manager-1",
			500: "agent-manager-1",
			600: "agent-manager-1",
		},
		startTimeDatums: map[int]int64{
			200: 20,
			300: 30,
			500: 50,
			600: 60,
		},
		commands: map[int][]string{
			200: {"fish", "-c", "/tmp/terminal-shell"},
			300: {"sleep", "32"},
			500: {"node", "/tmp/mcp-server.js"},
		},
	}
	for pid, wantOwner := range map[int]bool{200: false, 300: true} {
		matchesSession, err := reader.HasSessionID(pid, "session-1")
		if err != nil || !matchesSession {
			t.Fatalf("pid %d session ownership = %v, %v; want session-1", pid, matchesSession, err)
		}
		matchesOwner, err := reader.HasProviderWorkloadID(pid, "agent-manager-1")
		if err != nil || matchesOwner != wantOwner {
			t.Fatalf("pid %d agent ownership = %v, %v; want %v", pid, matchesOwner, err, wantOwner)
		}
	}

	inventory, err := collectTurnProcessGroupInventory(
		reader,
		reader,
		reader.table,
		100,
		0,
		999,
		turnStartedAt,
		"agent-manager-1",
		[]MCPCommand{{Command: "node", Args: []string{"/tmp/mcp-server.js"}}},
		nil,
	)
	if err != nil {
		t.Fatalf("list turn process groups: %v", err)
	}
	groups := inventory.Groups
	if len(groups) != 1 {
		t.Fatalf("groups = %+v, want only the detached agent-owned sleep group", groups)
	}
	if groups[0].LeaderPID != 300 || groups[0].Commands[0][0] != "sleep" {
		t.Fatalf("group = %+v, want detached agent-owned sleep pid 300", groups[0])
	}
	if !inventory.Complete {
		t.Fatal("complete process inventory was marked incomplete")
	}
}

func TestListTurnProcessGroupsSkipsUnreadableMarkerAndReportsIncomplete(t *testing.T) {
	turnStartedAt := time.Unix(1000, 0)
	reader := &turnProcessGroupFixtureReader{
		fakeProcessTableReader: fakeProcessTableReader{
			resolution: time.Millisecond,
			table: []processInfo{
				{PID: 100, PPID: 1, PGID: 100, StartTime: time.Unix(0, 0), StartTimeDatum: 10},
				{PID: 200, PPID: 1, PGID: 200, StartTime: turnStartedAt.Add(time.Second), StartTimeDatum: 20},
				{PID: 300, PPID: 100, PGID: 300, StartTime: turnStartedAt.Add(2 * time.Second), StartTimeDatum: 30},
			},
		},
		providerErrors: map[int]error{
			200: fmt.Errorf("permission denied"),
		},
		startTimeDatums: map[int]int64{100: 10, 200: 20, 300: 30},
		commands: map[int][]string{
			200: {"fish", "-c", "terminal"},
			300: {"sleep", "34"},
		},
	}
	inventory, err := collectTurnProcessGroupInventory(
		reader, reader, reader.table, 100, 100, 999, turnStartedAt,
		"agent-manager-1", nil, nil,
	)
	if err != nil {
		t.Fatalf("list process groups: %v", err)
	}
	if inventory.Complete {
		t.Fatal("unreadable marker was reported as a complete inventory")
	}
	if len(inventory.Groups) != 1 || inventory.Groups[0].LeaderPID != 300 {
		t.Fatalf("groups = %+v, want only the descendant group", inventory.Groups)
	}
}

func TestListTurnProcessGroupsMarksProgramOnlyMCPMatchIncomplete(t *testing.T) {
	turnStartedAt := time.Unix(1000, 0)
	reader := &turnProcessGroupFixtureReader{
		fakeProcessTableReader: fakeProcessTableReader{
			resolution: time.Millisecond,
			table: []processInfo{
				{PID: 100, PPID: 1, PGID: 100, StartTime: time.Unix(0, 0), StartTimeDatum: 10},
				{PID: 200, PPID: 100, PGID: 200, StartTime: turnStartedAt.Add(time.Second), StartTimeDatum: 20},
			},
		},
		startTimeDatums: map[int]int64{100: 10, 200: 20},
		commands: map[int][]string{
			200: {"node", "build.js"},
		},
	}
	inventory, err := collectTurnProcessGroupInventory(
		reader,
		reader,
		reader.table,
		100,
		100,
		999,
		turnStartedAt,
		"agent-manager-1",
		[]MCPCommand{{Command: "node", Args: []string{"mcp-server.js"}}},
		nil,
	)
	if err != nil {
		t.Fatalf("list process groups: %v", err)
	}
	if inventory.Complete {
		t.Fatal("program-only MCP match was reported as a complete inventory")
	}
	if len(inventory.Groups) != 0 {
		t.Fatalf("groups = %+v, want ambiguous node group omitted", inventory.Groups)
	}
}

func TestMatchConfiguredMCPProcessRequiresCommandAndArguments(t *testing.T) {
	configured := []MCPCommand{{Command: "/usr/bin/node", Args: []string{"server.js", "--stdio"}}}
	for _, testCase := range []struct {
		name            string
		args            []string
		wantExact       bool
		wantProgramOnly bool
	}{
		{
			name:      "exact configured command",
			args:      []string{"node", "server.js", "--stdio"},
			wantExact: true,
		},
		{
			name:            "same program with unrelated arguments",
			args:            []string{"node", "build.js"},
			wantProgramOnly: true,
		},
		{
			name: "unrelated program",
			args: []string{"python", "server.js", "--stdio"},
		},
	} {
		t.Run(testCase.name, func(t *testing.T) {
			exact, programOnly := matchConfiguredMCPProcess(testCase.args, configured)
			if exact != testCase.wantExact || programOnly != testCase.wantProgramOnly {
				t.Fatalf("matchConfiguredMCPProcess(%q) = (%v, %v), want (%v, %v)",
					testCase.args, exact, programOnly, testCase.wantExact, testCase.wantProgramOnly)
			}
		})
	}
}

// @covers AC-AGENTS-WAKEUP-HOLD-003.3
func TestMatchConfiguredMCPProcessRecognizesNpxLaunchers(t *testing.T) {
	npx := []MCPCommand{{
		Command: "/opt/homebrew/bin/npx",
		Args:    []string{"--yes", "typescript-language-server", "--stdio"},
	}}
	testCases := []struct {
		name            string
		args            []string
		commands        []MCPCommand
		wantExact       bool
		wantProgramOnly bool
	}{
		{
			name: "macOS npm exec title omits yes flag",
			args: []string{
				"npm exec typescript-language-server --stdio", "", "", "", "",
			},
			commands:  npx,
			wantExact: true,
		},
		{
			name:      "macOS npm x title omits yes flag",
			args:      []string{"npm x typescript-language-server --stdio", "", "", ""},
			commands:  npx,
			wantExact: true,
		},
		{
			name: "npm exec configured directly",
			args: []string{"npm", "exec", "typescript-language-server", "--stdio"},
			commands: []MCPCommand{{
				Command: "npm",
				Args:    []string{"exec", "typescript-language-server", "--stdio"},
			}},
			wantExact: true,
		},
		{
			name: "npm x configured directly",
			args: []string{"npm", "x", "typescript-language-server", "--stdio"},
			commands: []MCPCommand{{
				Command: "npm",
				Args:    []string{"x", "typescript-language-server", "--stdio"},
			}},
			wantExact: true,
		},
		{
			name: "node launches configured npx script",
			args: []string{
				"node", "/opt/homebrew/lib/node_modules/npm/bin/npx-cli.js",
				"-y", "typescript-language-server", "--stdio",
			},
			commands:  npx,
			wantExact: true,
		},
		{
			name: "node argv contains configured npx command",
			args: []string{
				"node", "/opt/homebrew/bin/npx", "-y",
				"typescript-language-server", "--stdio",
			},
			commands:  npx,
			wantExact: true,
		},
		{
			name: "node launches configured script",
			args: []string{"node", "/workspace/mcp-server.js", "--stdio"},
			commands: []MCPCommand{{
				Command: "/workspace/mcp-server.js",
				Args:    []string{"--stdio"},
			}},
			wantExact: true,
		},
		{
			name: "python launches configured script",
			args: []string{"python3", "/workspace/mcp-server.py", "--stdio"},
			commands: []MCPCommand{{
				Command: "/workspace/mcp-server.py",
				Args:    []string{"--stdio"},
			}},
			wantExact: true,
		},
		{
			name:            "interpreter launches a same-named script from another path",
			args:            []string{"python3", "/other/mcp-server.py", "--stdio"},
			commands:        []MCPCommand{{Command: "/workspace/mcp-server.py", Args: []string{"--stdio"}}},
			wantProgramOnly: true,
		},
		{
			name: "npm npx package executable",
			args: []string{
				"node",
				"/Users/test/.npm/_npx/abc/node_modules/.bin/typescript-language-server",
				"--stdio",
			},
			commands:        npx,
			wantProgramOnly: true,
		},
		{
			name: "versioned npx package cache executable",
			args: []string{
				"node", "/Users/test/.npm/_npx/abc/node_modules/.bin/typescript-language-server",
				"--stdio",
			},
			commands: []MCPCommand{{
				Command: "npx", Args: []string{"-y", "typescript-language-server@1.2.3", "--stdio"},
			}},
			wantProgramOnly: true,
		},
		{
			name: "scoped package cache executable",
			args: []string{
				"node", "/Users/test/.npm/_npx/abc/node_modules/.bin/server",
			},
			commands: []MCPCommand{{
				Command: "npm", Args: []string{"exec", "@scope/server@latest"},
			}},
			wantProgramOnly: true,
		},
		{
			name: "cache executable with a different package binary name",
			args: []string{
				"node", "/Users/test/.npm/_npx/abc/node_modules/.bin/renamed-server",
			},
			commands: []MCPCommand{{
				Command: "npx", Args: []string{"@scope/package@latest"},
			}},
			wantProgramOnly: true,
		},
		{
			name: "npm npx package executable with unrelated arguments",
			args: []string{
				"node",
				"/Users/test/.npm/_npx/abc/node_modules/.bin/typescript-language-server",
				"--debug",
			},
			commands:        npx,
			wantProgramOnly: true,
		},
		{
			name: "unrelated npx package executable",
			args: []string{
				"node", "/Users/test/.npm/_npx/abc/node_modules/.bin/other-server",
			},
			commands:        npx,
			wantProgramOnly: true,
		},
		{
			name:            "npx launcher with same package and uncertain arguments",
			args:            []string{"npx", "typescript-language-server", "--debug"},
			commands:        npx,
			wantProgramOnly: true,
		},
		{
			name: "server --yes argument is preserved",
			args: []string{"npm exec package --yes", "", ""},
			commands: []MCPCommand{{
				Command: "npx",
				Args:    []string{"-y", "package", "--yes"},
			}},
			wantExact: true,
		},
		{
			name: "missing server --yes argument remains ambiguous",
			args: []string{"npm exec package", "", ""},
			commands: []MCPCommand{{
				Command: "npx",
				Args:    []string{"-y", "package", "--yes"},
			}},
			wantProgramOnly: true,
		},
		{
			name:            "npx title without a package is ambiguous",
			args:            []string{"npx"},
			commands:        npx,
			wantProgramOnly: true,
		},
		{
			name:            "npm exec title without a package is ambiguous",
			args:            []string{"npm exec", "", ""},
			commands:        npx,
			wantProgramOnly: true,
		},
		{
			name:            "interpreter-launched npx without a package is ambiguous",
			args:            []string{"node", "/opt/homebrew/bin/npx", "-y"},
			commands:        npx,
			wantProgramOnly: true,
		},
	}

	for _, testCase := range testCases {
		t.Run(testCase.name, func(t *testing.T) {
			exact, programOnly := matchConfiguredMCPProcess(testCase.args, testCase.commands)
			if exact != testCase.wantExact || programOnly != testCase.wantProgramOnly {
				t.Fatalf("matchConfiguredMCPProcess(%q) = (%v, %v), want (%v, %v)",
					testCase.args, exact, programOnly, testCase.wantExact, testCase.wantProgramOnly)
			}
		})
	}
}

func TestMatchesNpxCacheExecutableStripsVersionAndScope(t *testing.T) {
	tests := []struct {
		name    string
		command MCPCommand
		args    []string
		want    bool
	}{
		{
			name:    "unscoped version",
			command: MCPCommand{Command: "npx", Args: []string{"pkg@1.2.3"}},
			args:    []string{"node", "/home/user/.npm/_npx/hash/node_modules/.bin/pkg"},
			want:    true,
		},
		{
			name:    "scoped dist tag",
			command: MCPCommand{Command: "npm", Args: []string{"exec", "@scope/pkg@latest"}},
			args:    []string{"node", "/home/user/.npm/_npx/hash/node_modules/.bin/pkg"},
			want:    true,
		},
		{
			name:    "different binary name",
			command: MCPCommand{Command: "npx", Args: []string{"@scope/pkg@latest"}},
			args:    []string{"node", "/home/user/.npm/_npx/hash/node_modules/.bin/other"},
			want:    false,
		},
	}
	for _, testCase := range tests {
		t.Run(testCase.name, func(t *testing.T) {
			if got := matchesNpxCacheExecutable(testCase.args, testCase.command); got != testCase.want {
				t.Fatalf("matchesNpxCacheExecutable(%q, %+v) = %t, want %t",
					testCase.args, testCase.command, got, testCase.want)
			}
		})
	}
}

func TestListTurnProcessGroupsExcludesSeparateGroupDescendantOfMCPLauncher(t *testing.T) {
	turnStartedAt := time.Unix(1000, 0)
	reader := &turnProcessGroupFixtureReader{
		fakeProcessTableReader: fakeProcessTableReader{
			resolution: time.Millisecond,
			table: []processInfo{
				{PID: 100, PPID: 1, PGID: 100, StartTime: time.Unix(0, 0), StartTimeDatum: 10},
				{PID: 200, PPID: 100, PGID: 200, StartTime: turnStartedAt.Add(time.Second), StartTimeDatum: 20},
				{PID: 300, PPID: 200, PGID: 300, StartTime: turnStartedAt.Add(2 * time.Second), StartTimeDatum: 30},
			},
		},
		startTimeDatums: map[int]int64{100: 10, 200: 20, 300: 30},
		commands: map[int][]string{
			200: {"npx", "--yes", "mcp-package"},
			300: {"node", "server.js"},
		},
	}
	inventory, err := collectTurnProcessGroupInventory(
		reader,
		reader,
		reader.table,
		100,
		100,
		999,
		turnStartedAt,
		"",
		[]MCPCommand{{Command: "npx", Args: []string{"--yes", "mcp-package"}}},
		nil,
	)
	if err != nil {
		t.Fatalf("list process groups: %v", err)
	}
	if !inventory.Complete {
		t.Fatal("exact configured MCP launcher made the inventory incomplete")
	}
	if len(inventory.Groups) != 0 {
		t.Fatalf("groups = %+v, want launcher and its separate-group child excluded", inventory.Groups)
	}
}

// @covers AC-AGENTS-WAKEUP-HOLD-003.3
func TestListTurnProcessGroupsExcludesNpxTitleLauncherAndOwnGroupChild(t *testing.T) {
	turnStartedAt := time.Unix(1000, 0)
	reader := &turnProcessGroupFixtureReader{
		fakeProcessTableReader: fakeProcessTableReader{
			resolution: time.Millisecond,
			table: []processInfo{
				{PID: 100, PPID: 1, PGID: 100, StartTime: time.Unix(0, 0), StartTimeDatum: 10},
				{
					PID: 200, PPID: 100, PGID: 100,
					StartTime: turnStartedAt.Add(time.Second), StartTimeDatum: 20,
				},
				{
					PID: 300, PPID: 200, PGID: 300,
					StartTime: turnStartedAt.Add(2 * time.Second), StartTimeDatum: 30,
				},
			},
		},
		startTimeDatums: map[int]int64{100: 10, 200: 20, 300: 30},
		commands: map[int][]string{
			200: {"npm exec typescript-language-server --stdio", "", "", "", ""},
			300: {
				"node",
				"/Users/test/.npm/_npx/abc/node_modules/.bin/typescript-language-server",
				"--stdio",
			},
		},
	}
	inventory, err := collectTurnProcessGroupInventory(
		reader,
		reader,
		reader.table,
		100,
		100,
		999,
		turnStartedAt,
		"",
		[]MCPCommand{{
			Command: "npx",
			Args:    []string{"-y", "typescript-language-server", "--stdio"},
		}},
		nil,
	)
	if err != nil {
		t.Fatalf("list process groups: %v", err)
	}
	if !inventory.Complete {
		t.Fatal("exact npx launcher made the inventory incomplete")
	}
	if len(inventory.Groups) != 0 {
		t.Fatalf("groups = %+v, want the separate-group MCP child excluded", inventory.Groups)
	}
}

// @covers AC-AGENTS-WAKEUP-HOLD-003.3
func TestListTurnProcessGroupsUnreadableMCPAncestorMakesInventoryIncomplete(t *testing.T) {
	turnStartedAt := time.Unix(1000, 0)
	reader := &turnProcessGroupFixtureReader{
		fakeProcessTableReader: fakeProcessTableReader{
			resolution: time.Millisecond,
			table: []processInfo{
				{PID: 100, PPID: 1, PGID: 100, StartTime: time.Unix(0, 0), StartTimeDatum: 10},
				{
					PID: 200, PPID: 100, PGID: 100,
					StartTime: turnStartedAt.Add(time.Second), StartTimeDatum: 20,
				},
				{
					PID: 300, PPID: 200, PGID: 300,
					StartTime: turnStartedAt.Add(2 * time.Second), StartTimeDatum: 30,
				},
			},
		},
		startTimeDatums: map[int]int64{100: 10, 200: 20, 300: 30},
		commands: map[int][]string{
			300: {"node", "server.js"},
		},
	}
	inventory, err := collectTurnProcessGroupInventory(
		reader,
		reader,
		reader.table,
		100,
		100,
		999,
		turnStartedAt,
		"",
		[]MCPCommand{{Command: "npx", Args: []string{"-y", "server-package"}}},
		nil,
	)
	if err != nil {
		t.Fatalf("list process groups: %v", err)
	}
	if inventory.Complete {
		t.Fatal("unreadable MCP ancestor was reported as a complete inventory")
	}
	if len(inventory.Groups) != 0 {
		t.Fatalf("groups = %+v, want the row potentially owned by the unreadable MCP launcher omitted", inventory.Groups)
	}
}

// @covers AC-AGENTS-WAKEUP-HOLD-003.3
func TestListTurnProcessGroupsExcludesReparentedNpxServerAsUnknown(t *testing.T) {
	turnStartedAt := time.Unix(1000, 0)
	reader := &turnProcessGroupFixtureReader{
		fakeProcessTableReader: fakeProcessTableReader{
			resolution: time.Millisecond,
			table: []processInfo{
				{PID: 100, PPID: 1, PGID: 100, StartTime: time.Unix(0, 0), StartTimeDatum: 10},
				{
					PID: 300, PPID: 1, PGID: 300,
					StartTime: turnStartedAt.Add(time.Second), StartTimeDatum: 30,
				},
			},
		},
		providerIDs:     map[int]string{300: "agent-manager-1"},
		startTimeDatums: map[int]int64{100: 10, 300: 30},
		commands: map[int][]string{
			300: {
				"node",
				"/Users/test/.npm/_npx/abc/node_modules/.bin/renamed-mcp-binary",
				"--stdio",
			},
		},
	}
	inventory, err := collectTurnProcessGroupInventory(
		reader,
		reader,
		reader.table,
		100,
		100,
		999,
		turnStartedAt,
		"agent-manager-1",
		[]MCPCommand{{
			Command: "npx",
			Args:    []string{"--yes", "typescript-language-server", "--stdio"},
		}},
		nil,
	)
	if err != nil {
		t.Fatalf("list process groups: %v", err)
	}
	if inventory.Complete {
		t.Fatal("reparented npx server with uncertain MCP identity was reported as complete")
	}
	if len(inventory.Groups) != 0 {
		t.Fatalf("groups = %+v, want reparented npx server excluded", inventory.Groups)
	}
}
