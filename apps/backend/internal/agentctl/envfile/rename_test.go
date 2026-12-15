package envfile

import (
	"errors"
	"testing"
)

func TestApplyRenameKeepsPositionAndStyle(t *testing.T) {
	content := "# c\r\nexport  QUOTED = \"a # b\"\r\nAPI_URL=x\r\nQUOTED=again\r\nCERT=\"l1\r\nl2\"\r\n"
	got, err := Apply([]byte(content), []Op{
		{Op: OpRename, Key: "QUOTED", NewKey: "RENAMED"},
		{Op: OpRename, Key: "CERT", NewKey: "PEM"},
	})
	if err != nil {
		t.Fatalf("Apply: %v", err)
	}
	want := "# c\r\nexport  RENAMED = \"a # b\"\r\nAPI_URL=x\r\nRENAMED=again\r\nPEM=\"l1\r\nl2\"\r\n"
	if string(got) != want {
		t.Errorf("got %q, want %q", got, want)
	}
}

func TestApplyRenameRejectsExistingOrMissingKey(t *testing.T) {
	content := []byte("A=1\nB=2\n")
	if _, err := Apply(content, []Op{{Op: OpRename, Key: "A", NewKey: "B"}}); !errors.Is(err, ErrKeyExists) {
		t.Errorf("rename onto B: err = %v, want ErrKeyExists", err)
	}
	if _, err := Apply(content, []Op{{Op: OpRename, Key: "C", NewKey: "D"}}); !errors.Is(err, ErrKeyNotFound) {
		t.Errorf("rename missing: err = %v, want ErrKeyNotFound", err)
	}
	if _, err := Apply(content, []Op{{Op: OpRename, Key: "A", NewKey: "1X"}}); !errors.Is(err, ErrInvalidKey) {
		t.Errorf("rename to invalid: err = %v, want ErrInvalidKey", err)
	}
}

func TestApplySetAppendsWithFileLineEnding(t *testing.T) {
	got, err := Apply([]byte("A=1\r\nB=2"), []Op{{Op: OpSet, Key: "C", Value: "3"}})
	if err != nil {
		t.Fatalf("Apply: %v", err)
	}
	if want := "A=1\r\nB=2\r\nC=3\r\n"; string(got) != want {
		t.Errorf("got %q, want %q", got, want)
	}
}

func TestEmptyValueWithCommentKeepsComment(t *testing.T) {
	content := "A= # note\r\nB=\t# tab note\nC=#literal\n"
	entries := Parse([]byte(content))
	if entries[0].Value != "" || entries[1].Value != "" || entries[2].Value != "#literal" {
		t.Fatalf("entries = %+v", entries)
	}
	got, err := Apply([]byte(content), []Op{{Op: OpSet, Key: "A", Value: "x"}, {Op: OpSet, Key: "B", Value: "y"}})
	if err != nil {
		t.Fatalf("Apply: %v", err)
	}
	if want := "A=x # note\r\nB=y\t# tab note\nC=#literal\n"; string(got) != want {
		t.Errorf("got %q, want %q", got, want)
	}
}
