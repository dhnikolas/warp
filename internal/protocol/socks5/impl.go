package socks5

import (
	"context"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net"
	"strconv"
	"sync"
	"time"

	"github.com/miekg/dns"
	"golang.org/x/net/proxy"

	"github.com/merzzzl/warp/internal/utils/log"
	"github.com/merzzzl/warp/internal/utils/network"
)

const (
	dialTimeout = 10 * time.Second
	dnsTimeout  = 5 * time.Second
)

type Config struct {
	User     string   `yaml:"user"`
	Password string   `yaml:"password"`
	Host     string   `yaml:"host"`
	Domains  []string `yaml:"domains"`
	IPs      []string `yaml:"ips"`
	DNS      []string `yaml:"dns"`
}

type Protocol struct {
	host     string
	dialer   proxy.Dialer
	dialerMu sync.RWMutex
	auth     *proxy.Auth
	domains  []string
	dns      []string
	ips      []string
	mx       sync.Mutex
}

func newSOCKS5Dialer(host string, auth *proxy.Auth) (proxy.Dialer, error) {
	baseDialer := &net.Dialer{
		Timeout:   dialTimeout,
		KeepAlive: 30 * time.Second,
	}

	return proxy.SOCKS5("tcp", host, auth, baseDialer)
}

func New(cfg *Config) (*Protocol, error) {
	var auth *proxy.Auth

	if cfg.User != "" && cfg.Password != "" {
		auth = &proxy.Auth{
			User:     cfg.User,
			Password: cfg.Password,
		}
	}

	dialer, err := newSOCKS5Dialer(cfg.Host, auth)
	if err != nil {
		return nil, err
	}

	slog.Debug("open connection", "url", fmt.Sprintf("%s", cfg.Host))

	return &Protocol{
		host:    cfg.Host,
		auth:    auth,
		dns:     cfg.DNS,
		dialer:  dialer,
		domains: cfg.Domains,
		ips:     cfg.IPs,
	}, nil
}

func (p *Protocol) getDialer() proxy.Dialer {
	p.dialerMu.RLock()
	d := p.dialer
	p.dialerMu.RUnlock()
	return d
}

func (p *Protocol) dial(n, addr string) (net.Conn, error) {
	for i := 0; ; i++ {
		slog.Debug("open dial", "attempt", strconv.Itoa(i), "dest", addr, "type", n)

		conn, err := p.getDialer().Dial(n, addr)
		if err == nil || i == 2 {
			return conn, err
		}

		if _, ok := err.(net.Error); ok {
			return nil, err
		}

		slog.Warn("reopen connection", "dest", addr, "type", n, "url", fmt.Sprintf("%s", p.host), "error", err)

		if !p.mx.TryLock() {
			time.Sleep(1 * time.Second)

			continue
		}

		dialer, err := newSOCKS5Dialer(p.host, p.auth)
		if err != nil {
			slog.Error("failed to open socks5 tunnel", "error", err)

			p.mx.Unlock()

			return nil, err
		}

		p.dialerMu.Lock()
		p.dialer = dialer
		p.dialerMu.Unlock()

		p.mx.Unlock()

		time.Sleep(1 * time.Second)
	}
}

func (p *Protocol) Domains() []string {
	return p.domains
}

func (p *Protocol) FixedIPs() []string {
	return p.ips
}

func (p *Protocol) lookupServer(addr string, req *dns.Msg) (*dns.Msg, bool) {
	dnsConn, err := p.dial("tcp", addr+":53")
	if err != nil {
		slog.Error("handle dns req", append([]any{"server", addr, "error", err}, log.DNSAttrs(req)...)...)

		return nil, false
	}

	co := &dns.Conn{Conn: dnsConn}
	defer co.Close()

	_ = co.SetDeadline(time.Now().Add(dnsTimeout))

	if err := co.WriteMsg(req); err != nil {
		slog.Error("write dns req", append([]any{"server", addr, "error", err}, log.DNSAttrs(req)...)...)

		return nil, false
	}

	rsp, err := co.ReadMsg()
	if err != nil {
		slog.Error("read dns req", append([]any{"server", addr, "error", err}, log.DNSAttrs(req)...)...)

		return nil, false
	}

	slog.Debug("handle dns req", append([]any{"server", addr}, log.DNSAttrs(req)...)...)

	if len(rsp.Answer) == 0 {
		return nil, false
	}

	return rsp, true
}

func (p *Protocol) LookupHost(_ context.Context, req *dns.Msg) *dns.Msg {
	for _, addr := range p.dns {
		if rsp, ok := p.lookupServer(addr, req); ok {
			return rsp
		}
	}

	return req
}

func (p *Protocol) HandleTCP(conn net.Conn) {
	remoteConn, err := p.dial(conn.LocalAddr().Network(), conn.LocalAddr().String())
	if err != nil {
		if !errors.Is(err, io.EOF) {
			slog.Warn("handle conn", "dest", conn.LocalAddr().String(), "type", conn.LocalAddr().Network(), "error", err)
		}

		return
	}

	slog.Info("handle conn", "dest", conn.LocalAddr().String(), "type", conn.LocalAddr().Network())

	network.Transfer(conn, remoteConn)
}
