package llmproxy

import (
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	agentctlproxy "github.com/kdlbs/kandev/apps/backend/internal/agentctl/llmproxy"
)

func TestLLMProxyHairpinSlowUploadKeepsFlowing(t *testing.T) {
	upstream := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body, err := io.ReadAll(r.Body)
		if err != nil {
			http.Error(w, err.Error(), http.StatusBadRequest)
			return
		}
		_, _ = w.Write(body)
	}))
	t.Cleanup(upstream.Close)

	scenario := newHairpinScenarioWithLimits(t, upstream.URL, agentctlproxy.Limits{
		DialTimeout:           time.Second,
		TLSHandshakeTimeout:   time.Second,
		ResponseHeaderTimeout: 5 * time.Second,
		InactivityTimeout:     300 * time.Millisecond,
	})
	if err := scenario.fixture.broker.StartTunnel(context.Background(), scenario.fixture.evidence(), scenario.client); err != nil {
		t.Fatalf("start tunnel: %v", err)
	}
	waitFor(t, func() bool {
		return scenario.probeStatus("/openai/ready") == http.StatusOK
	})

	payload := strings.Repeat("chunk", 6)
	reader, writer := io.Pipe()
	go func() {
		for i := 0; i < 6; i++ {
			_, _ = writer.Write([]byte("chunk"))
			time.Sleep(80 * time.Millisecond)
		}
		_ = writer.Close()
	}()

	req, err := http.NewRequest(http.MethodPost, scenario.helper.Endpoint()+"/openai/upload", reader)
	if err != nil {
		t.Fatal(err)
	}
	req.Header.Set("Authorization", "Bearer "+scenario.nonce)
	client := &http.Client{Timeout: 5 * time.Second}
	resp, err := client.Do(req)
	if err != nil {
		t.Fatalf("slow upload request: %v", err)
	}
	defer func() { _ = resp.Body.Close() }()
	body, err := io.ReadAll(resp.Body)
	if err != nil {
		t.Fatalf("read slow upload response: %v", err)
	}
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("status = %d body=%q, want 200", resp.StatusCode, body)
	}
	if string(body) != payload {
		t.Fatalf("body = %q, want %q", body, payload)
	}
}
