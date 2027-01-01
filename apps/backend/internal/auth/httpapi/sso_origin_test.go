package httpapi

import "testing"

func TestRequestOriginMatchesRejectsEmptyValue(t *testing.T) {
	if requestOriginMatches("", "") {
		t.Fatal("empty request origin matched an empty canonical origin")
	}
	if requestOriginMatches("https://kandev.example", "") {
		t.Fatal("non-empty request origin matched an empty canonical origin")
	}
}
