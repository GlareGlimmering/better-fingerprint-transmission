package service

import (
	"context"
	"encoding/json"
	"h-ui/model/vo"
	"h-ui/proxy"
	"net"
	"os/exec"
	"strconv"
	"strings"
	"time"
)

// Inspect only on request from Transport Management. Do not probe external hosts.
func InspectUDPIngress() *vo.UDPIngress {
	v := &vo.UDPIngress{Socket: "unknown", Firewall: "unknown"}
	cfg, err := GetHysteria2Config()
	if err != nil || cfg.Listen == nil {
		return v
	}
	_, p, err := net.SplitHostPort(strings.TrimSpace(*cfg.Listen))
	if err != nil {
		return v
	}
	port, err := strconv.ParseUint(p, 10, 16)
	if err != nil || port == 0 {
		return v
	}
	v.Port = int(port)
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	pid := proxy.NewHysteria2Instance().PID()
	if pid == 0 {
		v.Socket = "off"
	} else if data, e := exec.CommandContext(ctx, "ss", "-Hlunp", "sport", "=", ":"+p).Output(); e == nil {
		v.Socket = udpSocket(string(data), pid)
	}
	routes, e := exec.CommandContext(ctx, "ip", "-4", "-j", "route", "show", "default").Output()
	var wan []struct{ Dev string }
	if e != nil || json.Unmarshal(routes, &wan) != nil || len(wan) != 1 || wan[0].Dev == "" {
		return v
	}
	if data, e := exec.CommandContext(ctx, "nft", "-j", "list", "ruleset").Output(); e == nil {
		v.Firewall = udpPolicy(data, v.Port, wan[0].Dev)
	}
	return v
}

func udpSocket(rows string, pid int) string {
	for _, row := range strings.Split(rows, "\n") {
		fields := strings.Fields(row)
		if len(fields) < 5 || !strings.Contains(row, "pid="+strconv.Itoa(pid)+",") {
			continue
		}
		host, _, err := net.SplitHostPort(fields[3])
		if err != nil {
			return "unknown"
		}
		if ip := net.ParseIP(host); ip != nil && ip.IsLoopback() {
			return "loopback"
		}
		return "listening"
	}
	if strings.TrimSpace(rows) != "" && !strings.Contains(rows, "pid=") {
		return "unknown"
	}
	return "off"
}

type nftEntry struct {
	Family, Table, Name, Hook, Policy, Chain string
	Expr                                     []map[string]any
}

// Evaluate a new IPv4 UDP datagram on the default uplink. Unknown predicates,
// jumps and rate limits are not proof of reachability.
func udpPolicy(data []byte, port int, wan string) string {
	var doc struct {
		Nftables []struct{ Chain, Rule *nftEntry }
	}
	if json.Unmarshal(data, &doc) != nil {
		return "unknown"
	}
	state := "unknown"
	seen, uncertain := false, false
	for _, item := range doc.Nftables {
		c := item.Chain
		if c == nil || c.Hook != "input" || (c.Family != "ip" && c.Family != "inet") {
			continue
		}
		seen = true
		verdict := c.Policy
		for _, entry := range doc.Nftables {
			r := entry.Rule
			if r == nil || r.Family != c.Family || r.Table != c.Table || r.Chain != c.Name {
				continue
			}
			if result := udpRule(r.Expr, port, wan); result != "" {
				verdict = result
				break
			}
		}
		if verdict == "drop" || verdict == "reject" {
			return "blocked"
		}
		if verdict != "accept" {
			uncertain = true
		}
	}
	if seen && !uncertain {
		state = "allowed"
	}
	return state
}

func udpRule(expr []map[string]any, port int, wan string) string {
	unknown := false
	for _, step := range expr {
		for kind, obj := range step {
			switch kind {
			case "counter", "log":
			case "accept", "drop", "reject":
				if unknown {
					return "unknown"
				}
				return kind
			case "match":
				m, _ := obj.(map[string]any)
				left, _ := m["left"].(map[string]any)
				meta, _ := left["meta"].(map[string]any)
				ct, _ := left["ct"].(map[string]any)
				pl, _ := left["payload"].(map[string]any)
				var want any
				switch {
				case meta["key"] == "iifname":
					want = wan
				case meta["key"] == "nfproto":
					want = "ipv4"
				case meta["key"] == "l4proto" || pl["protocol"] == "ip" && pl["field"] == "protocol":
					want = "udp"
				case ct["key"] == "state":
					want = "new"
				case pl["protocol"] == "tcp" || pl["protocol"] == "ip6" || pl["protocol"] == "icmp" || pl["protocol"] == "icmpv6":
					return ""
				case pl["protocol"] == "udp" && pl["field"] == "dport":
					want = float64(port)
				default:
					unknown = true
					continue
				}
				if m["op"] != "==" && m["op"] != "in" && m["op"] != "!=" {
					unknown = true
					continue
				}
				right := m["right"]
				if group, ok := right.(map[string]any); ok {
					right = group["set"]
				}
				values, ok := right.([]any)
				if !ok {
					values = []any{right}
				}
				found := false
				for _, value := range values {
					switch x := value.(type) {
					case string:
						if _, ok := want.(string); !ok || strings.ContainsAny(x, "*@") {
							return "unknown"
						}
					case float64:
						if _, ok := want.(float64); !ok {
							return "unknown"
						}
					default:
						return "unknown"
					}
					if value == want {
						found = true
					}
				}
				if found == (m["op"] == "!=") {
					return ""
				}
			default:
				return "unknown"
			}
		}
	}
	if unknown {
		return "unknown"
	}
	return ""
}
