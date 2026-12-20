package localexit

import "testing"

func TestSelectTunnelAvoidsHostAndLegacy(t *testing.T) {
	p, err := selectTunnel([]byte(`[{"dst":"10.0.0.0/9"},{"dst":"10.128.0.0/10"},{"dst":"10.192.0.1"}]`))
	if err != nil || p.Bits() != 24 || p.Addr().As4()[1] < 192 || p.String() == "10.192.0.1/24" {
		t.Fatal(p, err)
	}
	if _, err := selectTunnel([]byte(`[{"dst":"10.0.0.0/8"}]`)); err == nil {
		t.Fatal("accepted occupied pool")
	}
}
