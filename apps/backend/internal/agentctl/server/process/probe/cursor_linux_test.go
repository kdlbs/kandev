package probe

import (
	"slices"
	"testing"

	"github.com/stretchr/testify/require"
)

func TestCursorServicesRequireExactAncestry(t *testing.T) {
	root := processInfo{PID: 7}
	table := []processInfo{
		root,
		{PID: 8, PPID: 7}, {PID: 9, PPID: 8}, {PID: 10, PPID: 9},
		{PID: 11, PPID: 10}, {PID: 12, PPID: 8}, {PID: 13, PPID: 7},
		{PID: 14, PPID: 7}, {PID: 15, PPID: 9}, {PID: 16, PPID: 7},
	}
	args := map[int][]string{
		7:  {"/bin/cursor-agent", "/cursor/index.js", "acp"},
		8:  {"/cursor/node", "/cursor/index.js", "worker-server"},
		9:  {"npm exec typescript-language-server --stdio"},
		10: {"node", "/npx/node_modules/.bin/typescript-language-server", "--stdio"},
		11: {"sleep", "120"},
		12: {"npm exec typescript-language-server --stdio --other"},
	}
	args[13] = []string{"/other/node", "/other/index.js", args[8][2]}
	args[14] = args[9]
	args[15] = append(slices.Clone(args[10]), "--other")
	read := func(p processInfo) []string { return args[p.PID] }
	require.Equal(t, map[int]bool{8: true, 9: true, 10: true}, cursorServices(table, root, read))
	delete(args, 10)
	require.Equal(t, map[int]bool{8: true}, cursorServices(table, root, read))
	delete(args, 8)
	require.Empty(t, cursorServices(table, root, read))
}
