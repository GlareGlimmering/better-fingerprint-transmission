package service

import "testing"

func TestUDPIngress(t *testing.T) {
	rows := `UNCONN 0 0 *:443 *:* users:(("hysteria-linux-",pid=2846,fd=4))`
	if udpSocket(rows, 2846) != "listening" || udpSocket(rows, 284) != "off" {
		t.Fatal("incorrect UDP owner")
	}
	base := `{"nftables":[{"chain":{"family":"inet","table":"filter","name":"input","hook":"input","policy":"drop"}},`
	rule := func(expr string) string {
		return `{"rule":{"family":"inet","table":"filter","chain":"input","expr":[` + expr + `]}}`
	}
	base += rule(`{"match":{"op":"in","left":{"ct":{"key":"state"}},"right":["established","related"]}},{"accept":null}`) + "," + rule(`{"match":{"op":"==","left":{"meta":{"key":"iifname"}},"right":"lo"}},{"accept":null}`) + "," + rule(`{"match":{"op":"==","left":{"payload":{"protocol":"tcp","field":"dport"}},"right":443}},{"accept":null}`)
	allowed := base + "," + rule(`{"match":{"op":"==","left":{"payload":{"protocol":"udp","field":"dport"}},"right":{"set":[443,8443]}}},{"counter":{}},{"accept":null}`)
	for _, c := range []struct {
		doc  string
		port int
		want string
	}{
		{base, 443, "blocked"}, {allowed, 443, "allowed"}, {allowed, 8443, "allowed"}, {allowed, 8000, "blocked"},
		{allowed + `,{"chain":{"family":"ip","table":"second","name":"in","hook":"input","policy":"drop"}}`, 443, "blocked"},
		{base + "," + rule(`{"jump":{"target":"external"}}`), 443, "unknown"},
	} {
		if got := udpPolicy([]byte(c.doc+"]}"), c.port, "ens17"); got != c.want {
			t.Fatalf("got %s want %s", got, c.want)
		}
	}
}
