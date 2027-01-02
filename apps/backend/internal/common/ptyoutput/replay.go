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

// StripReplay removes clipboard requests and terminal query responses from
// retained output before it is sent to a newly connected terminal.
func StripReplay(data []byte) []byte {
	return terminalResponsePattern.ReplaceAll(stripOSC52(data), nil)
}

// stripOSC52 recognizes the forms that xterm accepts: 7-bit and C1 controls,
// and an identifier with leading zeros.
func stripOSC52(data []byte) []byte {
	var output []byte
	kept := 0
	for index := 0; index < len(data); {
		payload := osc52Payload(data, index)
		if payload < 0 {
			index++
			continue
		}
		end := osc52End(data, payload)
		if end < 0 {
			break
		}
		output = append(output, data[kept:index]...)
		kept, index = end, end
	}
	if kept == 0 {
		return data
	}
	return append(output, data[kept:]...)
}

// osc52Payload returns the offset after an OSC 52 introducer at index, or -1.
func osc52Payload(data []byte, index int) int {
	rest := data[index:]
	if !bytes.HasPrefix(rest, []byte("\x1b]")) && !bytes.HasPrefix(rest, []byte("\u009d")) {
		return -1
	}
	identifier := index + 2
	for identifier < len(data) && data[identifier] == '0' {
		identifier++
	}
	if !bytes.HasPrefix(data[identifier:], []byte("52;")) {
		return -1
	}
	return identifier + len("52;")
}

// osc52End returns where output continues after the request, or -1 while the
// request is incomplete. A cancel or the start of another sequence also ends
// it and stays in the output.
func osc52End(data []byte, offset int) int {
	for index := offset; index < len(data); index++ {
		switch data[index] {
		case '\a':
			return index + 1
		case 0x18, 0x1a:
			return index
		case 0xc2:
			if index+1 < len(data) && data[index+1] == 0x9c {
				return index + 2
			}
		case '\x1b':
			if index+1 == len(data) {
				return -1
			}
			if data[index+1] == '\\' {
				return index + 2
			}
			return index
		}
	}
	return -1
}
