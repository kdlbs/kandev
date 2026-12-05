package main

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	sprites "github.com/superfly/sprites-go"
)

func TestDeployServicePassesPreviewOriginArgument(t *testing.T) {
	const (
		spriteName    = "kandev-pr-2115"
		previewOrigin = "https://kandev-pr-2115-abc123.sprites.app"
	)
	requests := make(chan sprites.ServiceRequest, 1)

	mux := http.NewServeMux()
	mux.HandleFunc("/v1/sprites/"+spriteName, func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet {
			t.Errorf("sprite request method = %s, want GET", r.Method)
		}
		_, _ = w.Write([]byte(`{"name":"kandev-pr-2115"}`))
	})
	mux.HandleFunc("/v1/sprites/"+spriteName+"/services/kandev/stop", func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost {
			t.Errorf("stop method = %s, want POST", r.Method)
		}
		_, _ = w.Write([]byte(`{"type":"stopped"}` + "\n"))
	})
	mux.HandleFunc("/v1/sprites/"+spriteName+"/services/kandev/start", func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost {
			t.Errorf("start method = %s, want POST", r.Method)
		}
		_, _ = w.Write([]byte(`{"type":"started"}` + "\n"))
	})
	mux.HandleFunc("/v1/sprites/"+spriteName+"/services/kandev", func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPut {
			t.Errorf("create method = %s, want PUT", r.Method)
		}
		var request sprites.ServiceRequest
		if err := json.NewDecoder(r.Body).Decode(&request); err != nil {
			t.Errorf("decode service request: %v", err)
		}
		requests <- request
		_, _ = w.Write([]byte(`{"type":"complete"}` + "\n"))
	})

	server := httptest.NewServer(mux)
	t.Cleanup(server.Close)

	client := sprites.New("token", sprites.WithBaseURL(server.URL))
	t.Cleanup(func() { _ = client.Close() })

	sprite, err := client.GetSprite(t.Context(), spriteName)
	if err != nil {
		t.Fatalf("GetSprite() error = %v", err)
	}
	if err := deployService(t.Context(), sprite, 38429, previewOrigin); err != nil {
		t.Fatalf("deployService() error = %v", err)
	}

	request := <-requests
	if request.Cmd != "/app/start-kandev.sh" {
		t.Fatalf("service command = %q, want start script", request.Cmd)
	}
	if len(request.Args) != 1 || request.Args[0] != previewOrigin {
		t.Fatalf("service args = %v, want [%q]", request.Args, previewOrigin)
	}
	if request.HTTPPort == nil || *request.HTTPPort != 38429 {
		t.Fatalf("service HTTP port = %v, want 38429", request.HTTPPort)
	}
}
