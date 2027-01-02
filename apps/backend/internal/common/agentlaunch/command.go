// Package agentlaunch names the agentctl subcommand that starts an npm agent
// with a Node.js found outside the task workspace.
package agentlaunch

import "slices"

// Subcommand is the agentctl argument that selects the launcher.
const Subcommand = "agent-launch"

const separator = "--"

// Wrap routes an npx command through the launcher in agentctlPath. Every other
// command is returned unchanged.
func Wrap(agentctlPath string, command []string) []string {
	if len(command) == 0 || command[0] != "npx" {
		return command
	}
	return append([]string{agentctlPath, Subcommand, separator}, command...)
}

// Unwrap removes the launcher tokens, leaving the command as the user knows it.
// Wrap only wraps npx, so arguments that merely look like the launcher stay.
func Unwrap(args []string) []string {
	for i := 1; i+2 < len(args); i++ {
		if args[i] == Subcommand && args[i+1] == separator && args[i+2] == "npx" {
			return slices.Concat(args[:i-1], args[i+2:])
		}
	}
	return args
}
