package plugins

import (
	"bytes"
	"encoding/json"
	"errors"
	"io"
	"net/http/httptest"
	"testing"
	"testing/iotest"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
	"github.com/kandev/kandev/internal/auth/authn"
	"github.com/kandev/kandev/internal/plugins/pkgtar"
	"github.com/stretchr/testify/require"
)

type zeroUpload struct{}

func (zeroUpload) Read(buf []byte) (int, error) {
	clear(buf)
	return len(buf), nil
}

func TestUIOnlyPackageReadErrors(t *testing.T) {
	s, _, _ := newTestService(t)
	s.workbenchEnabled = true
	s.uiOnly.floor = "9.0.0"
	ctrl := &Controller{svc: s, log: s.log}
	readerErr := errors.New("upload disconnected")
	for _, test := range []struct {
		reader io.Reader
		want   error
		status int
	}{
		{iotest.ErrReader(readerErr), readerErr, 500},
		{io.LimitReader(zeroUpload{}, pkgtar.MaxPackageBytes+1), pkgtar.ErrPackageTooLarge, 400},
	} {
		_, err := s.routePackage(t.Context(), test.reader, "upload")
		require.ErrorIs(t, err, test.want)
		response := httptest.NewRecorder()
		ctx, _ := gin.CreateTestContext(response)
		ctrl.writeInstallError(ctx, err)
		require.Equal(t, test.status, response.Code)
	}
}

func TestUIOnlyInstallHTTPConflicts(t *testing.T) {
	s, _, _ := newTestService(t)
	s.workbenchEnabled = true
	s.uiOnly.floor = "9.0.0"
	s.SetKandevVersion("9.0.0")
	ctrl := &Controller{svc: s, log: s.log}
	operator := authn.WithIdentity(t.Context(), operatorUI)
	installStatus := func(version string, actor authn.Identity, status int) {
		t.Helper()
		ctx := authn.WithIdentity(t.Context(), actor)
		_, err := s.Install(ctx, bytes.NewReader(uiArchive(t, version)))
		require.Error(t, err)
		response := httptest.NewRecorder()
		ginCtx, _ := gin.CreateTestContext(response)
		ctrl.writeInstallError(ginCtx, err)
		require.Equal(t, status, response.Code)
	}
	member := operatorUI
	member.Role = authn.Role("member")
	installStatus("1.0.0", member, 403)
	_, err := s.Install(operator, bytes.NewReader(uiArchive(t, "2.0.0")))
	require.NoError(t, err)
	installStatus("3.0.0", operatorUI, 409)
	r := readUI(t, s)
	_, err = s.mutateUI(operator, r.ID, "promote", beginUI(t, s, r, "trial", r.Pending))
	require.NoError(t, err)
	installStatus("1.0.0", operatorUI, 409)
}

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
	s.workbenchEnabled = true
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
