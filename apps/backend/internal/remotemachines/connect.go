package remotemachines

import (
	"context"
	"crypto/rand"
	"database/sql"
	"encoding/base64"
	"errors"
	"net/http"
	"sync"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/gorilla/websocket"
	"github.com/jmoiron/sqlx"
	"github.com/kandev/kandev/internal/remotemachines/wire"
	"go.uber.org/zap"
)

const (
	helloTimeout   = 10 * time.Second
	maxFrameBytes  = 4096
	readIdleWindow = PresenceWindow
)

var errUnauthenticated = errors.New("remote_machines_unauthenticated")

// handshakeCloseCode rejects a machine for a bad credential or a missing or
// terminal registration; a storage failure closes with a retryable code so an
// approved helper keeps its in-memory identity.
func handshakeCloseCode(err error) int {
	if errors.Is(err, errUnauthenticated) {
		return wire.CloseRejected
	}
	return websocket.CloseTryAgainLater
}

// The control connection is not a browser surface; the machine key signature
// is the credential, so the Origin header carries no authority here.
var controlUpgrader = websocket.Upgrader{
	ReadBufferSize: 1024, WriteBufferSize: 1024,
	CheckOrigin: func(*http.Request) bool { return true },
}

// RegisterControlRoutes exposes the machine control connection.
func RegisterControlRoutes(router gin.IRoutes, s *Service) {
	if s == nil {
		return
	}
	router.GET(wire.ConnectPath, s.handleConnect)
}

// Hub returns this process's connection hub.
func (s *Service) Hub() *Hub { return s.hub }

func (s *Service) handleConnect(c *gin.Context) {
	ws, err := controlUpgrader.Upgrade(c.Writer, c.Request, nil)
	if err != nil {
		return
	}
	ws.SetReadLimit(maxFrameBytes)
	ctx := context.WithoutCancel(c.Request.Context())
	machineID, err := s.handshake(ctx, ws)
	if err != nil {
		if !errors.Is(err, errUnauthenticated) {
			s.log.Warn("remote machine handshake failed", zap.Error(err))
		}
		_ = ws.WriteControl(websocket.CloseMessage, websocket.FormatCloseMessage(handshakeCloseCode(err), ""), time.Now().Add(writeTimeout))
		_ = ws.Close()
		return
	}
	conn := newMachineConn(machineID, ws)
	s.hub.attach(conn)
	var workers sync.WaitGroup
	workers.Add(2)
	go func() {
		defer workers.Done()
		conn.writeLoop()
	}()
	claimed := make(chan struct{})
	go func() {
		defer workers.Done()
		s.reconcileLoop(ctx, conn, claimed)
	}()
	<-claimed
	s.readLoop(ctx, conn)
	conn.close(websocket.CloseNormalClosure)
	workers.Wait()
	if s.hub.detach(conn) {
		s.disconnected(ctx, machineID, conn.sessionID)
	}
}

// handshake verifies the machine key. A terminal machine receives its state
// before the rejection so the helper can report why it stopped.
func (s *Service) handshake(ctx context.Context, ws *websocket.Conn) (string, error) {
	nonce := make([]byte, wire.NonceBytes)
	if _, err := rand.Read(nonce); err != nil {
		return "", err
	}
	_ = ws.SetWriteDeadline(time.Now().Add(writeTimeout))
	if err := ws.WriteJSON(wire.Frame{Type: wire.FrameChallenge, Nonce: base64.RawURLEncoding.EncodeToString(nonce)}); err != nil {
		return "", errUnauthenticated
	}
	_ = ws.SetReadDeadline(time.Now().Add(helloTimeout))
	var hello wire.Frame
	if err := ws.ReadJSON(&hello); err != nil || hello.Type != wire.FrameHello {
		return "", errUnauthenticated
	}
	row, err := machineByID(ctx, s.store.db, hello.MachineID)
	if errors.Is(err, ErrNotFound) {
		return "", errUnauthenticated
	}
	if err != nil {
		return "", err
	}
	var controlURL string
	err = s.store.db.GetContext(ctx, &controlURL, s.store.db.Rebind(`SELECT control_url FROM remote_machine_links WHERE id=?`), row.LinkID)
	if errors.Is(err, sql.ErrNoRows) {
		return "", errUnauthenticated
	}
	if err != nil {
		return "", err
	}
	public, err := wire.DecodePublicKey(row.PublicKey)
	if err != nil || !wire.VerifyHello(public, nonce, row.ID, controlURL, hello.Signature) {
		s.log.Info("remote machine connection rejected", zap.String("machine_id", row.ID), zap.String("reason", "signature"))
		return "", errUnauthenticated
	}
	if state := row.state(s.now()); wire.IsTerminalState(state) || row.DismissedAt != 0 {
		_ = ws.SetWriteDeadline(time.Now().Add(writeTimeout))
		_ = ws.WriteJSON(wire.Frame{Type: wire.FrameState, State: state})
		return "", errUnauthenticated
	}
	return row.ID, nil
}

func (s *Service) readLoop(ctx context.Context, conn *machineConn) {
	for {
		_ = conn.ws.SetReadDeadline(time.Now().Add(readIdleWindow))
		var frame wire.Frame
		if err := conn.ws.ReadJSON(&frame); err != nil {
			return
		}
		switch frame.Type {
		case wire.FrameHeartbeat:
			conn.heartbeat()
		case wire.FrameGoodbye:
			s.ended(ctx, conn.machineID, conn.sessionID)
			return
		}
	}
}

// reconcileLoop is the only code that decides what a connection is told. It
// claims the machine for this session before the reader starts, then re-reads
// the machine on every event, heartbeat, and interval until the connection
// closes.
func (s *Service) reconcileLoop(ctx context.Context, conn *machineConn, claimed chan<- struct{}) {
	ticker := time.NewTicker(s.hub.reconcileEvery)
	defer ticker.Stop()
	lastSent := ""
	open := s.reconcile(ctx, conn, true, &lastSent)
	close(claimed)
	if !open {
		return
	}
	ack := false
	for {
		select {
		case <-conn.done:
			return
		case <-conn.wake:
			ack = conn.beat.Swap(false)
		case <-ticker.C:
			ack = false
		}
		if !s.reconcile(ctx, conn, ack, &lastSent) {
			return
		}
	}
}

// reconcile applies the machine's current state to the connection. With ack,
// it records presence and answers with the state even when it is unchanged.
// It reports false once the connection must close.
func (s *Service) reconcile(ctx context.Context, conn *machineConn, ack bool, lastSent *string) bool {
	row, err := machineByID(ctx, s.store.db, conn.machineID)
	if errors.Is(err, ErrNotFound) || (err == nil && row.DismissedAt != 0) {
		s.hub.detach(conn)
		conn.close(wire.CloseRejected)
		return false
	}
	if err != nil {
		s.log.Warn("remote machine reconcile failed", zap.String("machine_id", conn.machineID), zap.Error(err))
		return true
	}
	state, err := s.sessionState(ctx, conn, row, ack, *lastSent)
	if err != nil {
		s.log.Warn("remote machine presence update failed", zap.String("machine_id", conn.machineID), zap.Error(err))
	}
	if ack || state != *lastSent {
		conn.enqueue(wire.Frame{Type: wire.FrameState, State: state})
		*lastSent = state
	}
	if wire.IsTerminalState(state) {
		s.hub.detach(conn)
		conn.close(wire.CloseRejected)
		return false
	}
	return true
}

// sessionState returns the state a live connection reports. An approved
// machine is online while connected; its presence is recorded for this
// session on a heartbeat and on becoming online. A pending machine is claimed
// by its first session read, and is expired here once its link ends.
func (s *Service) sessionState(ctx context.Context, conn *machineConn, row machineWithLink, ack bool, lastSent string) (string, error) {
	now := s.now()
	state := row.state(now)
	switch {
	case row.Status == StatusApproved:
		if !ack && lastSent == wire.StateOnline {
			return wire.StateOnline, nil
		}
		claimed, err := s.claimPresence(ctx, conn, now)
		if err == nil && claimed && state != wire.StateOnline {
			s.log.Info("remote machine connected", zap.String("machine_id", row.ID), zap.String("fingerprint", row.Fingerprint))
			s.changed(ctx)
		}
		return wire.StateOnline, err
	case row.Status == StatusPending && state == StatusExpired:
		err := s.persistExpiry(ctx, row.ID)
		s.changed(ctx)
		return StatusExpired, err
	case row.Status == StatusPending && lastSent == "":
		_, err := s.store.db.ExecContext(ctx, s.store.db.Rebind(`UPDATE remote_machines SET session_id=? WHERE id=? AND status=?`), conn.sessionID, row.ID, StatusPending)
		return state, err
	}
	return state, nil
}

// claimPresence marks an approved machine connected through this session. A
// replaced session that is still current in this hub may claim it back, but a
// session no longer held by the hub never writes.
func (s *Service) claimPresence(ctx context.Context, conn *machineConn, now time.Time) (bool, error) {
	if s.hub.current(conn.machineID) != conn {
		return false, nil
	}
	res, err := s.store.db.ExecContext(ctx, s.store.db.Rebind(`UPDATE remote_machines SET connected=1, last_seen_at=?, session_id=? WHERE id=? AND status=?`), now.UnixMilli(), conn.sessionID, conn.machineID, StatusApproved)
	if err != nil {
		return false, err
	}
	n, err := res.RowsAffected()
	return n == 1, err
}

func (s *Service) persistExpiry(ctx context.Context, machineID string) error {
	return s.store.withTx(ctx, func(tx *sqlx.Tx) error {
		_, err := transition(ctx, tx, machineID, StatusPending, StatusExpired, "decided_at", 0, "")
		return err
	})
}

// disconnected clears presence only if this session still owns it, so a
// replaced connection's teardown never hides its successor.
func (s *Service) disconnected(ctx context.Context, machineID, sessionID string) {
	res, err := s.store.db.ExecContext(ctx, s.store.db.Rebind(`UPDATE remote_machines SET connected=0 WHERE id=? AND session_id=?`), machineID, sessionID)
	if err != nil {
		s.log.Warn("remote machine disconnect update failed", zap.String("machine_id", machineID), zap.Error(err))
		return
	}
	if n, _ := res.RowsAffected(); n == 1 {
		s.log.Info("remote machine disconnected", zap.String("machine_id", machineID))
		s.changed(ctx)
	}
}

// ended records that the helper exited. Its key is gone, so the machine can
// never reconnect. Only the session that owns the machine can end it.
func (s *Service) ended(ctx context.Context, machineID, sessionID string) {
	q := `UPDATE remote_machines SET status=?, ended_at=?, connected=0 WHERE id=? AND session_id=? AND status IN (?, ?)`
	res, err := s.store.db.ExecContext(ctx, s.store.db.Rebind(q), StatusEnded, s.now().UnixMilli(), machineID, sessionID, StatusPending, StatusApproved)
	if err != nil {
		s.log.Warn("remote machine end update failed", zap.String("machine_id", machineID), zap.Error(err))
		return
	}
	if n, _ := res.RowsAffected(); n == 1 {
		s.log.Info("remote machine helper exited", zap.String("machine_id", machineID))
		s.changed(ctx)
	}
}
