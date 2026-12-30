package acp

import (
	"bytes"
	"io"
	"sync"
)

// promptFrameMethod matches the method member of an encoded session/prompt
// frame. Quotes inside prompt text are escaped, so text cannot match it.
var promptFrameMethod = []byte(`"method":"session/prompt"`)

// promptFrameWriter reports when a session/prompt frame has been written to the
// agent. The SDK writes each frame with one Write call.
type promptFrameWriter struct {
	io.Writer
	mu      sync.Mutex
	written func()
}

// notifyNextPrompt sets the callback for the next session/prompt frame.
func (w *promptFrameWriter) notifyNextPrompt(written func()) {
	w.mu.Lock()
	defer w.mu.Unlock()
	w.written = written
}

func (w *promptFrameWriter) Write(frame []byte) (int, error) {
	n, err := w.Writer.Write(frame)
	if err != nil || !bytes.Contains(frame, promptFrameMethod) {
		return n, err
	}
	w.mu.Lock()
	written := w.written
	w.written = nil
	w.mu.Unlock()
	if written != nil {
		written()
	}
	return n, nil
}
