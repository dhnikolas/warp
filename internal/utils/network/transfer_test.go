package network

import (
	"bytes"
	"io"
	"net"
	"testing"
)

func TestTransferNoRaceAndCleansUpPipe(t *testing.T) {
	c1Local, c1Remote := net.Pipe()
	c2Local, c2Remote := net.Pipe()

	done := make(chan struct{})
	go func() {
		defer close(done)
		Transfer(c1Remote, c2Local)
	}()

	payload := []byte("GET / HTTP/1.1\r\nHost: example.com\r\n\r\n")
	go func() {
		_, _ = c1Local.Write(payload)
		_ = c1Local.Close()
	}()

	got, err := io.ReadAll(c2Remote)
	if err != nil {
		t.Fatalf("read from c2Remote: %v", err)
	}
	_ = c2Remote.Close()
	<-done

	if !bytes.Equal(got, payload) {
		t.Fatalf("payload mismatch: got %q want %q", got, payload)
	}
	if len(List()) != 0 {
		t.Fatalf("expected 0 open pipes after Transfer, got %d", len(List()))
	}
}
