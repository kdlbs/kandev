package wire

import "testing"

func TestParseLinkURL(t *testing.T) {
	pairing, code, err := ParseLinkURL("https://kandev.example.com/base/m/K7DM2X")
	if err != nil || pairing != "https://kandev.example.com/base" || code != "k7dm2x" {
		t.Fatalf("got %q %q %v", pairing, code, err)
	}
	for _, bad := range []string{"https://kandev.example.com/k7dm2x", "http://public.example.com/m/k7dm2x", "https://kandev.example.com/m/", "https://kandev.example.com/m/a/b"} {
		if _, _, err := ParseLinkURL(bad); err == nil {
			t.Errorf("ParseLinkURL(%q) accepted", bad)
		}
	}
}
