package plugins

import (
	"fmt"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/gin-gonic/gin"
	"github.com/kandev/kandev/internal/plugins/pkgtar"
)

func TestInstallSizeErrorReturnsBadRequest(t *testing.T) {
	for _, err := range []error{
		fmt.Errorf("extract: %w", pkgtar.ErrPackageTooLarge),
		fmt.Errorf("%w: %w", pkgtar.ErrManifestInvalid, pkgtar.ErrPackageTooLarge),
	} {
		response := httptest.NewRecorder()
		ctx, _ := gin.CreateTestContext(response)
		new(Controller).writeInstallError(ctx, err)
		if response.Code != http.StatusBadRequest {
			t.Fatalf("%v returned HTTP %d", err, response.Code)
		}
	}
}
