package lifecycle

import (
	"net/http"
	"testing"

	"github.com/stretchr/testify/require"
	sprites "github.com/superfly/sprites-go"
	spritesv2 "github.com/superfly/sprites-go/v2"
)

func TestSafeSpriteCommandErrorRetainsRetryableHTTPStatus(t *testing.T) {
	for _, test := range []struct {
		status    int
		transient bool
	}{
		{status: 403, transient: false},
		{status: 429, transient: true},
		{status: 503, transient: true},
	} {
		for _, sdk := range []string{"v1", "v2"} {
			t.Run(http.StatusText(test.status)+"/sdk-"+sdk, func(t *testing.T) {
				var source error
				if sdk == "v1" {
					source = &sprites.APIError{StatusCode: test.status}
				} else {
					source = &spritesv2.Error{StatusCode: test.status}
				}
				first := safeSpriteCommandError(source)
				second := safeSpriteCommandError(first)

				require.Equal(t, test.transient, isTransientUploadError(first))
				require.Equal(t, test.transient, isTransientUploadError(second))
			})
		}
	}
}
