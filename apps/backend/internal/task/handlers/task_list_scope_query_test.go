package handlers

import (
	"net/http"
	"net/http/httptest"
	"net/url"
	"reflect"
	"strconv"
	"testing"

	"github.com/gin-gonic/gin"
)

func scopeContext(t *testing.T, values []string) (*gin.Context, *httptest.ResponseRecorder) {
	t.Helper()
	gin.SetMode(gin.TestMode)
	q := url.Values{"workflow_id": values}
	rec := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(rec)
	c.Request = httptest.NewRequest(http.MethodGet, "/?"+q.Encode(), nil)
	return c, rec
}

func TestScopeQueryIDsNormalizesRepeatedValues(t *testing.T) {
	c, _ := scopeContext(t, []string{" a ", "", "b", "a"})
	got, ok := scopeQueryIDs(c, "workflow_id")
	if !ok || !reflect.DeepEqual(got, []string{"a", "b"}) {
		t.Fatalf("got %#v ok=%v", got, ok)
	}
}

func TestScopeQueryIDsRejectsMoreThanLimitDistinctValues(t *testing.T) {
	values := make([]string, maxListScopeIDs+1)
	for i := range values {
		values[i] = "w" + strconv.Itoa(i)
	}
	c, rec := scopeContext(t, values)
	if _, ok := scopeQueryIDs(c, "workflow_id"); ok || rec.Code != http.StatusBadRequest {
		t.Fatalf("ok=%v code=%d, want 400", ok, rec.Code)
	}
	// Duplicates collapse before the limit applies.
	dup := append(values[:maxListScopeIDs:maxListScopeIDs], values[:maxListScopeIDs]...)
	c, _ = scopeContext(t, dup)
	if ids, ok := scopeQueryIDs(c, "workflow_id"); !ok || len(ids) != maxListScopeIDs {
		t.Fatalf("len=%d ok=%v", len(ids), ok)
	}
}
