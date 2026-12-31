package localexit

import (
	"net/netip"
	"testing"
)

func TestSelectTunnelAvoidsHostAndLegacy(t *testing.T) {
	p, err := selectTunnel([]byte(`[{"dst":"10.0.0.0/9"},{"dst":"10.128.0.0/10"},{"dst":"10.192.0.1"}]`))
	if err != nil || p.Bits() != 24 || p.Addr().As4()[1] < 192 || p.String() == "10.192.0.1/24" {
		t.Fatal(p, err)
	}
}
func TestTunnelFallback(t *testing.T) {
	for _, c := range []struct{ routes, want string }{
		{`[{"dst":"default"},{"dst":"10.0.0.0/8","dev":"eth1"},{"dst":"172.17.0.0/16","dev":"docker0"}]`, "172.16.0.0/12"},
		{`[{"dst":"0.0.0.0/1"},{"dst":"172.16.0.0/12"},{"dst":"192.168.0.0/17"},{"dst":"192.168.128.0/18"},{"dst":"192.168.192.0/19"},{"dst":"192.168.224.0/20"},{"dst":"192.168.240.0/21"},{"dst":"192.168.248.0/22"},{"dst":"192.168.252.0/23"},{"dst":"192.168.254.99"}]`, "192.168.255.0/24"},
	} {
		p, err := selectTunnel([]byte(c.routes))
		if err != nil || p.Bits() != 24 || !netip.MustParsePrefix(c.want).Contains(p.Addr()) || p.Addr().As4()[3] != 1 || p.Overlaps(netip.MustParsePrefix("172.17.0.0/16")) {
			t.Fatal(p, err)
		}
		addr, err := randomTunnelIPv4(p, nil, nil)
		if err != nil || !p.Contains(netipAddr(addr)) || addr == p.Addr().String() {
			t.Fatal(addr, err)
		}
	}
	if _, err := selectTunnel([]byte(`[{"dst":"10.0.0.0/8"},{"dst":"172.16.0.0/12"},{"dst":"192.168.0.0/16"}]`)); err == nil {
		t.Fatal("accepted exhausted pools")
	}
}
