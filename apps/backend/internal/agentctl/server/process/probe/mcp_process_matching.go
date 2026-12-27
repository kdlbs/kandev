package probe

import (
	"path/filepath"
	"strings"
)

const (
	npxProgramName        = "npx"
	npmProgramName        = "npm"
	npmExecSubcommandName = "exec"
)

func matchConfiguredMCPProcess(args []string, mcpCommands []MCPCommand) (exact, programOnly bool) {
	if len(args) == 0 {
		return false, false
	}
	args = expandNpmProcessTitle(args)
	processName := filepath.Base(args[0])
	if exact, uncertain := matchConfiguredNpxProcess(args, mcpCommands); exact {
		return true, false
	} else {
		programOnly = uncertain
	}
	for _, command := range mcpCommands {
		exact, possible := matchConfiguredDirectMCPProcess(args, processName, command)
		if exact {
			return true, false
		}
		programOnly = programOnly || possible
	}
	return false, programOnly
}

func matchConfiguredNpxProcess(args []string, commands []MCPCommand) (exact, programOnly bool) {
	for _, command := range commands {
		if isExactMCPCommand(args, command) || npxLauncherMatches(args, command) {
			return true, false
		}
		if npxLauncherMayMatch(args, command) ||
			npxLauncherProgramMatches(args, command) ||
			matchesNpxCacheExecutable(args, command) ||
			(isNpxCacheProcess(args) && hasConfiguredNpxMCPCommand(commands)) ||
			mayBeInterpreterLaunchedCommand(args, command) {
			programOnly = true
		}
	}
	return false, programOnly
}

func matchConfiguredDirectMCPProcess(
	args []string,
	processName string,
	command MCPCommand,
) (exact, programOnly bool) {
	commandName := filepath.Base(strings.TrimSpace(command.Command))
	if commandName == "" || processName != commandName || isNpxCommand(command.Command) {
		return false, false
	}
	if len(args)-1 != len(command.Args) {
		return false, true
	}
	for index, argument := range command.Args {
		if args[index+1] != argument {
			return false, true
		}
	}
	return true, false
}

func isExactMCPCommand(args []string, command MCPCommand) bool {
	commandName := filepath.Base(strings.TrimSpace(command.Command))
	if commandName == "" {
		return false
	}
	if filepath.Base(args[0]) == commandName {
		return equalCommandArguments(args[1:], command.Args)
	}
	if len(args) > 1 && strings.TrimSpace(args[1]) == strings.TrimSpace(command.Command) {
		return equalCommandArguments(args[2:], command.Args)
	}
	return false
}

func mayBeInterpreterLaunchedCommand(args []string, command MCPCommand) bool {
	if len(args) < 2 {
		return false
	}
	commandName := filepath.Base(strings.TrimSpace(command.Command))
	return commandName != "" &&
		filepath.Base(args[1]) == commandName &&
		strings.TrimSpace(args[1]) != strings.TrimSpace(command.Command)
}

func equalCommandArguments(actual, expected []string) bool {
	if len(actual) != len(expected) {
		return false
	}
	for index := range expected {
		if actual[index] != expected[index] {
			return false
		}
	}
	return true
}

func expandNpmProcessTitle(args []string) []string {
	if len(args) == 0 ||
		args[0] != npmProgramName+" "+npmExecSubcommandName && args[0] != npmProgramName+" x" &&
			!strings.HasPrefix(args[0], npmProgramName+" "+npmExecSubcommandName+" ") &&
			!strings.HasPrefix(args[0], npmProgramName+" x ") {
		return args
	}
	tokens := strings.Fields(args[0])
	for _, arg := range args[1:] {
		if arg != "" {
			tokens = append(tokens, arg)
		}
	}
	return tokens
}

func isNpxCommand(command string) bool {
	base := filepath.Base(strings.TrimSpace(command))
	return base == npxProgramName || base == npxProgramName+".cmd"
}

func npxLauncherMatches(args []string, command MCPCommand) bool {
	configuredPackage, configuredArgs, configured := configuredNpxInvocation(command)
	if !configured || len(args) == 0 {
		return false
	}
	processPackage, processArgs, process := processNpxInvocation(args)
	if !process || processPackage != configuredPackage {
		return false
	}
	return equalCommandArguments(processArgs, configuredArgs)
}

func npxLauncherMayMatch(args []string, command MCPCommand) bool {
	configuredPackage, _, configured := configuredNpxInvocation(command)
	if !configured || len(args) == 0 {
		return false
	}
	processPackage, _, process := processNpxInvocation(args)
	return process && processPackage == configuredPackage
}

func npxLauncherProgramMatches(args []string, command MCPCommand) bool {
	if _, _, configured := configuredNpxInvocation(command); !configured || len(args) == 0 {
		return false
	}
	switch filepath.Base(args[0]) {
	case npxProgramName, npxProgramName + ".cmd":
		return true
	case npmProgramName, npmProgramName + ".cmd":
		return len(args) == 1 || len(args) > 1 &&
			(args[1] == npmExecSubcommandName || args[1] == "x")
	default:
		return len(args) > 1 && isNpxLauncherScript(args[1])
	}
}

func configuredNpxInvocation(command MCPCommand) (string, []string, bool) {
	commandName := filepath.Base(strings.TrimSpace(command.Command))
	switch commandName {
	case npxProgramName, npxProgramName + ".cmd":
		return parseNpxArguments(command.Args)
	case npmProgramName, npmProgramName + ".cmd":
		if len(command.Args) < 2 ||
			command.Args[0] != npmExecSubcommandName && command.Args[0] != "x" {
			return "", nil, false
		}
		return parseNpxArguments(command.Args[1:])
	default:
		return "", nil, false
	}
}

func processNpxInvocation(args []string) (string, []string, bool) {
	if len(args) == 0 {
		return "", nil, false
	}
	switch filepath.Base(args[0]) {
	case npxProgramName, npxProgramName + ".cmd":
		return parseNpxArguments(args[1:])
	case npmProgramName, npmProgramName + ".cmd":
		if len(args) < 3 || args[1] != npmExecSubcommandName && args[1] != "x" {
			return "", nil, false
		}
		return parseNpxArguments(args[2:])
	default:
		if len(args) < 2 || !isNpxLauncherScript(args[1]) {
			return "", nil, false
		}
		return parseNpxArguments(args[2:])
	}
}

func isNpxLauncherScript(script string) bool {
	name := filepath.Base(script)
	return name == "npx" || name == "npx-cli.js" || name == "npx-cli"
}

func parseNpxArguments(args []string) (string, []string, bool) {
	packageIndex := 0
	for packageIndex < len(args) {
		if args[packageIndex] != "-y" && args[packageIndex] != "--yes" && args[packageIndex] != "--" {
			break
		}
		packageIndex++
	}
	if packageIndex >= len(args) || args[packageIndex] == "" {
		return "", nil, false
	}
	packageArgs := args[packageIndex+1:]
	if len(packageArgs) > 0 && packageArgs[0] == "--" {
		packageArgs = packageArgs[1:]
	}
	return args[packageIndex], packageArgs, true
}

func matchesNpxCacheExecutable(args []string, command MCPCommand) bool {
	packageName, _, configured := configuredNpxInvocation(command)
	if !configured || !isNpxCacheProcess(args) {
		return false
	}
	script := strings.ReplaceAll(args[1], "\\", "/")
	executableName := filepath.Base(script)
	expectedName := npxPackageBinaryName(packageName)
	return executableName == expectedName
}

func isNpxCacheProcess(args []string) bool {
	if len(args) < 2 || filepath.Base(args[0]) != "node" {
		return false
	}
	script := strings.ReplaceAll(args[1], "\\", "/")
	return strings.Contains(script, "/node_modules/.bin/") &&
		(strings.Contains(script, "/_npx/") || strings.Contains(script, "/.npm/_npx/"))
}

func hasConfiguredNpxMCPCommand(commands []MCPCommand) bool {
	for _, command := range commands {
		if _, _, configured := configuredNpxInvocation(command); configured {
			return true
		}
	}
	return false
}

func npxPackageBinaryName(packageName string) string {
	packageName = strings.TrimSpace(packageName)
	if versionAt := strings.LastIndex(packageName, "@"); versionAt > strings.LastIndex(packageName, "/") {
		packageName = packageName[:versionAt]
	}
	return filepath.Base(packageName)
}
