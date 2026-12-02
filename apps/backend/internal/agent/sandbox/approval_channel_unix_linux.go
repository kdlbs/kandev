//go:build linux

package sandbox

import (
	"context"
	"net"
	"os"
	"path/filepath"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/kandev/kandev/internal/common/processidentity"
	"golang.org/x/sys/unix"
)

const unixApprovalSocketMaxPath = len(unix.RawSockaddrUnix{}.Path) - 1

type unixApprovalListener struct {
	*net.UnixListener
	allowed func(*net.UnixConn) bool
}

func (l *unixApprovalListener) Accept() (net.Conn, error) {
	for {
		connection, err := l.AcceptUnix()
		if err != nil {
			return nil, err
		}
		if l.allowed(connection) {
			return connection, nil
		}
		_ = connection.Close()
	}
}

func (b *ApprovalChannels) openUnixApprovalListener(ctx context.Context, key approvalChannelKey, path string) (*approvalListener, error) {
	if !filepath.IsAbs(path) || filepath.Clean(path) != path {
		return nil, ErrConflict
	}
	if len(path) > unixApprovalSocketMaxPath || strings.ContainsAny(path, "\x00?#") || !utf8.ValidString(path) {
		return nil, ErrApprovalUnixPathUnsupported
	}
	listener, err := net.ListenUnix("unix", &net.UnixAddr{Name: path, Net: "unix"})
	if err != nil {
		return nil, ErrConflict
	}
	if err = os.Chmod(path, 0600); err != nil {
		_ = listener.Close()
		return nil, ErrConflict
	}
	guarded := &unixApprovalListener{UnixListener: listener, allowed: func(connection *net.UnixConn) bool {
		return b.allowUnixApprovalPeer(ctx, key, unixApprovalPeerPID(connection))
	}}
	return &approvalListener{Listener: guarded, url: "unix://" + path, path: "/"}, nil
}

func (b *ApprovalChannels) allowUnixApprovalPeer(parent context.Context, key approvalChannelKey, pid int) bool {
	if pid <= 0 {
		return false
	}
	ctx, cancel := context.WithTimeout(parent, time.Second)
	defer cancel()
	attempt, err := b.service.ReadAttempt(ctx, key.org, key.attempt)
	if err != nil || attempt.State != AttemptRunning || attempt.Owner == nil || attempt.Owner.SupervisorPID != pid {
		return false
	}
	identity, err := processidentity.Capture(pid)
	if err != nil || identity.BirthToken != attempt.Owner.SupervisorBirth {
		return false
	}
	state, err := processidentity.Inspect(identity)
	return err == nil && state == processidentity.StateAlive && ctx.Err() == nil
}

func unixApprovalPeerPID(connection *net.UnixConn) int {
	raw, err := connection.SyscallConn()
	if err != nil {
		return 0
	}
	var pid int
	if err = raw.Control(func(fd uintptr) {
		credential, readErr := unix.GetsockoptUcred(int(fd), unix.SOL_SOCKET, unix.SO_PEERCRED)
		if readErr == nil {
			pid = int(credential.Pid)
		}
	}); err != nil {
		return 0
	}
	return pid
}
