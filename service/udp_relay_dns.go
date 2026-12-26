package service

import (
	"crypto/rand"
	"errors"
	"net/netip"
	"strings"

	"h-ui/model/bo"
	"h-ui/proxy"
)

var (
	localTargetIP   = netip.MustParseAddrPort(localExitTarget).Addr()
	mappedRelayLast = netip.MustParseAddr("198.19.255.255")
)

func validRelayDomain(host string) bool {
	host = strings.TrimSuffix(host, ".")
	return validDomain(host) && strings.Trim(host[strings.LastIndexByte(host, '.')+1:], "0123456789") != ""
}

func relayTargetIP(relay *bo.ServerConfigOutboundUDPRelay) netip.Addr {
	target := relay.ClientAddr
	if target == "" {
		target = relay.Addr
	}
	endpoint, _ := netip.ParseAddrPort(target)
	return endpoint.Addr()
}

// Reserve the InnerBFT address even before the first local Peer exists.
// Preserve shared legacy targets. New mappings must be exclusive.
func validateRelayTargets(entries []bo.ServerConfigOutboundEntry) error {
	used := make(map[netip.Addr]bool)
	for _, entry := range entries {
		if !isUDPRelay(entry) || entry.UDPRelay == nil {
			continue
		}
		ip := relayTargetIP(entry.UDPRelay)
		if entry.UDPRelay.ClientAddr != "" {
			if addr, err := netip.ParseAddrPort(entry.UDPRelay.Addr); err == nil && mappedRelayTargets.Contains(addr.Addr()) {
				if used[addr.Addr()] {
					return errors.New("endpoint overlaps a logical target")
				}
				used[addr.Addr()] = false
			}
		}
		dns := entry.UDPRelay.ClientAddr != "" && ip != localTargetIP
		if prev, found := used[ip]; found && (prev || dns) {
			return errors.New("relay logical IPv4 target is already in use")
		}
		used[ip] = dns
	}
	return nil
}

func allocateRelayTarget(entries []bo.ServerConfigOutboundEntry, avoid ...netip.Addr) (string, error) {
	used := map[netip.Addr]bool{localTargetIP: true}
	for _, entry := range entries {
		if isUDPRelay(entry) && entry.UDPRelay != nil {
			used[relayTargetIP(entry.UDPRelay)] = true
			if addr, err := netip.ParseAddrPort(entry.UDPRelay.Addr); err == nil {
				used[addr.Addr()] = true
			}
		}
	}
	for _, addr := range avoid {
		used[addr] = true
	}
	// Independent Relays should not all hand out the same first address.
	var seed [3]byte
	if _, err := rand.Read(seed[:]); err != nil {
		return "", err
	}
	start := int(seed[0])<<16 | int(seed[1])<<8 | int(seed[2])
	for i := 0; i < 1<<17; i++ {
		n := (start + i) % (1 << 17)
		ip := netip.AddrFrom4([4]byte{198, 18 + byte(n>>16), byte(n >> 8), byte(n)})
		if ip == mappedRelayTargets.Addr() || ip == mappedRelayLast {
			continue
		}
		if !used[ip] {
			return netip.AddrPortFrom(ip, 9000).String(), nil
		}
	}
	return "", errors.New("no free relay logical IPv4 targets")
}

// DNS eligibility is not a WireGuard handshake or a data-plane probe.
type RelayDNSInventory struct {
	Running   bool                            `json:"running"`
	Available bool                            `json:"available"`
	Relays    map[string]proxy.RelayDNSStatus `json:"relays"`
}

func RelayDNSStatuses() RelayDNSInventory {
	result := RelayDNSInventory{Running: Hysteria2IsRunning()}
	if !result.Running {
		return result
	}
	secret, err := trafficStatsSecret()
	if err != nil {
		return result
	}
	result.Relays, err = proxy.NewHysteria2Api(hysteria2RuntimeStatsPort.Load()).RelayDNSStatuses(secret)
	result.Available = err == nil
	return result
}

func UDPFragmentDiagnostics() map[string]map[string]uint64 {
	secret, err := trafficStatsSecret()
	if err != nil {
		return nil
	}
	stats, err := proxy.NewHysteria2Api(hysteria2RuntimeStatsPort.Load()).UDPFragments(secret)
	if err != nil {
		return nil
	}
	return stats
}
