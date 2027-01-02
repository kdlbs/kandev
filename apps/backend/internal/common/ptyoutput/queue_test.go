package ptyoutput

import (
	"bytes"
	"context"
	"errors"
	"io"
	"strings"
	"testing"
	"time"
)

func TestQueuePushCopiesAndJoinsOutput(t *testing.T) {
	queue := NewQueue()
	first := []byte("first ")
	queue.Push(first)
	first[0] = 'X'
	queue.Push([]byte("second"))

	got, err := queue.Next(context.Background())
	if err != nil {
		t.Fatalf("Next() error = %v", err)
	}
	if string(got) != "first second" {
		t.Fatalf("Next() = %q, want %q", got, "first second")
	}
}

func TestQueueNextCapsReadSize(t *testing.T) {
	queue := NewQueue()
	queue.Push(bytes.Repeat([]byte("a"), maxReadBytes+1))

	first, err := queue.Next(context.Background())
	if err != nil {
		t.Fatalf("first Next() error = %v", err)
	}
	if len(first) != maxReadBytes {
		t.Fatalf("first Next() length = %d, want %d", len(first), maxReadBytes)
	}
	second, err := queue.Next(context.Background())
	if err != nil {
		t.Fatalf("second Next() error = %v", err)
	}
	if string(second) != "a" {
		t.Fatalf("second Next() = %q, want %q", second, "a")
	}
}

func TestQueueOverflowResumesAfterFirstLineBreak(t *testing.T) {
	data := overflowInput()
	start := len(data) - retainAfterOverflowBytes
	breakAt := start + 5
	data[breakAt] = '\n'
	for i := breakAt + 1; i < len(data); i++ {
		data[i] = 'b'
	}

	queue := NewQueue()
	queue.Push(data)
	queue.Close()
	got := drainQueue(t, queue)
	want := append([]byte("\x18\x1b[0m"), data[breakAt+1:]...)
	if !bytes.Equal(got, want) {
		t.Fatalf("overflow output does not resume after the first line break: got %d bytes, want %d", len(got), len(want))
	}
}

func TestQueueOverflowResumesAtEscapeWithoutLineBreak(t *testing.T) {
	data := overflowInput()
	start := len(data) - retainAfterOverflowBytes
	escapeAt := start + 19
	data[escapeAt] = 0x1b
	for i := escapeAt + 1; i < len(data); i++ {
		data[i] = 'b'
	}

	queue := NewQueue()
	queue.Push(data)
	queue.Close()
	got := drainQueue(t, queue)
	want := append([]byte("\x18\x1b[0m"), data[escapeAt:]...)
	if !bytes.Equal(got, want) {
		t.Fatalf("overflow output does not resume at the next escape: got %d bytes, want %d", len(got), len(want))
	}
}

func TestQueueOverflowResumesAtUTF8Boundary(t *testing.T) {
	data := overflowInput()
	start := len(data) - retainAfterOverflowBytes
	data[start-1] = 0xe2
	data[start] = 0x98
	data[start+1] = 0x83

	queue := NewQueue()
	queue.Push(data)
	queue.Close()
	got := drainQueue(t, queue)
	want := append([]byte("\x18\x1b[0m"), data[start+2:]...)
	if !bytes.Equal(got, want) {
		t.Fatalf("overflow output does not resume at a UTF-8 boundary: got %d bytes, want %d", len(got), len(want))
	}
}

func TestQueueOverflowKeepsTailWhenFirstLineBreakIsLate(t *testing.T) {
	data := overflowInput()
	data[len(data)-1] = '\n'

	queue := NewQueue()
	queue.Push(data)
	queue.Close()
	got := drainQueue(t, queue)
	if want := len(overflowReset) + retainAfterOverflowBytes; len(got) != want {
		t.Fatalf("overflow kept %d bytes, want %d", len(got), want)
	}
}

func TestQueueReportsDroppedBytes(t *testing.T) {
	queue := NewQueue()
	var dropped []int
	queue.OnDrop = func(bytes int) { dropped = append(dropped, bytes) }
	queue.Push([]byte("fits"))
	queue.Push(overflowInput())
	want := len("fits") + len(overflowInput()) - retainAfterOverflowBytes
	if len(dropped) != 1 || dropped[0] != want {
		t.Fatalf("dropped = %v, want one report of %d", dropped, want)
	}
}

func TestQueueCloseDrainsBeforeEOF(t *testing.T) {
	queue := NewQueue()
	queue.Push([]byte("remaining"))
	queue.Close()

	got, err := queue.Next(context.Background())
	if err != nil || string(got) != "remaining" {
		t.Fatalf("Next() = %q, %v; want remaining, nil", got, err)
	}
	if got, err = queue.Next(context.Background()); !errors.Is(err, io.EOF) || got != nil {
		t.Fatalf("Next() after drain = %q, %v; want nil, EOF", got, err)
	}
}

func TestQueueNextReturnsWhenContextIsCancelled(t *testing.T) {
	queue := NewQueue()
	ctx, cancel := context.WithCancel(context.Background())
	cancel()

	if got, err := queue.Next(ctx); !errors.Is(err, context.Canceled) || got != nil {
		t.Fatalf("Next() = %q, %v; want nil, context.Canceled", got, err)
	}
}

func TestQueuePushDoesNotWaitForSlowViewer(t *testing.T) {
	queue := NewQueue()
	done := make(chan struct{})
	go func() {
		defer close(done)
		queue.Push([]byte(strings.Repeat("x", maxBacklogBytes+1)))
	}()

	select {
	case <-done:
	case <-time.After(5 * time.Second):
		t.Fatal("Push() waited for a viewer that was not reading")
	}
}

func overflowInput() []byte {
	return bytes.Repeat([]byte("a"), maxBacklogBytes+1)
}

func drainQueue(t *testing.T, queue *Queue) []byte {
	t.Helper()
	var got []byte
	for {
		data, err := queue.Next(context.Background())
		if errors.Is(err, io.EOF) {
			return got
		}
		if err != nil {
			t.Fatalf("Next() error = %v", err)
		}
		got = append(got, data...)
	}
}
