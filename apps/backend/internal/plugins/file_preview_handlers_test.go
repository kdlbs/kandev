package plugins

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"testing"
	"time"

	"github.com/kandev/kandev/internal/agentctl/types"
	"github.com/kandev/kandev/internal/auth/authn"
	"github.com/kandev/kandev/internal/plugins/manifest"
	"github.com/kandev/kandev/internal/plugins/store"
)

func TestFilePreviewExternalApprovalHTTP(t *testing.T) {
	router, svc := newTestRouterWithIdentity(t, authn.Identity{UserID: "alice", SessionID: "browser-session", Role: authn.RoleMember})
	svc.SetFilePreviewWorkspaceAuthorizer(func(context.Context, string) error { return nil })
	record := &store.Record{Manifest: manifest.Manifest{ID: "viewer", UI: manifest.UISection{Bundle: "/bundle.js", FileViewers: []manifest.FileViewer{{ID: "stl", Title: "STL", Extensions: []string{"stl"}}, {ID: "data", Title: "Data", Extensions: []string{"dat"}, ReadMode: "range"}}}}, InstallationID: "install", InstalledAt: time.Now(), Status: StatusActive}
	svc.registry.Add(record)
	reads := 0
	svc.SetFilePreviewBackend(func(context.Context, string, string, string, string) (*FilePreviewSource, error) {
		return &FilePreviewSource{
			WorkspaceID: "workspace", Path: "/tmp/model.stl", External: true, SizeBytes: 4, ExecutionLabel: "remote",
			ReadRange: func(_ context.Context, r types.FilePreviewRange, w io.Writer) error {
				reads++
				_, err := io.WriteString(w, "mesh"[*r.Offset:*r.Offset+r.Length])
				return err
			},
			Read:     func(_ context.Context, w io.Writer) error { reads++; _, err := w.Write([]byte("mesh")); return err },
			Validate: func(context.Context) error { return nil }, Close: func() {},
		}, nil
	})
	base := "/api/plugins/viewer/file-previews"
	query := "?workspace_id=workspace"
	prepared := doRequest(router, http.MethodPost, base+query, `{"session_id":"session","path":"/tmp/model.stl","viewer_id":"stl"}`, jsonHeaders())
	if prepared.Code != 200 {
		t.Fatalf("prepare %d: %s", prepared.Code, prepared.Body.String())
	}
	var result struct {
		ID               string `json:"id"`
		ApprovalRequired bool   `json:"approval_required"`
	}
	if err := json.Unmarshal(prepared.Body.Bytes(), &result); err != nil {
		t.Fatal(err)
	}
	if result.ID == "" || !result.ApprovalRequired || reads != 0 {
		t.Fatalf("invalid admission: %+v reads %d", result, reads)
	}
	refused := doRequest(router, http.MethodPost, base+"/"+result.ID+"/read"+query, `{"approved":false}`, jsonHeaders())
	if reads != 0 || refused.Code == 200 {
		t.Fatal("external read before approval")
	}
	approved := doRequest(router, http.MethodPost, base+"/"+result.ID+"/read"+query, `{"approved":true}`, jsonHeaders())
	if approved.Code != 200 || approved.Body.String() != "mesh\x00" || reads != 1 {
		t.Fatalf("read %d: %q count %d", approved.Code, approved.Body.String(), reads)
	}
	replay := doRequest(router, http.MethodPost, base+"/"+result.ID+"/read"+query, `{"approved":true}`, jsonHeaders())
	if replay.Code == 200 || reads != 1 {
		t.Fatal("replayed user approval")
	}
	prepared = doRequest(router, http.MethodPost, base+query, `{"session_id":"session","path":"/tmp/data.dat","viewer_id":"data"}`, jsonHeaders())
	if json.Unmarshal(prepared.Body.Bytes(), &result) != nil || !result.ApprovalRequired || prepared.Code != 200 {
		t.Fatal(prepared.Body)
	}
	call := func(op, body string, want int) string {
		r := doRequest(router, http.MethodPost, base+"/"+result.ID+"/"+op+query, body, jsonHeaders())
		if r.Code != want {
			t.Fatalf("%s: %d %q", op, r.Code, r.Body)
		}
		return r.Body.String()
	}
	const approve = `{"approved":true}`
	const section = `{"offset":2,"length":2}`
	call("range", section, 403)
	call("read", approve, 403)
	call("approve", approve, 204)
	call("approve", approve, 403)
	call("range", `{"offset":3,"length":2}`, 403)
	if call("range", section, 200) != "sh\x00" || call("range", `{"offset":0,"length":1}`, 200) != "m\x00" || reads != 3 {
		t.Fatal("incorrect range transfer")
	}

}
