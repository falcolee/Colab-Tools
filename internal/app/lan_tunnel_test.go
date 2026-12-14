package app

import (
	"net"
	"testing"

	"github.com/LJMStark/Colab-Tools/internal/core"
)

// LAN exposure is opt-in: the default profile must still bind loopback only.
func TestTunnelBindHostIsLoopbackByDefault(t *testing.T) {
	s := &Service{}
	if got := s.tunnelBindHost(core.AccountProfile{}); got != "127.0.0.1" {
		t.Fatalf("default bind host = %q, want 127.0.0.1", got)
	}
	if got := s.tunnelBindHost(core.AccountProfile{AllowLANAccess: true}); got != "0.0.0.0" {
		t.Fatalf("LAN bind host = %q, want 0.0.0.0", got)
	}
}

// pickAvailableLocalPort must use the requested bind address, otherwise an address already taken
// on 127.0.0.1 would look free for a 0.0.0.0 bind and ssh -L would fail with ExitOnForwardFailure.
func TestPickAvailableLocalPortHonoursBindHost(t *testing.T) {
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer ln.Close()
	busy := ln.Addr().(*net.TCPAddr).Port

	if got := pickAvailableLocalPort("0.0.0.0", busy, map[int]bool{}); got == busy {
		t.Fatalf("port %d is busy on loopback but was offered for a 0.0.0.0 bind", busy)
	}
}

// The LAN share URL only appears when a non-loopback IPv4 interface exists, and it must never
// fall back to a loopback address the phone cannot reach.
func TestLanShareURLSkipsLoopback(t *testing.T) {
	got := lanShareURL(8188)
	if got == "" {
		t.Skip("no non-loopback IPv4 interface on this host")
	}
	host, _, err := net.SplitHostPort(got[len("http://"):])
	if err != nil {
		t.Fatalf("lanShareURL produced %q: %v", got, err)
	}
	if ip := net.ParseIP(host); ip == nil || ip.IsLoopback() {
		t.Fatalf("lanShareURL returned loopback %q", got)
	}
}
