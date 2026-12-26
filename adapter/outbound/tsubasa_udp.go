package outbound

import (
	"context"
	"errors"
	"net"
	"net/netip"
	"os"
	"sync"
	"time"

	"github.com/AFK-in-RL/tsubasa/relay"
	"github.com/metacubex/mihomo/common/net/deadline"
	C "github.com/metacubex/mihomo/constant"
)

func (t *Tsubasa) ListenPacketContext(ctx context.Context, m *C.Metadata) (C.PacketConn, error) {
	if !t.udp {
		return nil, C.ErrNotSupport
	}
	if err := t.ResolveUDP(ctx, m); err != nil {
		return nil, err
	}
	c, err := t.session(ctx)
	if err != nil {
		return nil, err
	}
	if !c.DatagramsAvailable() {
		return nil, errors.New("tsubasa: server lacks stream datagrams")
	}
	return NewPacketConn(newTsubasaPacket(c.OpenUDP), t), nil
}

// A Mihomo UDP association can send to several destinations. Each Tsubasa
// datagram flow has one fixed peer, so multiplex their replies here.
type tsubasaPacket struct {
	open    func(string) (relay.DatagramFlow, error)
	mu      sync.Mutex
	flows   map[netip.AddrPort]relay.DatagramFlow
	done    chan struct{}
	replies chan tsubasaReply
	rd, wd  deadline.PipeDeadline
}
type tsubasaReply struct {
	src  netip.AddrPort
	data []byte
}

func newTsubasaPacket(open func(string) (relay.DatagramFlow, error)) *tsubasaPacket {
	return &tsubasaPacket{open: open, flows: make(map[netip.AddrPort]relay.DatagramFlow), done: make(chan struct{}), replies: make(chan tsubasaReply, 64), rd: deadline.MakePipeDeadline(), wd: deadline.MakePipeDeadline()}
}
func (p *tsubasaPacket) flow(dst netip.AddrPort) (relay.DatagramFlow, error) {
	p.mu.Lock()
	defer p.mu.Unlock()
	if p.flows == nil {
		return nil, net.ErrClosed
	}
	if f := p.flows[dst]; f != nil {
		return f, nil
	}
	if len(p.flows) >= 128 {
		return nil, errors.New("tsubasa: too many UDP destinations")
	}
	f, err := p.open(dst.String())
	if err != nil {
		return nil, err
	}
	p.flows[dst] = f
	go p.receive(dst, f)
	return f, nil
}
func (p *tsubasaPacket) receive(dst netip.AddrPort, f relay.DatagramFlow) {
	defer func() {
		p.mu.Lock()
		delete(p.flows, dst)
		p.mu.Unlock()
		f.Close()
	}()
	for {
		data, err := f.ReadDatagram()
		if err != nil {
			return
		}
		select {
		case p.replies <- tsubasaReply{dst, data}:
		case <-p.done:
			return
		default: // Bound UDP buffering even when the consumer stalls.
		}
	}
}
func (p *tsubasaPacket) WriteTo(b []byte, a net.Addr) (int, error) {
	u, ok := a.(*net.UDPAddr)
	if !ok || u == nil || !u.AddrPort().IsValid() || u.Port < 1 || u.Port > 65535 {
		return 0, net.InvalidAddrError("expected UDP address")
	}
	select {
	case <-p.wd.Wait():
		return 0, os.ErrDeadlineExceeded
	default:
	}
	f, err := p.flow(u.AddrPort())
	if err != nil {
		return 0, err
	}
	if err = f.SendDatagram(b); err != nil {
		return 0, err
	}
	return len(b), nil
}
func (p *tsubasaPacket) ReadFrom(b []byte) (int, net.Addr, error) {
	select {
	case <-p.done:
		return 0, nil, net.ErrClosed
	case <-p.rd.Wait():
		return 0, nil, os.ErrDeadlineExceeded
	case r := <-p.replies:
		return copy(b, r.data), net.UDPAddrFromAddrPort(r.src), nil
	}
}
func (p *tsubasaPacket) LocalAddr() net.Addr                { return &net.UDPAddr{IP: net.IPv4zero} }
func (p *tsubasaPacket) SetReadDeadline(t time.Time) error  { p.rd.Set(t); return nil }
func (p *tsubasaPacket) SetWriteDeadline(t time.Time) error { p.wd.Set(t); return nil }
func (p *tsubasaPacket) SetDeadline(t time.Time) error      { p.rd.Set(t); p.wd.Set(t); return nil }
func (p *tsubasaPacket) Close() error {
	p.mu.Lock()
	flows := p.flows
	if flows != nil {
		close(p.done)
		p.flows = nil
	}
	p.mu.Unlock()
	for _, f := range flows {
		f.SetReadDeadline(time.Now())
	}
	p.SetDeadline(time.Time{})
	return nil
}
