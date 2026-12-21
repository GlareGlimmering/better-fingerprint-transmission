package localexit

import (
	"strings"
	"testing"
)

func TestPeerSSH(t *testing.T) {
	rows := `LISTEN 0 128 0.0.0.0:5045 0.0.0.0:* cgroup:/system.slice/ssh.service
LISTEN 0 128 127.0.0.1:2222 0.0.0.0:* cgroup:/system.slice/ssh.service
LISTEN 0 128 192.0.2.2:2201 0.0.0.0:* cgroup:/system.slice/sshd.service
LISTEN 0 128 *:2223 *:* v6only:1 cgroup:/system.slice/ssh.service
LISTEN 0 128 *:2200 *:* v6only:0 cgroup:/
LISTEN 0 128 0.0.0.0:5900 0.0.0.0:* cgroup:/system.slice/ssh.service
LISTEN 0 128 0.0.0.0:8000 0.0.0.0:* cgroup:/system.slice/h-ui.service`
	ls := sshListeners(rows, "[::]:2200 (Stream)", "listenaddress 0.0.0.0:5045\nlistenaddress 192.0.2.2:2201")
	if len(ls) != 3 || ls[0] != "tcp dport 5045" || ls[1] != "ip daddr 192.0.2.2 tcp dport 2201" || ls[2] != "tcp dport 2200" {
		t.Fatal(ls)
	}
	peers := []Peer{{slot: 1, TunnelIPv4: "10.1.1.2", PeerDraft: PeerDraft{AllowSSH: true, Sources: []string{"192.168.1.4/32"}}}, {slot: 2}, {slot: 3, Disabled: true, PeerDraft: PeerDraft{AllowSSH: true}}}
	rules := sshRules(peers, ls)
	if strings.Count(rules, "bft-ex-1") != 3 || strings.Contains(rules, "bft-ex-2") || strings.Contains(rules, "bft-ex-3") || !strings.Contains(rules, "10.1.1.2, 192.168.1.4/32") {
		t.Fatal(rules)
	}
	if sshRules(peers, nil) != "" || sshRules(peers[1:], ls) != "" {
		t.Fatal("unexpected access")
	}
	fw := firewall("eth0", false, peers, rules)
	if strings.Index(fw, rules) > strings.Index(fw, "iifname "+deviceNames(peers)+" drop") {
		t.Fatal(fw)
	}
}
