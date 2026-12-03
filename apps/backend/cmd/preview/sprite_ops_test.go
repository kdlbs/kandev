package main

import (
	"bytes"
	"testing"
)

func TestSplitBundlePartsPreservesBytes(t *testing.T) {
	data := bytes.Repeat([]byte("kandev"), 10)
	parts := splitBundleParts(data, 7)
	if len(parts) != 9 {
		t.Fatalf("part count = %d, want 9", len(parts))
	}
	var joined []byte
	for _, part := range parts {
		if len(part) > 7 {
			t.Fatalf("part length = %d, want <= 7", len(part))
		}
		joined = append(joined, part...)
	}
	if !bytes.Equal(joined, data) {
		t.Fatal("split parts do not preserve bundle bytes")
	}
}

func TestSplitBundlePartsKeepsSinglePart(t *testing.T) {
	data := []byte("small")
	parts := splitBundleParts(data, 16)
	if len(parts) != 1 || !bytes.Equal(parts[0], data) {
		t.Fatalf("parts = %d, want one exact part", len(parts))
	}
}
