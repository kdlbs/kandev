package sshconnections

import (
	"context"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/mattn/go-sqlite3"
	"github.com/stretchr/testify/require"
	"golang.org/x/crypto/ssh"
)

// @covers AC-EXECUTORS-SSH-SETUP-002.1
func TestOverlappingSignInsCancelWaitingRequest(t *testing.T) {
	s, ctx := identityService(t)
	identity := newWireIdentity(t, s, ctx, "probe ordering")
	host := newWireHost(t, identity.PublicKey)
	entered, release := make(chan struct{}), make(chan struct{})
	var once sync.Once
	unblock := func() { once.Do(func() { close(release) }) }
	t.Cleanup(unblock)
	var calls atomic.Int32
	host.mu.Lock()
	original := host.config.PublicKeyCallback
	host.config.PublicKeyCallback = func(meta ssh.ConnMetadata, key ssh.PublicKey) (*ssh.Permissions, error) {
		if calls.Add(1) == 1 {
			close(entered)
			<-release
			return nil, ErrForbidden
		}
		return original(meta, key)
	}
	host.mu.Unlock()
	route := trustWireRoute(t, s, ctx, host, identity, "")
	first := make(chan error, 1)
	go func() { _, err := s.TestConnection(ctx, route.Destination.ID, route.Stamp); first <- err }()
	select {
	case <-entered:
	case <-time.After(10 * time.Second):
		t.Fatal("first sign-in did not reach server")
	}
	// This deadline exercises cancellation of a queued request while the first
	// sign-in remains paused at the server's authentication boundary.
	waiting, cancel := context.WithTimeout(ctx, time.Second)
	defer cancel()
	_, err := s.TestConnection(waiting, route.Destination.ID, route.Stamp)
	require.ErrorIs(t, err, context.DeadlineExceeded)
	require.Equal(t, int32(1), calls.Load())
	saved, err := s.GetConnection(ctx, route.Destination.ID)
	require.NoError(t, err)
	require.Nil(t, saved.Destination.LastTest)
	unblock()
	require.Error(t, <-first)
	saved, err = s.GetConnection(ctx, route.Destination.ID)
	require.NoError(t, err)
	require.Equal(t, "ssh_authentication_rejected", saved.Destination.LastTest.Code)
	successful, err := s.TestConnection(ctx, route.Destination.ID, route.Stamp)
	require.NoError(t, err)
	require.Empty(t, successful.Destination.LastTest.Code)
	require.Equal(t, successful.Stamp, successful.Destination.VerifiedRoute)
}

func TestOverlappingSignInsReadStampAfterWaiting(t *testing.T) {
	s, ctx := identityService(t)
	identity := newWireIdentity(t, s, ctx, "route revision")
	route := savePinnedProbeTestRoute(t, s, ctx, Connection{ID: "waiting", Host: "fixture.invalid", Port: 22, User: "fixture", IdentityID: identity.ID})
	release, err := s.acquireProbe(ctx, route.Destination.ID)
	require.NoError(t, err)
	var once sync.Once
	unblock := func() { once.Do(release) }
	t.Cleanup(unblock)
	waiting := &probeWaitContext{Context: ctx, entered: make(chan struct{})}
	done := make(chan error, 1)
	go func() { _, err := s.TestConnection(waiting, route.Destination.ID, route.Stamp); done <- err }()
	<-waiting.entered
	changed := route.Destination
	changed.Host = "changed.invalid"
	_, err = s.store.SaveConnection(ctx, changed, changed.Version)
	require.NoError(t, err)
	unblock()
	require.ErrorIs(t, <-done, ErrConflict)
	saved, err := s.GetConnection(ctx, route.Destination.ID)
	require.NoError(t, err)
	require.Nil(t, saved.Destination.LastTest)
}

type probeWaitContext struct {
	context.Context
	entered chan struct{}
	once    sync.Once
}

func (c *probeWaitContext) Done() <-chan struct{} {
	c.once.Do(func() { close(c.entered) })
	return c.Context.Done()
}

func TestOverlappingSignInsHoldAdmissionThroughWrite(t *testing.T) {
	s, ctx := identityService(t)
	identity := newWireIdentity(t, s, ctx, "write ordering")
	host := newWireHost(t, identity.PublicKey)
	route := trustWireRoute(t, s, ctx, host, identity, "")
	entered, release := make(chan struct{}), make(chan struct{})
	var once sync.Once
	unblock := func() { once.Do(func() { close(release) }) }
	t.Cleanup(unblock)
	conn, err := s.store.db.Conn(ctx)
	require.NoError(t, err)
	require.NoError(t, conn.Raw(func(raw any) error {
		return raw.(*sqlite3.SQLiteConn).RegisterFunc("pause_failed_probe", func() int {
			close(entered)
			<-release
			return 1
		}, false)
	}))
	require.NoError(t, conn.Close())
	_, err = s.store.db.Exec(`CREATE TRIGGER pause_probe BEFORE UPDATE ON ssh_connections
 WHEN json_extract(NEW.data, '$.last_test.code') = 'ssh_authentication_rejected'
 BEGIN SELECT pause_failed_probe(); END`)
	require.NoError(t, err)
	host.rejectKey.Store(true)
	first := make(chan error, 1)
	go func() { _, err := s.TestConnection(ctx, route.Destination.ID, route.Stamp); first <- err }()
	select {
	case <-entered:
	case <-time.After(10 * time.Second):
		t.Fatal("probe did not reach persistence barrier")
	}
	calls := host.keyCalls.Load()
	host.rejectKey.Store(false)
	waiting := &probeWaitContext{Context: ctx, entered: make(chan struct{})}
	second := make(chan error, 1)
	go func() { _, err := s.TestConnection(waiting, route.Destination.ID, route.Stamp); second <- err }()
	<-waiting.entered
	require.Equal(t, calls, host.keyCalls.Load())
	unblock()
	require.Error(t, <-first)
	require.NoError(t, <-second)
	saved, err := s.GetConnection(ctx, route.Destination.ID)
	require.NoError(t, err)
	require.Empty(t, saved.Destination.LastTest.Code)
	require.Equal(t, saved.Stamp, saved.Destination.VerifiedRoute)
}
