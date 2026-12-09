package llmproxy

import (
	"context"
	"errors"
	"net"
	"testing"
)

func TestSafeDirectDialContextRejectsCGNATLiteral(t *testing.T) {
	dialed := false
	dial := func(context.Context, string, string) (net.Conn, error) {
		dialed = true
		return nil, errors.New("unexpected dial")
	}
	dialContext := safeDirectDialContext(&net.Dialer{}, false, nil, dial)
	if _, err := dialContext(context.Background(), "tcp", "100.64.0.1:443"); err == nil {
		t.Fatal("CGNAT destination was allowed")
	}
	if dialed {
		t.Fatal("CGNAT destination was dialed")
	}
}
