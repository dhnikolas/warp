package tui

import (
	"testing"
	"time"
)

func TestLogWriterWriteIsNonBlocking(t *testing.T) {
	lw := &logWriter{logs: make(chan string, 2)}

	done := make(chan struct{})
	go func() {
		defer close(done)
		for i := 0; i < 1000; i++ {
			n, err := lw.Write([]byte("line\n"))
			if err != nil || n != 5 {
				t.Errorf("unexpected write result: n=%d err=%v", n, err)
				return
			}
		}
	}()

	select {
	case <-done:
	case <-time.After(500 * time.Millisecond):
		t.Fatal("logWriter.Write blocked when channel was full")
	}
}
