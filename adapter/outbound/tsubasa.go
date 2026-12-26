package outbound

import (
	"context"
	"errors"
	"fmt"
	"net"
	"strconv"
	"strings"
	"time"

	"github.com/AFK-in-RL/tsubasa/crypto"
	"github.com/AFK-in-RL/tsubasa/relay"
	"github.com/metacubex/mihomo/component/dialer"
	C "github.com/metacubex/mihomo/constant"
)

type TsubasaOption struct {
	BasicOption
	Name     string `proxy:"name"`
	Server   string `proxy:"server"`
	Port     int    `proxy:"port"`
	Password string `proxy:"password"`
	UDP      bool   `proxy:"udp,omitempty"`
	Paths    int    `proxy:"paths,omitempty"`
	MTU      int    `proxy:"mtu,omitempty"`
	FEC      bool   `proxy:"fec,omitempty"`
	Obfs     bool   `proxy:"obfs,omitempty"`
}

// The session lives until the adapter is released, independently of each dial.
type Tsubasa struct {
	*Base
	cfg      relay.Config
	lifetime context.Context
	stop     context.CancelFunc
	gate     chan struct{}
	client   *relay.Client // guarded by gate
}

func NewTsubasa(o TsubasaOption) (*Tsubasa, error) {
	if strings.TrimSpace(o.Server) == "" || o.Port < 1 || o.Port > 65535 || strings.TrimSpace(o.Password) == "" {
		return nil, errors.New("tsubasa: server, valid port and password required")
	}
	if o.Paths < 1 || o.Paths > crypto.MaxPaths || o.MTU < 1280 || o.MTU > 1500 {
		return nil, fmt.Errorf("tsubasa: paths must be 1..%d and mtu 1280..1500", crypto.MaxPaths)
	}
	if o.DialerProxy != "" || o.DialerForAPI != nil {
		return nil, errors.New("tsubasa requires direct UDP sockets and cannot use a chained dialer")
	}
	cfg := relay.Config{
		Transport: "udp", Paths: o.Paths, MaxWire: o.MTU,
		Obfs: o.Obfs, ObfsPrefix: "tls", Calibrate: true, Reorder: true,
		FEC: relay.FECConfig{Enabled: o.FEC, HARQ: o.FEC}, PSK: crypto.DerivePSK(o.Password)}
	if err := cfg.Validate(); err != nil {
		return nil, err
	}
	ctx, cancel := context.WithCancel(context.Background())
	base := NewBase(BaseOption{
		Name: o.Name, Addr: net.JoinHostPort(o.Server, strconv.Itoa(o.Port)),
		Type: C.Tsubasa, ProviderName: o.ProviderName, UDP: o.UDP,
		Interface: o.Interface, RoutingMark: o.RoutingMark, Prefer: o.IPVersion,
	})
	return &Tsubasa{Base: base, cfg: cfg, lifetime: ctx, stop: cancel, gate: make(chan struct{}, 1)}, nil
}

// All payloads use stream or datagram APIs. Never inject raw IP into the host.
type streamOnly struct{ ctx context.Context }

func (a streamOnly) ReadPacket() ([]byte, error) { <-a.ctx.Done(); return nil, net.ErrClosed }
func (streamOnly) WritePacket([]byte) error      { return nil }
func (streamOnly) Close() error                  { return nil }

func (t *Tsubasa) session(ctx context.Context) (*relay.Client, error) {
	select {
	case <-ctx.Done():
		return nil, ctx.Err()
	case <-t.lifetime.Done():
		return nil, net.ErrClosed
	case t.gate <- struct{}{}:
	}
	defer func() { <-t.gate }()
	if t.lifetime.Err() != nil {
		return nil, net.ErrClosed
	}
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	if t.client != nil {
		return t.client, nil
	}
	// Cancel a pending handshake on timeout, but detach a successful one from this dial.
	initCtx, finish := context.WithTimeout(ctx, 15*time.Second)
	defer finish()
	life, stop := context.WithCancel(t.lifetime)
	detach := context.AfterFunc(initCtx, stop)
	defer detach()
	addr, err := resolveUDPAddr(life, "udp", t.addr, t.prefer)
	if err != nil {
		stop()
		return nil, err
	}
	cfg := t.cfg
	cfg.Control = dialer.OutboundSocketControl(addr.AddrPort().Addr(), t.iface, t.rmark)
	c := relay.NewPacketClient(streamOnly{life}, []*net.UDPAddr{addr}, cfg, 15*time.Second)
	err = c.Start(life)
	if !detach() || initCtx.Err() != nil || life.Err() != nil || err != nil || !c.StreamsAvailable() {
		stop()
		c.Wait()
		if initCtx.Err() != nil {
			return nil, initCtx.Err()
		}
		if err != nil {
			return nil, err
		}
		if t.lifetime.Err() != nil {
			return nil, net.ErrClosed
		}
		return nil, errors.New("tsubasa: enable -streams on the server")
	}
	t.client = c
	return c, nil
}

func (t *Tsubasa) DialContext(ctx context.Context, m *C.Metadata) (C.Conn, error) {
	c, err := t.session(ctx)
	if err != nil {
		return nil, err
	}
	conn, err := c.OpenStream(m.RemoteAddress())
	if err != nil {
		return nil, err
	}
	return NewConn(conn, t), nil
}

func (t *Tsubasa) Close() error {
	t.stop()
	t.gate <- struct{}{}
	defer func() { <-t.gate }()
	if t.client != nil {
		t.client.Wait()
		t.client = nil
	}
	return nil
}
