package main

import (
	"reflect"
	"testing"
)

func TestPreviewScriptLinesRecognizesOrderedContextScript(t *testing.T) {
	prompt := "e2e:await_file(\"/tmp/first\")\ne2e:context_window(120000, 1000000)\n" +
		"e2e:await_file(\"/tmp/final\")\ne2e:message(\"Ordered reply.\")"
	got := previewScriptLines(prompt)
	want := []string{
		"e2e:await_file(\"/tmp/first\")",
		"e2e:context_window(120000, 1000000)",
		"e2e:await_file(\"/tmp/final\")",
		"e2e:message(\"Ordered reply.\")",
	}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("previewScriptLines = %#v, want %#v", got, want)
	}
	if lines := previewScriptLines("/e2e:simple-message"); lines != nil {
		t.Fatalf("previewScriptLines(simple) = %#v, want nil", lines)
	}
}
