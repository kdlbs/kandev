package plugins

import (
	"bytes"
	"encoding/json"
	"net/http/httptest"
	"testing"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
	"github.com/kandev/kandev/internal/auth/authn"
	"github.com/stretchr/testify/require"
)

func uiRouter(s *Service, actor *authn.Identity) *gin.Engine {
	r := gin.New()
	r.Use(func(c *gin.Context) { authn.SetOnGin(c, *actor) })
	RegisterRoutes(r, s, nil, s.log)
	return r
}

func uiRequest(r *gin.Engine, method, path string, body any) *httptest.ResponseRecorder {
	b, _ := json.Marshal(body)
	req := httptest.NewRequest(method, "/api/plugins/"+path, bytes.NewReader(b))
	req.Header.Set("Content-Type", "application/json")
	w := httptest.NewRecorder()
	r.ServeHTTP(w, req)
	return w
}

// @covers AC-PLUGINS-UI-ONLY-002.1
func TestUIOnlyAdmission(t *testing.T) {
	s, _, rt := newTestService(t)
	actor := operatorUI
	ctx := authn.WithIdentity(t.Context(), actor)
	data := uiArchive(t, "1.0.0")
	s.SetKandevVersion("9.0.0")
	_, err := s.Install(ctx, bytes.NewReader(data))
	require.Error(t, err)
	require.Equal(t, 404, uiRequest(uiRouter(s, &actor), "GET", "ui-only/v1/active", nil).Code)
	s.uiOnly.floor = "9.0.0"
	r := uiRouter(s, &actor)
	require.Equal(t, 200, uiRequest(r, "GET", "ui-only/v1/active", nil).Code)
	for _, host := range []string{"dev", "8.9.9", ""} {
		s.SetKandevVersion(host)
		_, err = s.Install(ctx, bytes.NewReader(data))
		require.Error(t, err)
	}
	s.SetKandevVersion("9.0.0")
	rec, err := s.Install(ctx, bytes.NewReader(data))
	require.NoError(t, err)
	req := map[string]any{"Installation": rec.InstallationID, "Revision": 1, "Digest": uiHash(data), "Operation": uuid.NewString()}
	const prefix = "outline/ui-only/"
	for _, path := range []string{"outline/ui/index.js", "outline/bundle"} {
		require.NotEqual(t, 200, uiRequest(r, "GET", path, nil).Code)
	}
	actor.Role = authn.Role("member")
	actor.MappedOrgAdmin = true
	require.Equal(t, 403, uiRequest(r, "POST", prefix+"trial", req).Code)
	actor = operatorUI
	w := uiRequest(r, "POST", prefix+"trial", req)
	require.Equal(t, 200, w.Code)
	var reply struct{ Handle string }
	require.NoError(t, json.Unmarshal(w.Body.Bytes(), &reply))
	require.NotEmpty(t, reply.Handle)
	req["Handle"] = reply.Handle
	actor.SessionID = "other"
	require.Equal(t, 409, uiRequest(r, "POST", prefix+"entry", req).Code)
	actor = operatorUI
	w = uiRequest(r, "POST", prefix+"entry", req)
	require.Equal(t, "export default '1.0.0'", w.Body.String())
	require.Contains(t, w.Header().Get("Cache-Control"), "no-store")
	actor.Role = authn.Role("member")
	require.Equal(t, 403, uiRequest(r, "POST", prefix+"promote", req).Code)
	require.Empty(t, s.ActiveUIPlugins())
	require.False(t, rt.Running("outline"))
}
