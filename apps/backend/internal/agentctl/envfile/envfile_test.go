package envfile

import (
	"errors"
	"testing"
)

const sample = "# comment\n" +
	"\n" +
	"API_URL=https://example.test # trailing\n" +
	"export TOKEN='abc def'\n" +
	"  QUOTED=\"a \\\"b\\\" c\"\n" +
	"CERT=\"line1\n" +
	"line2\"\n" +
	"API_URL=second\n" +
	"not a valid line\n" +
	"EMPTY=\n" +
	"LAST=no-newline"

func TestParseEntries(t *testing.T) {
	entries := Parse([]byte(sample))
	want := []Entry{
		{Key: "API_URL", Value: "https://example.test", Line: 3, Editable: true},
		{Key: "TOKEN", Value: "abc def", Line: 4, Editable: true},
		{Key: "QUOTED", Value: `a "b" c`, Line: 5, Editable: true},
		{Key: "CERT", Value: "", Line: 6, Editable: false, Reason: ReasonMultiline},
		{Key: "API_URL", Value: "second", Line: 8, Editable: true},
		{Key: "EMPTY", Value: "", Line: 10, Editable: true},
		{Key: "LAST", Value: "no-newline", Line: 11, Editable: true},
	}
	if len(entries) != len(want) {
		t.Fatalf("got %d entries %+v, want %d", len(entries), entries, len(want))
	}
	for i := range want {
		if entries[i] != want[i] {
			t.Errorf("entry %d = %+v, want %+v", i, entries[i], want[i])
		}
	}
}

func TestEffectiveKeepsLastDefinition(t *testing.T) {
	effective := Effective(Parse([]byte(sample)))
	if len(effective) != 6 {
		t.Fatalf("got %d effective entries: %+v", len(effective), effective)
	}
	for _, entry := range effective {
		if entry.Key == "API_URL" && entry.Value != "second" {
			t.Fatalf("API_URL = %q, want last definition", entry.Value)
		}
	}
}

func TestApplyWithoutOpsIsByteIdentical(t *testing.T) {
	out, err := Apply([]byte(sample), nil)
	if err != nil {
		t.Fatal(err)
	}
	if string(out) != sample {
		t.Fatalf("round trip changed content:\n%q", out)
	}
}

func TestApplySetPreservesStyleAndOtherLines(t *testing.T) {
	cases := []struct {
		name, in, key, value, want string
	}{
		{"unquoted keeps comment", "A=1 # note\nB=2\n", "A", "new", "A=new # note\nB=2\n"},
		{"single quote kept", "export T='x'\n", "T", "y z", "export T='y z'\n"},
		{"single quote falls back to double", "T='x'\n", "T", "it's", "T=\"it's\"\n"},
		{"double quote escapes", "  D=\"x\"\r\n", "D", "a\"b", "  D=\"a\\\"b\"\r\n"},
		{"unsafe unquoted becomes quoted", "U=1\n", "U", "a b", "U=\"a b\"\n"},
		{"newline value is escaped", "U=1\n", "U", "a\nb", "U=\"a\\nb\"\n"},
		{"last definition edited", "K=1\nK=2\n", "K", "3", "K=1\nK=3\n"},
		{"append new key", "A=1\n", "NEW", "v", "A=1\nNEW=v\n"},
		{"append adds missing newline", "A=1", "NEW", "v", "A=1\nNEW=v\n"},
		{"append to empty file", "", "NEW", "v", "NEW=v\n"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			out, err := Apply([]byte(tc.in), []Op{{Op: OpSet, Key: tc.key, Value: tc.value}})
			if err != nil {
				t.Fatal(err)
			}
			if string(out) != tc.want {
				t.Fatalf("got %q, want %q", out, tc.want)
			}
		})
	}
}

func TestApplyRemoveDeletesEveryDefinitionIncludingMultiline(t *testing.T) {
	in := "A=1\nCERT=\"x\ny\"\nB=2\nA=3\n"
	out, err := Apply([]byte(in), []Op{{Op: OpRemove, Key: "A"}, {Op: OpRemove, Key: "CERT"}})
	if err != nil {
		t.Fatal(err)
	}
	if string(out) != "B=2\n" {
		t.Fatalf("got %q", out)
	}
}

func TestApplyRejectsInvalidOps(t *testing.T) {
	cases := []struct {
		name string
		op   Op
		want error
	}{
		{"invalid key", Op{Op: OpSet, Key: "1BAD", Value: "x"}, ErrInvalidKey},
		{"unknown op", Op{Op: "replace", Key: "A"}, ErrInvalidOp},
		{"multiline set", Op{Op: OpSet, Key: "CERT", Value: "x"}, ErrNotEditable},
		{"nul value", Op{Op: OpSet, Key: "A", Value: "a\x00b"}, ErrInvalidValue},
		{"remove missing", Op{Op: OpRemove, Key: "MISSING"}, ErrKeyNotFound},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			_, err := Apply([]byte("A=1\nCERT=\"x\ny\"\n"), []Op{tc.op})
			if !errors.Is(err, tc.want) {
				t.Fatalf("err = %v, want %v", err, tc.want)
			}
		})
	}
}

func TestValidKey(t *testing.T) {
	for _, key := range []string{"A", "_A1", "npm_token"} {
		if !ValidKey(key) {
			t.Errorf("ValidKey(%q) = false", key)
		}
	}
	for _, key := range []string{"", "1A", "A-B", "A B", string(make([]byte, 257))} {
		if ValidKey(key) {
			t.Errorf("ValidKey(%q) = true", key)
		}
	}
}
