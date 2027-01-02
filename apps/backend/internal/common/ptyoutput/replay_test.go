package ptyoutput

import (
	"bytes"
	"testing"
)

func TestStripReplay(t *testing.T) {
	tests := []struct {
		name  string
		input []byte
		want  []byte
	}{
		{
			name:  "preserves ordinary output",
			input: []byte("before\r\n\x1b[32mgreen\x1b[0m"),
			want:  []byte("before\r\n\x1b[32mgreen\x1b[0m"),
		},
		{
			name:  "removes clipboard request terminated by BEL",
			input: []byte("before\x1b]52;c;Y29weQ==\aafter"),
			want:  []byte("beforeafter"),
		},
		{
			name:  "removes clipboard request terminated by ST",
			input: []byte("before\x1b]52;c;Y29weQ==\x1b\\after"),
			want:  []byte("beforeafter"),
		},
		{
			name:  "removes complete requests and preserves incomplete request at end",
			input: []byte("\x1b]52;c;YQ==\a\x1b]52;c;Yg==\x1b\\tail\x1b]52;c;"),
			want:  []byte("tail\x1b]52;c;"),
		},
		{
			name:  "keeps output after a request that another sequence ends",
			input: []byte("a\x1b]52;c;Y29weQ==\x1b[31mred\x1b[0m\r\nbell\aend"),
			want:  []byte("a\x1b[31mred\x1b[0m\r\nbell\aend"),
		},
		{
			name:  "keeps output after a cancelled request",
			input: []byte("a\x1b]52;c;Y29w\x18shown\aend"),
			want:  []byte("a\x18shown\aend"),
		},
		{
			name:  "removes requests with C1 controls and a padded identifier",
			input: []byte("a\u009d52;c;YQ==\ab\x1b]052;c;YQ==\u009cc"),
			want:  []byte("abc"),
		},
		{
			name:  "keeps other OSC sequences",
			input: []byte("\x1b]0;title\a\x1b]520;x\a\x1b]5"),
			want:  []byte("\x1b]0;title\a\x1b]520;x\a\x1b]5"),
		},
		{
			name: "removes known query responses",
			input: []byte("a\x1b]11;rgb:1f1f/1f1f/1f1f\x1b\\b" +
				"\x1b]11;rgb:ffff/ffff/ffff\ac\x1b[?1;2cd\x1b[5;1Re"),
			want: []byte("abcde"),
		},
		{
			name:  "preserves incomplete OSC 52 without changing bytes",
			input: []byte("\x1b]52;c;payload"),
			want:  []byte("\x1b]52;c;payload"),
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := StripReplay(tt.input); !bytes.Equal(got, tt.want) {
				t.Errorf("StripReplay(%q) = %q, want %q", tt.input, got, tt.want)
			}
		})
	}
}
