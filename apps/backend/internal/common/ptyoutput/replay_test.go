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
