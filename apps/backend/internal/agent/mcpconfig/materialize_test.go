package mcpconfig

import (
	"reflect"
	"testing"
)

func TestManagedPackageCommandUsesScopedPackageExecutableAndArguments(t *testing.T) {
	command, args, err := ManagedPackageCommand(MCPServerConfiguration{
		PackageType:             "npm",
		PackageName:             "@example/mcp-server",
		PackageVersion:          "1.2.3",
		PackageRegistry:         "https://registry.example.test",
		PackageExecutable:       "mcp-server",
		PackageRuntimeArguments: []string{"--runtime-flag"},
		PackageArguments:        []string{"--stdio"},
	})
	if err != nil {
		t.Fatalf("ManagedPackageCommand: %v", err)
	}
	wantArgs := []string{
		"--yes", "--package", "@example/mcp-server@1.2.3",
		"--registry", "https://registry.example.test", "--runtime-flag",
		"mcp-server", "--stdio",
	}
	if command != managedPackageCommand || !reflect.DeepEqual(args, wantArgs) {
		t.Fatalf("managed command = %q %#v, want %q %#v", command, args, managedPackageCommand, wantArgs)
	}
}

func TestManagedPackageCommandWithoutExecutableRunsPackageBinary(t *testing.T) {
	const spec = "@example/mcp-server@1.2.3"
	for _, tc := range []struct {
		name             string
		runtimeArguments []string
		want             []string
	}{
		{"no runtime arguments", nil, []string{"--yes", spec, "--stdio"}},
		{"non-package option", []string{"-prefer-offline"}, []string{"--yes", "-prefer-offline", spec, "--stdio"}},
		{"--package", []string{"--package", "helper@1.0.0"}, []string{"--yes", "--package", spec, "--package", "helper@1.0.0", "mcp-server", "--stdio"}},
		{"--package=", []string{"--package=helper@1.0.0"}, []string{"--yes", "--package", spec, "--package=helper@1.0.0", "mcp-server", "--stdio"}},
		{"-p", []string{"-p", "helper@1.0.0"}, []string{"--yes", "--package", spec, "-p", "helper@1.0.0", "mcp-server", "--stdio"}},
		{"-p=", []string{"-p=helper@1.0.0"}, []string{"--yes", "--package", spec, "-p=helper@1.0.0", "mcp-server", "--stdio"}},
		{"--p=", []string{"--p=helper@1.0.0"}, []string{"--yes", "--package", spec, "--p=helper@1.0.0", "mcp-server", "--stdio"}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			_, args, err := ManagedPackageCommand(MCPServerConfiguration{
				PackageType: "npm", PackageName: "@example/mcp-server", PackageVersion: "1.2.3",
				PackageRuntimeArguments: tc.runtimeArguments, PackageArguments: []string{"--stdio"},
			})
			if err != nil || !reflect.DeepEqual(args, tc.want) {
				t.Fatalf("managed command args = %#v, %v; want %#v", args, err, tc.want)
			}
		})
	}
}

func TestAddsPackagesRespectsNPMOptionBoundaries(t *testing.T) {
	for _, tc := range []struct {
		name string
		args []string
		want bool
	}{
		{"package-like cache path", []string{"--cache", "--package=helper@1.0.0"}, false},
		{"package flag after cache path", []string{"--cache", "my-cache", "--package=helper@1.0.0"}, true},
		{"package flag after terminator", []string{"--", "--package=helper@1.0.0"}, false},
		{"terminator after cache option", []string{"--cache", "--", "--package=helper@1.0.0"}, false},
		{"tag leaves subsequent package flag intact", []string{"--tag", "--package=helper@1.0.0"}, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if got := addsPackages(tc.args); got != tc.want {
				t.Fatalf("addsPackages(%q) = %t, want %t", tc.args, got, tc.want)
			}
		})
	}
}

// @covers AC-AGENTS-WORKSPACE-MCP-CONFIGURATION-002.9
func TestServerForDefinitionPreservesManagedPackageExecutableBySource(t *testing.T) {
	const spec = "@example/mcp-server@1.2.3"
	for _, tc := range []struct {
		name       string
		source     DefinitionSource
		executable string
		hint       string
		want       []string
	}{
		{
			name: "legacy Registry npx", source: DefinitionSourceRegistry, executable: "npx",
			want: []string{"--yes", spec},
		},
		{
			name: "Registry runtime hint", source: DefinitionSourceRegistry, hint: "npx",
			want: []string{"--yes", spec},
		},
		{
			name: "explicit custom npx", source: DefinitionSourceCustom, executable: "npx", hint: "other",
			want: []string{"--yes", "--package", spec, "npx"},
		},
		{
			name: "custom runtime hint fallback", source: DefinitionSourceCustom, hint: " mcp-server ",
			want: []string{"--yes", "--package", spec, "mcp-server"},
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			server, err := serverForDefinition(&MCPServerDefinition{
				Source: tc.source, ExecutionMode: ExecutionModeManagedPackage, Transport: ServerTypeStdio,
				Configuration: MCPServerConfiguration{
					PackageType: "npm", PackageName: "@example/mcp-server", PackageVersion: "1.2.3",
					PackageExecutable: tc.executable, Options: map[string]any{"runtime_hint": tc.hint},
				},
			})
			if err != nil || server.Command != managedPackageCommand || !reflect.DeepEqual(server.Args, tc.want) {
				t.Fatalf("managed command = %q %#v, %v; want %q %#v", server.Command, server.Args, err, managedPackageCommand, tc.want)
			}
		})
	}
}
