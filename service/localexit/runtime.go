package localexit

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/netip"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
	"time"
)

const (
	StateDir = "/var/lib/bft-relay-exit"
	Device   = "bft-relay-exit"
	Port     = 51821
	table    = "bft_relay_exit"
	owner    = "BFT Relay local Exit"
)

type Settings struct {
	PublicKey string `json:"publicKey"`
	Tunnel    string `json:"tunnel"`
	WAN       string `json:"wan"`
}

func RunSystem(action string) error {
	if os.Geteuid() != 0 {
		return errors.New("local Exit runtime requires root")
	}
	hasLink, hasTable, err := detectResources()
	if err != nil {
		return err
	}
	if action == "down" {
		if err := removeNetwork(hasLink, hasTable); err != nil {
			return err
		}
		return clearHostFirewall()
	}
	if action != "apply" {
		return errors.New("unknown local Exit runtime operation")
	}
	settings, pool, peers, wgConfig, err := loadNetwork()
	if err != nil {
		return err
	}
	if err := preflightNetwork(pool, peers); err != nil {
		return err
	}
	if err := applyNetwork(settings, pool, peers, wgConfig, hasLink, hasTable); err != nil {
		// Keep the explicit input block in place when a network apply fails.
		ownedLink, _, inspectErr := detectResources()
		if inspectErr != nil {
			return errors.Join(err, inspectErr)
		}
		return errors.Join(err, removeNetwork(ownedLink, false), clearHostFirewall())
	}
	return nil
}

func networkCommand(input, program string, args ...string) ([]byte, error) {
	ctx, cancel := context.WithTimeout(context.Background(), 4*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, program, args...)
	if input != "" {
		cmd.Stdin = strings.NewReader(input)
	}
	out, err := cmd.CombinedOutput()
	if err != nil {
		if program == "wg" && input != "" {
			return nil, fmt.Errorf("apply WireGuard peer configuration: %w", err)
		}
		return nil, fmt.Errorf("%s %s: %w: %s", program, strings.Join(args, " "), err, strings.TrimSpace(string(out)))
	}
	return out, nil
}

func ownedLinks() (map[string]bool, error) {
	out, err := networkCommand("", "ip", "-j", "link", "show")
	if err != nil {
		return nil, err
	}
	var links []struct {
		Name  string `json:"ifname"`
		Alias string `json:"ifalias"`
	}
	if err := json.Unmarshal(out, &links); err != nil {
		return nil, err
	}
	owned := map[string]bool{}
	names := map[string]bool{Device: true}
	for slot := 1; slot <= MaxSlot; slot++ {
		names[Peer{slot: slot}.device()] = true
	}
	for _, link := range links {
		if names[link.Name] {
			if link.Alias != owner {
				return nil, errors.New("local Exit network interface already belongs to another service")
			}
			owned[link.Name] = true
		}
	}
	return owned, nil
}

func detectResources() (bool, bool, error) {
	owned, err := ownedLinks()
	if err != nil {
		return false, false, err
	}
	hasLink := len(owned) > 0
	out, err := networkCommand("", "nft", "list", "tables")
	if err != nil {
		return false, false, err
	}
	hasTable := strings.Contains("\n"+string(out), "\ntable inet "+table+"\n")
	if hasTable {
		out, err = networkCommand("", "nft", "list", "table", "inet", table)
		if err != nil {
			return false, false, err
		}
		// Require the table-level marker, never a comment on a nested rule.
		header := strings.SplitN(string(out), "\n", 3)
		if len(header) < 2 || header[0] != "table inet "+table+" {" || strings.TrimSpace(header[1]) != "comment \""+owner+"\"" {
			return false, false, errors.New("local Exit firewall table already belongs to another service")
		}
	}
	return hasLink, hasTable, nil
}

func loadNetwork() (Settings, netip.Prefix, []Peer, string, error) {
	var settings Settings
	var pool netip.Prefix
	data, err := os.ReadFile(filepath.Join(StateDir, "settings.json"))
	if err != nil {
		return settings, pool, nil, "", err
	}
	if err := json.Unmarshal(data, &settings); err != nil {
		return settings, pool, nil, "", errors.New("invalid local Exit settings")
	}
	pool, err = netip.ParsePrefix(settings.Tunnel)
	wanName := regexp.MustCompile("^[A-Za-z0-9][A-Za-z0-9_.-]{0,14}$")
	if err != nil || !pool.Addr().Is4() || !pool.Addr().IsPrivate() ||
		pool.Bits() < 24 || pool.Bits() > 30 || !usableIPv4(pool, pool.Addr()) ||
		!wanName.MatchString(settings.WAN) || settings.WAN == "lo" || settings.WAN == Device {
		return settings, pool, nil, "", errors.New("invalid local Exit tunnel prefix or uplink interface")
	}
	if _, err := networkCommand("", "ip", "link", "show", "dev", settings.WAN); err != nil {
		return settings, pool, nil, "", err
	}
	raw, err := os.ReadFile(filepath.Join(StateDir, PrivateKeyFile))
	if err != nil {
		return settings, pool, nil, "", err
	}
	key := strings.TrimSpace(string(raw))
	settings.PublicKey, err = PublicKey(raw)
	if err != nil {
		return settings, pool, nil, "", err
	}
	peers, err := LoadPeers(filepath.Join(StateDir, "peers.json"))
	if err != nil || len(peers) > 128 {
		return settings, pool, nil, "", errors.New("invalid local Exit Peer inventory")
	}
	routes := map[string]bool{pool.Addr().String(): true}
	var wg strings.Builder
	fmt.Fprintf(&wg, "[Interface]\nPrivateKey = %s\nListenPort = %d\n", key, Port)
	for _, peer := range peers {
		address, err := netip.ParseAddr(peer.TunnelIPv4)
		if err != nil || address == pool.Addr() || !(usableIPv4(pool, address) || (privateTunnelRange.Contains(address) && !pool.Contains(address))) || routes[peer.TunnelIPv4] {
			return settings, pool, nil, "", errors.New("duplicate or invalid allocated tunnel IPv4")
		}
		routes[peer.TunnelIPv4] = true
		_, clean, err := EditPeer(peers, peer.ID, peer.PeerDraft, pool, settings.PublicKey)
		if err != nil {
			return settings, pool, nil, "", err
		}
		if !peer.Disabled && peer.slot == 0 {
			sources := append([]string{peer.TunnelIPv4 + "/32"}, clean.Sources...)
			fmt.Fprintf(&wg, "\n[Peer]\nPublicKey = %s\nAllowedIPs = %s\n", clean.PublicKey, strings.Join(sources, ", "))
		}
	}
	return settings, pool, peers, wg.String(), nil
}

func preflightNetwork(pool netip.Prefix, peers []Peer) error {
	forward, err := os.ReadFile("/proc/sys/net/ipv4/ip_forward")
	if err != nil || strings.TrimSpace(string(forward)) != "1" {
		return errors.New("local Exit requires net.ipv4.ip_forward=1. Review host forwarding policy before enabling it")
	}
	owned, err := ownedLinks()
	if err != nil {
		return err
	}
	for _, peer := range append([]Peer{{}}, peers...) {
		if !peer.Disabled && len(peer.SmoothDownloads) > 0 {
			if err := shapeDownloads(peer, true); err != nil {
				return err
			}
		}
		if peer.Disabled || owned[peer.device()] {
			continue
		}
		out, err := networkCommand("", "ss", "-Huln", "sport", "=", fmt.Sprint(Port+peer.slot))
		if err != nil {
			return err
		}
		if len(bytes.TrimSpace(out)) > 0 {
			return errors.New("the local Exit UDP port is already occupied")
		}
	}
	return checkRoutes(pool, peers)
}

func applyNetwork(settings Settings, pool netip.Prefix, peers []Peer, wgConfig string, hasLink, hasTable bool) error {
	// Close old sockets before removing their input filters.
	if hasLink {
		if err := removeNetwork(true, false); err != nil {
			return err
		}
	}
	if err := applyFirewall(settings.WAN, hasTable, peers); err != nil {
		return err
	}
	if _, err := networkCommand("", "ip", "link", "add", "dev", Device, "type", "wireguard"); err != nil {
		return err
	}
	if _, err := networkCommand("", "ip", "link", "set", "dev", Device, "alias", owner); err != nil {
		return errors.Join(err, removeNetwork(true, false))
	}
	if _, err := networkCommand("", "ip", "address", "add", pool.String(), "dev", Device); err != nil {
		return err
	}
	if _, err := networkCommand(wgConfig, "wg", "setconf", Device, "/dev/stdin"); err != nil {
		return err
	}
	if _, err := networkCommand("", "ip", "link", "set", "dev", Device, "up"); err != nil {
		return err
	}
	for _, peer := range peers {
		if peer.Disabled {
			continue
		}
		if peer.slot != 0 {
			dev := peer.device()
			if _, err := networkCommand("", "ip", "link", "add", "dev", dev, "type", "wireguard"); err != nil {
				return err
			}
			if _, err := networkCommand("", "ip", "link", "set", "dev", dev, "alias", owner); err != nil {
				_, cleanup := networkCommand("", "ip", "link", "delete", "dev", dev)
				return errors.Join(err, cleanup)
			}
			allowed := append([]string{peer.TunnelIPv4 + "/32"}, peer.Sources...)
			conf := fmt.Sprintf("[Interface]\nPrivateKey = %s\nListenPort = %d\n[Peer]\nPublicKey = %s\nAllowedIPs = %s\n", peer.secret, Port+peer.slot, peer.PublicKey, strings.Join(allowed, ", "))
			if _, err := networkCommand(conf, "wg", "setconf", dev, "/dev/stdin"); err != nil {
				return err
			}
			if _, err := networkCommand("", "ip", "link", "set", "dev", dev, "up"); err != nil {
				return err
			}
		}
		if err := shapeDownloads(peer, false); err != nil {
			return err
		}
		for _, source := range peerRoutes(pool, peer) {
			if _, err := networkCommand("", "ip", "route", "add", source, "dev", peer.device()); err != nil {
				return err
			}
		}
	}
	return nil
}

func checkRoutes(pool netip.Prefix, peers []Peer) error {
	out, err := networkCommand("", "ip", "-4", "-j", "route", "show", "table", "main")
	if err != nil {
		return err
	}
	var routes []struct {
		Destination string `json:"dst"`
		Device      string `json:"dev"`
	}
	if err := json.Unmarshal(out, &routes); err != nil {
		return err
	}
	want := []netip.Prefix{pool.Masked()}
	for _, peer := range peers {
		if !peer.Disabled {
			for _, source := range peerRoutes(pool, peer) {
				prefix, err := netip.ParsePrefix(source)
				if err != nil {
					return errors.New("invalid source IPv4")
				}
				want = append(want, prefix)
			}
		}
	}
	owned, err := ownedLinks()
	if err != nil {
		return err
	}
	for _, route := range routes {
		if route.Destination == "default" || owned[route.Device] {
			continue
		}
		destination, err := netip.ParsePrefix(route.Destination)
		if err != nil {
			if addr, err := netip.ParseAddr(route.Destination); err == nil {
				destination = netip.PrefixFrom(addr, 32)
			}
		}
		for _, requested := range want {
			if destination.Overlaps(requested) {
				return fmt.Errorf("local Exit address range %s overlaps host route %s", requested, destination)
			}
		}
	}
	return nil
}

func firewall(wan string, existing bool, peers []Peer, ssh string) string {
	ports := []string{fmt.Sprint(Port)}

	for _, p := range peers {
		if p.slot != 0 && !p.Disabled {
			ports = append(ports, fmt.Sprint(Port+p.slot))

		}
	}
	portSet := "{ " + strings.Join(ports, ", ") + " }"
	devSet := deviceNames(peers)
	var b strings.Builder
	if existing {
		fmt.Fprintf(&b, "delete table inet %s\n", table)
	}
	fmt.Fprintf(&b, `table inet %s {
  comment %q
  chain ingress {
    type filter hook input priority -10; policy accept;
    iifname "lo" ip saddr 127.0.0.1 ip daddr 127.0.0.1 udp dport %s counter accept
    udp dport %s counter drop
%s    iifname %s drop
  }
  chain forward {
    type filter hook forward priority -10; policy accept;
    iifname %s ip daddr { 0.0.0.0/8, 10.0.0.0/8, 100.64.0.0/10, 127.0.0.0/8, 169.254.0.0/16, 172.16.0.0/12, 192.168.0.0/16, 224.0.0.0/3 } drop
    iifname %s oifname %q meta nfproto ipv4 accept
    iifname %s drop
    iifname %q oifname %s meta nfproto ipv4 ct state established,related accept
    oifname %s drop
  }
  chain egress {
    type nat hook postrouting priority srcnat; policy accept;
    iifname %s oifname %q meta nfproto ipv4 masquerade
  }
}
`, table, owner, portSet, portSet, ssh, devSet, devSet, devSet, wan, devSet, wan, devSet, devSet, devSet, wan)
	return b.String()
}

func removeNetwork(hasLink, hasTable bool) error {
	if hasLink {
		owned, err := ownedLinks()
		if err != nil {
			return err
		}
		for name := range owned {
			if _, err := networkCommand("", "ip", "link", "delete", "dev", name); err != nil {
				return err
			}
		}
	}
	if hasTable {
		_, err := networkCommand("", "nft", "delete", "table", "inet", table)
		return err
	}
	return nil
}

// Legacy peers remain reachable through the connected subnet. Randomly
// assigned peers outside it need an explicit IPv4 host route.
func peerRoutes(pool netip.Prefix, peer Peer) []string {
	if peer.slot == 0 && pool.Contains(netipAddr(peer.TunnelIPv4)) {
		return peer.Sources
	}
	return append([]string{peer.TunnelIPv4 + "/32"}, peer.Sources...)
}
