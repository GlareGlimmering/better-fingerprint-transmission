package service

import (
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
// Other legacy entries may share an endpoint, but DNS targets are exclusive.
func validateRelayTargets(entries []bo.ServerConfigOutboundEntry) error {
	used := make(map[netip.Addr]bool)
	for _, entry := range entries {
		if !isUDPRelay(entry) || entry.UDPRelay == nil {
			continue
		}
		ip := relayTargetIP(entry.UDPRelay)
		dns := entry.UDPRelay.Host != ""
		if prev, found := used[ip]; found && (prev || dns) {
			return errors.New("DNS relay logical IPv4 target is already in use")
		}
		used[ip] = dns
	}
	return nil
}

func allocateRelayTarget(entries []bo.ServerConfigOutboundEntry) (string, error) {
	used := map[netip.Addr]bool{localTargetIP: true}
	for _, entry := range entries {
		if isUDPRelay(entry) && entry.UDPRelay != nil {
			used[relayTargetIP(entry.UDPRelay)] = true
		}
	}
	for ip := mappedRelayTargets.Addr().Next(); ip != mappedRelayLast; ip = ip.Next() {
		if !used[ip] {
			return netip.AddrPortFrom(ip, 9000).String(), nil
		}
	}
	return "", errors.New("no free DNS relay logical IPv4 targets")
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
