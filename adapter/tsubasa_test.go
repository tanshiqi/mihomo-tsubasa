package adapter

import (
	"context"
	"errors"
	"io"
	"net"
	"net/netip"
	"testing"
	"time"

	"github.com/AFK-in-RL/tsubasa/crypto"
	"github.com/AFK-in-RL/tsubasa/relay"
	C "github.com/metacubex/mihomo/constant"
)

func tsTestConfig(port int) map[string]any {
	return map[string]any{"type": "tsubasa", "name": "test", "server": "127.0.0.1", "port": port, "password": "test-local-only", "udp": true}
}
func TestTsubasaInvalid(t *testing.T) {
	for field, value := range map[string]any{"port": 65536, "password": "", "mtu": 12, "paths": 0, "dialer-proxy": "other"} {
		m := tsTestConfig(1)
		m[field] = value
		if p, err := ParseProxy(m); err == nil {
			p.Close()
			t.Errorf("invalid field accepted: %s", field)
		}
	}
}

func TestTsubasaSession(t *testing.T) {
	sock, err := net.ListenUDP("udp4", &net.UDPAddr{IP: net.IPv4(127, 0, 0, 1)})
	if err != nil {
		t.Fatal(err)
	}
	defer sock.Close()
	addr := sock.LocalAddr().(*net.UDPAddr)
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	cfg := relay.Config{PSK: crypto.DerivePSK("test-local-only"), Streams: true, MaxWire: 1452, Obfs: true, ObfsPrefix: "tls", FEC: relay.FECConfig{Enabled: true, HARQ: true}}
	cfg.Dial = func(_ context.Context, network, dst string) (net.Conn, error) {
		a, b := net.Pipe()
		go func() { defer b.Close(); io.Copy(b, b) }()
		return a, nil
	}
	server := relay.NewServer(sock, addr, cfg)
	go server.Run(ctx)
	p, err := ParseProxy(tsTestConfig(addr.Port))
	if err != nil {
		t.Fatal(err)
	}
	defer p.Close()
	if p.Type() != C.Tsubasa || p.Type().String() != "Tsubasa" || !p.SupportUDP() {
		t.Fatal("incorrect adapter")
	}
	m := &C.Metadata{Host: "test.invalid", DstPort: 80}
	dial, stop := context.WithCancel(ctx)
	c, err := p.DialContext(dial, m)
	stop()
	if err != nil {
		t.Fatal(err)
	}
	defer c.Close()
	c.SetDeadline(time.Now().Add(4 * time.Second))
	if _, err = c.Write([]byte("ping")); err != nil {
		t.Fatal(err)
	}
	buf := make([]byte, 4)
	if _, err = io.ReadFull(c, buf); err != nil || string(buf) != "ping" {
		t.Fatalf("tcp: %q %v", buf, err)
	}
	pc, err := p.ListenPacketContext(ctx, &C.Metadata{NetWork: C.UDP, DstIP: netip.MustParseAddr("192.0.2.1"), DstPort: 53})
	if err != nil {
		t.Fatal(err)
	}
	defer pc.Close()
	pc.SetReadDeadline(time.Now().Add(4 * time.Second))
	for _, port := range []int{53, 8053, 53} {
		dst := &net.UDPAddr{IP: net.IPv4(192, 0, 2, 1), Port: port}
		if _, err = pc.WriteTo([]byte("echo"), dst); err != nil {
			t.Fatal(err)
		}
		n, src, err := pc.ReadFrom(buf)
		if err != nil || src.String() != dst.String() || string(buf[:n]) != "echo" {
			t.Fatalf("udp: %v %v", src, err)
		}
	}
	pc.Close()
	c.Close()
	if err = p.Close(); err != nil {
		t.Fatal(err)
	}
	if _, err = p.DialContext(ctx, m); !errors.Is(err, net.ErrClosed) {
		t.Fatalf("dial after close: %v", err)
	}
}

func TestTsubasaCancelledHandshake(t *testing.T) {
	sock, err := net.ListenUDP("udp4", &net.UDPAddr{IP: net.IPv4(127, 0, 0, 1)})
	if err != nil {
		t.Fatal(err)
	}
	defer sock.Close()
	m := tsTestConfig(sock.LocalAddr().(*net.UDPAddr).Port)
	m["udp"] = false
	p, err := ParseProxy(m)
	if err != nil {
		t.Fatal(err)
	}
	defer p.Close()
	if p.SupportUDP() {
		t.Fatal("unexpected UDP support")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 100*time.Millisecond)
	defer cancel()
	if _, err = p.DialContext(ctx, &C.Metadata{Host: "test.invalid", DstPort: 80}); !errors.Is(err, context.DeadlineExceeded) {
		t.Fatalf("dial error: %v", err)
	}
}
