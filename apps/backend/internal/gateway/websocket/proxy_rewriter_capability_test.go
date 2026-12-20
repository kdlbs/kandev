package websocket

import (
	"fmt"
	"strings"
	"testing"
	"time"
)

// A shim served for a document request recognizes the document's capability
// only on observed DOM resources while that credential is unexpired, so
// parser-loaded assets keep their original URL. Programmatic requests pass the
// fresh-only flag through norm(), which makes a Fetch/XHR/WebSocket input
// carrying only the document capability gain the fresh credential.
func TestRuntimeShim_DocumentCapabilityScopedToObservedDOMResources(t *testing.T) {
	expiresAt := time.Now().Add(time.Minute).Unix()
	shim := runtimeShim(proxyPrefix, "cap-fresh", "cap-document", expiresAt)
	for _, want := range []struct {
		name     string
		fragment string
	}{
		{"fresh capability constant", `var K="cap-fresh";`},
		{"document capability constant", `var D="cap-document";`},
		{"document expiry constant", fmt.Sprintf(`var DE=%d;`, expiresAt)},
		{
			"expiry-scoped capability match",
			`if(d==='kandev_cap'&&(vd===K||(!f&&vd===D&&DE>Math.floor(Date.now()/1000))))return true`,
		},
		{"DOM rewriter flag", `function r(u,f){`},
		{"fresh append", `if(!hcp(u,f))u+=(u.indexOf('?')===-1?'?':'&')+"kandev_cap="+K`},
		{
			"programmatic fresh-only rewrite",
			`return x.origin+r(x.pathname+(x.search||'')+(x.hash||''),1);`,
		},
	} {
		if !strings.Contains(shim, want.fragment) {
			t.Fatalf("%s is missing from the runtime shim", want.name)
		}
	}
}
