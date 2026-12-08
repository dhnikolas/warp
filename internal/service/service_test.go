package service

import (
	"context"
	"testing"
	"time"

	"github.com/miekg/dns"
)

type dummyProto struct{}

func (dummyProto) Domains() []string                                   { return nil }
func (dummyProto) LookupHost(_ context.Context, req *dns.Msg) *dns.Msg { return req }

func TestRoutesPrefixLookup(t *testing.T) {
	p := dummyProto{}
	r := &Routes{list: make(map[string]Protocol)}

	pref, ok := parseRoutePrefix("100.65.0.0/16")
	if !ok {
		t.Fatal("expected valid prefix")
	}
	r.list["100.65.0.0/16"] = p
	r.prefixes = append(r.prefixes, routeEntry{prefix: pref, proto: p})

	if got := r.get("100.65.41.114"); got == nil {
		t.Fatal("expected route match for 100.65.41.114")
	}
	if got := r.get("10.0.0.1"); got != nil {
		t.Fatalf("expected no match for 10.0.0.1, got %v", got)
	}
}

func TestTransportHandlerFinishExitsRun(t *testing.T) {
	h := newTunTransportHandler(&Routes{list: make(map[string]Protocol)}, &Traffic{}, nil, "192.255.255.1", false, false)
	done := make(chan struct{})
	go func() {
		defer close(done)
		h.run(context.Background())
	}()

	h.finish()

	select {
	case <-done:
	case <-time.After(500 * time.Millisecond):
		t.Fatal("tunTransportHandler.run did not exit after finish()")
	}
}
