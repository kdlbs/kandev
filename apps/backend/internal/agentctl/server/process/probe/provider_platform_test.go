package probe

import (
	"encoding/binary"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
)

func TestProviderDarwinMarkerExcludesArguments(t *testing.T) {
	data := binary.NativeEndian.AppendUint32(nil, 2)
	data = append(data, "/bin/tool\x00\x00tool\x00KANDEV_PROVIDER_WORKLOAD_ID=wrong\x00KANDEV_PROVIDER_WORKLOAD_ID=right\x00OTHER=abc\x00"...)
	require.True(t, providerArgsMatch(data, "right"))
	require.False(t, providerArgsMatch(data, "wrong"))
	require.False(t, providerArgsMatch(data, "rig"))
	require.False(t, providerArgsMatch(data[:3], "right"))
	binary.NativeEndian.PutUint32(data, ^uint32(0))
	require.False(t, providerArgsMatch(data, "right"))
}

func TestProcessEnvironmentMatchReportsUnavailableSnapshot(t *testing.T) {
	readable := binary.NativeEndian.AppendUint32(nil, 1)
	readable = append(readable, "/bin/sleep\x00\x00sleep\x00KANDEV_SESSION_ID=session\x00OTHER=value\x00"...)
	matches, available := processEnvironmentEntryMatches(readable, kandevSessionIDEnvVar, "session")
	require.True(t, matches)
	require.True(t, available)

	matches, available = processEnvironmentEntryMatches(readable, kandevSessionIDEnvVar, "other")
	require.False(t, matches)
	require.True(t, available)

	unreadable := binary.NativeEndian.AppendUint32(nil, 2)
	unreadable = append(unreadable, "/bin/sleep\x00\x00sleep\x0030\x00"...)
	matches, available = processEnvironmentEntryMatches(unreadable, kandevSessionIDEnvVar, "session")
	require.False(t, matches)
	require.False(t, available)
}

func TestProviderWindowsJobMembership(t *testing.T) {
	start := time.Unix(5, 0)
	root := processInfo{PID: 7}
	old := processInfo{PID: 8, Name: "node.exe", StartTime: start.Add(-time.Minute)}
	for _, test := range []struct {
		members []processInfo
		want    Result
	}{
		{nil, ResultUnknown},
		{[]processInfo{old}, ResultUnknown},
		{[]processInfo{root, old}, ResultSettled},
		{[]processInfo{root, {PID: 9, StartTime: start}}, ResultLive},
		{[]processInfo{root, {PID: 9, Name: "codex-code-mode-host.exe", StartTime: old.StartTime}}, ResultLive},
		{[]processInfo{root, {PID: 9}}, ResultUnknown},
	} {
		require.Equal(t, test.want, providerJobResult(test.members, 7, start))
	}
}
