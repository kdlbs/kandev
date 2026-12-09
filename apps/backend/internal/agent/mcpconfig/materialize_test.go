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
			for _, executable := range []string{"", managedPackageCommand} {
				_, args, err := ManagedPackageCommand(MCPServerConfiguration{
					PackageType: "npm", PackageName: "@example/mcp-server", PackageVersion: "1.2.3",
					PackageExecutable: executable, PackageRuntimeArguments: tc.runtimeArguments, PackageArguments: []string{"--stdio"},
				})
				if err != nil || !reflect.DeepEqual(args, tc.want) {
					t.Fatalf("executable %q: managed command args = %#v, %v; want %#v", executable, args, err, tc.want)
				}
			}
		})
	}
}
