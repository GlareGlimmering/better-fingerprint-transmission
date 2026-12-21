package localexit

import (
	"fmt"
	"net"
	"net/netip"
	"os"
	"strconv"
	"strings"
)

// Never infer SSH from a port number. A service cgroup identifies sshd even
// when the sandboxed oneshot cannot read other processes' file descriptors.
func sshListeners(rows, sockets, configured string) []string {
	var listeners []string
	for _, line := range strings.Split(rows, "\n") {
		f := strings.Fields(line)
		if len(f) < 5 || f[0] != "LISTEN" {
			continue
		}
		host, port, err := net.SplitHostPort(f[3])
		if err != nil {
			continue
		}
		number, err := strconv.ParseUint(port, 10, 16)
		if err != nil || number == 0 {
			continue
		}
		addr := ""
		switch host {
		case "0.0.0.0":
		case "*", "::":
			if !strings.Contains(line, "v6only:0") {
				continue
			}
		default:
			ip, err := netip.ParseAddr(host)
			if err != nil || !ip.Is4() || ip.IsLoopback() {
				continue
			}
			addr = "ip daddr " + ip.String() + " "
		}
		trusted := false
		for _, field := range f[5:] {
			if field == "cgroup:/system.slice/ssh.service" || field == "cgroup:/system.slice/sshd.service" {
				// Sessions can also create forwarded listeners in this cgroup.
				// Restrict the fallback to configured server endpoints.
				trusted = strings.Contains("\n"+configured+"\n", "\nlistenaddress "+f[3]+"\n") ||
					host == "*" && strings.Contains("\n"+configured+"\n", "\nlistenaddress [::]:"+port+"\n")
			}
		}
		if !trusted && strings.Contains(line, `("sshd",pid=`) && !strings.Contains(line, "uid:") {
			_, tail, _ := strings.Cut(line, `("sshd",pid=`)
			pid, _, _ := strings.Cut(tail, ",")
			if _, e := strconv.ParseUint(pid, 10, 32); e == nil {
				exe, _ := os.Readlink("/proc/" + pid + "/exe")
				trusted = exe == "/usr/sbin/sshd" || exe == "/usr/bin/sshd"
			}
		}
		if !trusted {
			for _, socket := range strings.Split(sockets, "\n") {
				endpoint, _, ok := strings.Cut(socket, " (Stream)")
				if ok && (endpoint == f[3] || (host == "*" && endpoint == "[::]:"+port)) {
					trusted = true
				}
			}
		}
		if trusted {
			listeners = append(listeners, fmt.Sprintf("%stcp dport %d", addr, number))
		}
	}
	return listeners
}

func HasSSHListener() bool { return len(activeSSH()) > 0 }

func sshExceptions(peers []Peer) string {
	for _, p := range peers {
		if !p.Disabled && p.AllowSSH {
			return sshRules(peers, activeSSH())
		}
	}
	return ""
}

func activeSSH() []string {
	data, err := networkCommand("", "ss", "-Hlntep", "--cgroup")
	if err != nil {
		return nil
	}
	var sockets string
	if _, err := networkCommand("", "systemctl", "is-active", "--quiet", "ssh.socket"); err == nil {
		if b, e := networkCommand("", "systemctl", "show", "-p", "Listen", "--value", "ssh.socket"); e == nil {
			sockets = string(b)
		}
	}
	// Read only ListenAddress values; never log daemon configuration.
	var configured string
	if strings.Contains(string(data), "/system.slice/ssh") {
		if cfg, e := networkCommand("", "/usr/sbin/sshd", "-T"); e == nil {
			configured = string(cfg)
		}
	}
	return sshListeners(string(data), sockets, configured)
}

func sshRules(peers []Peer, listeners []string) string {
	var rules strings.Builder
	for _, p := range peers {
		if p.Disabled || !p.AllowSSH {
			continue
		}
		sources := strings.Join(append([]string{p.TunnelIPv4}, p.Sources...), ", ")
		for _, listener := range listeners {
			fmt.Fprintf(&rules, "    iifname %q ip saddr { %s } %s counter accept comment \"bft-relay-exit:peer-ssh\"\n", p.device(), sources, listener)
		}
	}
	return rules.String()
}
