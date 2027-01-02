package ptyoutput

import (
	"bytes"
	"regexp"
)

var terminalResponsePattern = regexp.MustCompile(
	`\x1b]11;rgb:[0-9a-fA-F/]+(?:\x1b\\|\x07)` + // OSC 11 (ESC\ or BEL terminator)
		`|\x1b\[\?[0-9;]*c` + // DA1 response
		`|\x1b\[\d+(?:;\d+)?R`, // CPR response
)

var osc52Prefix = []byte("\x1b]52;")

// StripReplay removes clipboard requests and terminal query responses from
// retained output before it is sent to a newly connected terminal.
func StripReplay(data []byte) []byte {
	return terminalResponsePattern.ReplaceAll(stripOSC52(data), nil)
}

func stripOSC52(data []byte) []byte {
	var output []byte
	for offset := 0; offset < len(data); {
		start := bytes.Index(data[offset:], osc52Prefix)
		if start < 0 {
			if output == nil {
				return data
			}
			return append(output, data[offset:]...)
		}
		start += offset
		terminator, size := osc52Terminator(data, start+len(osc52Prefix))
		if terminator < 0 {
			if output == nil {
				return append([]byte(nil), data...)
			}
			return append(output, data[offset:]...)
		}
		if output == nil {
			output = make([]byte, 0, len(data))
		}
		output = append(output, data[offset:start]...)
		offset = terminator + size
	}
	return output
}

func osc52Terminator(data []byte, offset int) (int, int) {
	for index := offset; index < len(data); index++ {
		if data[index] == '\a' {
			return index, 1
		}
		if data[index] == '\x1b' && index+1 < len(data) && data[index+1] == '\\' {
			return index, 2
		}
	}
	return -1, 0
}
