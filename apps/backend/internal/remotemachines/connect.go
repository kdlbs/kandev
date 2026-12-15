package remotemachines

import (
	"context"
	"crypto/rand"
	"encoding/base64"
	"errors"
	"net/http"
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
	machineID, state, err := s.handshake(ctx, ws)
	if err != nil {
		_ = ws.WriteControl(websocket.CloseMessage, websocket.FormatCloseMessage(wire.CloseRejected, ""), time.Now().Add(writeTimeout))
		_ = ws.Close()
		return
	}
	conn := newMachineConn(machineID, ws)
	s.hub.attach(conn)
	writerDone := make(chan struct{})
	go func() {
		defer close(writerDone)
		conn.writeLoop()
	}()
	s.startSession(ctx, conn, state)
	s.readLoop(ctx, conn)
	conn.close(websocket.CloseNormalClosure)
	<-writerDone
	if s.hub.detach(conn) {
		s.disconnected(ctx, machineID)
	}
}

// handshake verifies the machine key. A terminal machine receives its state
// before the rejection so the helper can report why it stopped.
func (s *Service) handshake(ctx context.Context, ws *websocket.Conn) (string, string, error) {
	nonce := make([]byte, wire.NonceBytes)
	if _, err := rand.Read(nonce); err != nil {
		return "", "", err
	}
	_ = ws.SetWriteDeadline(time.Now().Add(writeTimeout))
	if err := ws.WriteJSON(wire.Frame{Type: wire.FrameChallenge, Nonce: base64.RawURLEncoding.EncodeToString(nonce)}); err != nil {
		return "", "", err
	}
	_ = ws.SetReadDeadline(time.Now().Add(helloTimeout))
	var hello wire.Frame
	if err := ws.ReadJSON(&hello); err != nil || hello.Type != wire.FrameHello {
		return "", "", errUnauthenticated
	}
	row, err := machineByID(ctx, s.store.db, hello.MachineID)
	if err != nil {
		return "", "", errUnauthenticated
	}
	var controlURL string
	if err = s.store.db.GetContext(ctx, &controlURL, s.store.db.Rebind(`SELECT control_url FROM remote_machine_links WHERE id=?`), row.LinkID); err != nil {
		return "", "", errUnauthenticated
	}
	public, err := wire.DecodePublicKey(row.PublicKey)
	if err != nil || !wire.VerifyHello(public, nonce, row.ID, controlURL, hello.Signature) {
		s.log.Info("remote machine connection rejected", zap.String("machine_id", row.ID), zap.String("reason", "signature"))
		return "", "", errUnauthenticated
	}
	state := row.state(s.now())
	if wire.IsTerminalState(state) {
		_ = ws.SetWriteDeadline(time.Now().Add(writeTimeout))
		_ = ws.WriteJSON(wire.Frame{Type: wire.FrameState, State: state})
		return "", "", errUnauthenticated
	}
	return row.ID, state, nil
}

// startSession marks an approved machine online, or arms the link expiry for
// a pending one, then sends the current state.
func (s *Service) startSession(ctx context.Context, conn *machineConn, state string) {
	if state == wire.StatePending {
		if expires, err := s.linkExpiry(ctx, conn.machineID); err == nil {
			conn.stopTimer = s.hub.afterFunc(expires.Sub(s.now()), func() {
				s.hub.refresh(context.Background(), conn.machineID)
			})
		}
		conn.enqueue(wire.Frame{Type: wire.FrameState, State: state})
		return
	}
	s.hub.refresh(ctx, conn.machineID)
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
			s.heartbeat(ctx, conn.machineID)
		case wire.FrameGoodbye:
			s.ended(ctx, conn.machineID)
			s.hub.detach(conn)
			return
		}
	}
}

func (s *Service) linkExpiry(ctx context.Context, machineID string) (time.Time, error) {
	row, err := machineByID(ctx, s.store.db, machineID)
	if err != nil {
		return time.Time{}, err
	}
	return fromMillis(row.LinkExpiresAt), nil
}

// liveState returns the state to send to a live connection. An approved
// machine with a live connection is online; it is marked connected here.
func (s *Service) liveState(ctx context.Context, machineID string) (string, error) {
	now := s.now()
	row, err := machineByID(ctx, s.store.db, machineID)
	if err != nil {
		return "", err
	}
	switch state := row.state(now); {
	case row.Status == StatusApproved:
		if err = s.setPresence(ctx, machineID, true, now); err != nil {
			return "", err
		}
		if row.Connected == 0 {
			s.log.Info("remote machine connected", zap.String("machine_id", machineID), zap.String("fingerprint", row.Fingerprint))
			s.changed(ctx)
		}
		return wire.StateOnline, nil
	case row.Status == StatusPending && state == StatusExpired:
		_, err = s.persistExpiry(ctx, machineID)
		s.changed(ctx)
		return StatusExpired, err
	default:
		return state, nil
	}
}

func (s *Service) persistExpiry(ctx context.Context, machineID string) (bool, error) {
	var ok bool
	err := s.store.withTx(ctx, func(tx *sqlx.Tx) error {
		var err error
		ok, err = transition(ctx, tx, machineID, StatusPending, StatusExpired, "decided_at", 0, "")
		return err
	})
	return ok, err
}

func (s *Service) setPresence(ctx context.Context, machineID string, connected bool, now time.Time) error {
	flag := 0
	if connected {
		flag = 1
	}
	_, err := s.store.db.ExecContext(ctx, s.store.db.Rebind(`UPDATE remote_machines SET connected=?, last_seen_at=? WHERE id=? AND status=?`), flag, now.UnixMilli(), machineID, StatusApproved)
	return err
}

func (s *Service) heartbeat(ctx context.Context, machineID string) {
	row, err := machineByID(ctx, s.store.db, machineID)
	if err != nil || row.Status != StatusApproved {
		return
	}
	wasOnline := row.state(s.now()) == StateOnline
	if err := s.setPresence(ctx, machineID, true, s.now()); err != nil {
		s.log.Warn("remote machine heartbeat failed", zap.String("machine_id", machineID), zap.Error(err))
		return
	}
	if !wasOnline {
		s.changed(ctx)
	}
}

func (s *Service) disconnected(ctx context.Context, machineID string) {
	_, err := s.store.db.ExecContext(ctx, s.store.db.Rebind(`UPDATE remote_machines SET connected=0 WHERE id=?`), machineID)
	if err != nil {
		s.log.Warn("remote machine disconnect update failed", zap.String("machine_id", machineID), zap.Error(err))
	}
	s.log.Info("remote machine disconnected", zap.String("machine_id", machineID))
	s.changed(ctx)
}

// ended records that the helper exited. Its key is gone, so the machine can
// never reconnect.
func (s *Service) ended(ctx context.Context, machineID string) {
	q := `UPDATE remote_machines SET status=?, ended_at=?, connected=0 WHERE id=? AND status IN (?, ?)`
	if _, err := s.store.db.ExecContext(ctx, s.store.db.Rebind(q), StatusEnded, s.now().UnixMilli(), machineID, StatusPending, StatusApproved); err != nil {
		s.log.Warn("remote machine end update failed", zap.String("machine_id", machineID), zap.Error(err))
	}
	s.log.Info("remote machine helper exited", zap.String("machine_id", machineID))
	s.changed(ctx)
}
