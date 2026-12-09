package mcpconfig

import (
	"fmt"
	"path"
	"strings"
)

const managedPackageCommand = "npx"
const managedPackageTypeNPM = "npm"

// ManagedPackageCommand returns the executor-side stdio command for a pinned
// npm package. The package/version is always exact; the executor owns the
// package cache used by its Node runtime.
func ManagedPackageCommand(configuration MCPServerConfiguration) (string, []string, error) {
	if configuration.PackageType != managedPackageTypeNPM || strings.TrimSpace(configuration.PackageName) == "" || !exactPackageVersion(configuration.PackageVersion) {
		return "", nil, fmt.Errorf("%w: managed packages require an npm name and exact version", ErrMCPInvalidDefinition)
	}
	packageSpec := configuration.PackageName + "@" + configuration.PackageVersion
	executable := strings.TrimSpace(configuration.PackageExecutable)
	if executable == managedPackageCommand {
		// npx launches the package; it is never the package binary.
		executable = ""
	}
	if executable == "" && addsPackages(configuration.PackageRuntimeArguments) {
		executable = path.Base(configuration.PackageName)
	}
	args := []string{"--yes"}
	if executable != "" {
		args = append(args, "--package", packageSpec)
	} else {
		// npx runs the package's own binary: its only bin, or the one named
		// after the unscoped package name.
		executable = packageSpec
	}
	if registry := strings.TrimSpace(configuration.PackageRegistry); registry != "" {
		args = append(args, "--registry", registry)
	}
	args = append(args, configuration.PackageRuntimeArguments...)
	args = append(args, executable)
	args = append(args, configuration.PackageArguments...)
	return managedPackageCommand, args, nil
}

// addsPackages reports whether npx runtime arguments name more packages
// (-p, --package and their = forms). npx then runs the command as given
// instead of inferring a package binary.
func addsPackages(arguments []string) bool {
	for _, argument := range arguments {
		name, _, _ := strings.Cut(strings.TrimLeft(argument, "-"), "=")
		if strings.HasPrefix(argument, "-") && (name == "p" || name == "package") {
			return true
		}
	}
	return false
}
