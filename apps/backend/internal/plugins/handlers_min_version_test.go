package plugins

import (
	"bytes"
	"encoding/json"
	"net/http"
	"testing"

	"github.com/stretchr/testify/require"
)

func TestInstallHandlerMinKandevVersionReturnsClientError(t *testing.T) {
	t.Run("managed plugin", func(t *testing.T) {
		svc, _, _ := newTestService(t)
		svc.SetKandevVersion("1.0.0")
		router := registerPluginRoutesWithIdentity(t, svc, operatorUI)

		rec := doMultipartInstall(t, router, minKandevVersionPackage(t, "kandev-plugin-newer", "1.0.0", "2.0.0"))
		require.Equal(t, http.StatusBadRequest, rec.Code, rec.Body.String())
		var body map[string]string
		require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &body))
		require.Len(t, body, 1)
		require.Contains(t, body["error"], "2.0.0")
		require.Contains(t, body["error"], "1.0.0")
	})

	t.Run("UI-only plugin", func(t *testing.T) {
		svc, _, _ := newTestService(t)
		svc.workbenchEnabled = true
		svc.uiOnly.floor = "9.0.0"
		svc.SetKandevVersion("8.0.0")
		router := registerPluginRoutesWithIdentity(t, svc, operatorUI)

		rec := doMultipartInstall(t, router, bytes.NewBuffer(uiArchive(t, "1.0.0")))
		require.Equal(t, http.StatusBadRequest, rec.Code, rec.Body.String())
		var body map[string]string
		require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &body))
		require.Len(t, body, 1)
		require.Contains(t, body["error"], "9.0.0")
		require.Contains(t, body["error"], "8.0.0")
	})
}
