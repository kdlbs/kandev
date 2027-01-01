package docker

import (
	"encoding/base64"
	"net/http"
	"strings"
	"testing"

	"github.com/stretchr/testify/require"
)

func TestContainerPathExistsDistinguishesMissingContainer(t *testing.T) {
	for _, tc := range []struct {
		name             string
		archive, inspect int
		exists, failed   bool
	}{
		{"present", 200, 200, true, false},
		{"absent path", 404, 200, false, false},
		{"absent container", 404, 404, false, true},
		{"unavailable container", 404, 500, false, true},
		{"denied", 403, 200, false, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			c := newArchiveTestClient(t, func(w http.ResponseWriter, r *http.Request) {
				if strings.HasSuffix(r.URL.Path, "/archive") {
					w.Header().Set("X-Docker-Container-Path-Stat", base64.StdEncoding.EncodeToString([]byte(`{"name":"delivery.bbolt"}`)))
					w.WriteHeader(tc.archive)
					return
				}
				if strings.HasSuffix(r.URL.Path, "/json") {
					w.Header().Set("Content-Type", "application/json")
					w.WriteHeader(tc.inspect)
					_, _ = w.Write([]byte(`{"Id":"container","State":{"Status":"running"}}`))
					return
				}
				t.Errorf("unexpected request: %s %s", r.Method, r.URL.Path)
			})
			exists, err := c.ContainerPathExists(t.Context(), "container", "/journal/delivery.bbolt")
			require.Equal(t, tc.failed, err != nil)
			require.Equal(t, tc.exists, exists)
		})
	}
}
