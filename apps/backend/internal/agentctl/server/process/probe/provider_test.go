package probe

import (
	"errors"
	"testing"
	"time"
)

type fakeProviderProcessReader struct {
	*envCapableReader
	providerErr  error
	commandLines map[int][]string
	commandErrs  map[int]error
}

func (r fakeProviderProcessReader) HasProviderWorkloadID(pid int, id string) (bool, error) {
	if r.providerErr != nil {
		return false, r.providerErr
	}
	return r.HasSessionID(pid, id)
}

func (r fakeProviderProcessReader) ReadCommandLine(pid int) ([]string, error) {
	if err := r.commandErrs[pid]; err != nil {
		return nil, err
	}
	args, ok := r.commandLines[pid]
	if !ok {
		return nil, errors.New("command line unavailable")
	}
	return append([]string(nil), args...), nil
}

func TestProviderProbeUnreadableWorkloadMarkerIsUnknown(t *testing.T) {
	markerErr := errors.New("process environment is unreadable")
	reader := fakeProviderProcessReader{
		envCapableReader: &envCapableReader{
			fakeProcessTableReader: fakeProcessTableReader{
				resolution: time.Millisecond,
				table:      []processInfo{rootEntry},
			},
		},
		providerErr: markerErr,
	}

	got, err := probeProviderWithReader(reader, testAgentPID, time.Unix(1000, 0), "provider-owner")
	if got != ResultUnknown || !errors.Is(err, markerErr) {
		t.Fatalf("unreadable provider marker = %q, %v; want unknown and marker error", got, err)
	}
}

func TestProviderProbeRetainsCodeModeHostAcrossTurns(t *testing.T) {
	const owner = "provider-owner"
	latestTurn := time.Unix(1000, 0)
	host := processInfo{PID: 500, PPID: testAgentPID, Name: "codex-code-mode", StartTime: latestTurn.Add(-time.Minute), StartTimeDatum: 42}
	foreignHost := host
	foreignHost.PPID = 1
	ordinaryChild := host
	ordinaryChild.Name = "stdio-server"
	for _, tt := range []struct {
		name  string
		child processInfo
		owner string
		want  Result
	}{
		{"older descendant", host, owner, ResultLive},
		{"older reparented host", foreignHost, owner, ResultLive},
		{"unrelated host", foreignHost, "other-provider", ResultSettled},
		{"ordinary older process", ordinaryChild, owner, ResultSettled},
	} {
		t.Run(tt.name, func(t *testing.T) {
			reader := fakeProviderProcessReader{envCapableReader: &envCapableReader{
				fakeProcessTableReader: fakeProcessTableReader{
					resolution: time.Millisecond,
					table:      []processInfo{rootEntry, tt.child},
				},
				sessionIDs: map[int]string{testAgentPID: owner, host.PID: tt.owner},
				datums:     map[int]int64{host.PID: host.StartTimeDatum},
			}}
			unverified, err := probeProviderWithReader(reader, testAgentPID, latestTurn, "stale")
			if err != nil || unverified != ResultUnknown {
				t.Fatalf("unverified provider probe = %q, %v", unverified, err)
			}
			got, err := probeProviderWithReader(reader, testAgentPID, latestTurn, owner)
			if err != nil || got != tt.want {
				t.Fatalf("provider probe = %q, %v; want %q", got, err, tt.want)
			}
		})
	}
}
