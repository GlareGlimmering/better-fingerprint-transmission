package outbounds

import (
	"context"
	"errors"
	"net"
	"net/netip"
	"regexp"
	"strings"
	"sync"
	"time"
)

const (
	relayRefresh       = 20 * time.Second
	relayLookupTimeout = 4 * time.Second
	relayLease         = 90 * time.Second
)

var (
	errRelayUnavailable = errors.New("UDP relay has no valid DNS target")
	relayLabel          = regexp.MustCompile("^[a-zA-Z0-9]([a-zA-Z0-9-]{0,61}[a-zA-Z0-9])?$")
	relaySpecial        = []netip.Prefix{
		netip.MustParsePrefix("0.0.0.0/8"), netip.MustParsePrefix("100.64.0.0/10"),
		netip.MustParsePrefix("192.0.0.0/24"), netip.MustParsePrefix("192.0.2.0/24"),
		netip.MustParsePrefix("192.88.99.0/24"), netip.MustParsePrefix("198.18.0.0/15"),
		netip.MustParsePrefix("198.51.100.0/24"), netip.MustParsePrefix("203.0.113.0/24"),
		netip.MustParsePrefix("240.0.0.0/4"), netip.MustParsePrefix("168.63.129.16/32"),
	}
)

// DNSRelay is shared by the accounts bound to a single named outbound.
// The client identity and port never come from DNS or from a packet.
type DNSRelay struct {
	udpRelayOutbound
	host       string
	port       uint16
	mu         sync.RWMutex
	status     DNSRelayStatus
	endpointIP netip.Addr
	sessions   map[*dnsRelayConn]struct{}
}

type DNSRelayStatus struct {
	State       string     `json:"state"`
	IP          string     `json:"ip,omitempty"`
	LastAttempt *time.Time `json:"lastAttempt,omitempty"`
	LastSuccess *time.Time `json:"lastSuccess,omitempty"`
	ExpiresAt   *time.Time `json:"expiresAt,omitempty"`
	Reason      string     `json:"reason,omitempty"`
}

func NewDNSRelay(host string, port uint16, clientAddr string) (*DNSRelay, error) {
	target, err := parseUDPRelayAddr(clientAddr)
	if err != nil {
		return nil, errors.New("DNS relay requires a fixed IPv4 clientAddr with a nonzero port")
	}
	host = strings.TrimSuffix(host, ".")
	labels := strings.Split(host, ".")
	if port == 0 || len(host) > 253 || len(labels) < 2 || strings.Trim(labels[len(labels)-1], "0123456789") == "" {
		return nil, errors.New("DNS relay requires a domain and a nonzero port")
	}
	for _, label := range labels {
		if !relayLabel.MatchString(label) {
			return nil, errors.New("invalid DNS relay domain label")
		}
	}
	return &DNSRelay{udpRelayOutbound: udpRelayOutbound{clientAddr: target}, host: strings.ToLower(host) + ".", port: port,
		status: DNSRelayStatus{State: "pending"}, sessions: make(map[*dnsRelayConn]struct{})}, nil
}

func publicRelayIP(ip netip.Addr, local []net.Addr) bool {
	if !ip.Is4() || !ip.IsGlobalUnicast() || ip.IsPrivate() {
		return false
	}
	for _, prefix := range relaySpecial {
		if prefix.Contains(ip) {
			return false
		}
	}
	for _, addr := range local {
		if network, ok := addr.(*net.IPNet); ok && network.Contains(net.IP(ip.AsSlice())) {
			return false
		}
	}
	return true
}

// Resolve absolute names only. A single-address DDNS record is intentional:
// never choose a fallback out of an ambiguous or partially unsafe answer.
func (r *DNSRelay) Run(ctx context.Context) {
	ticker := time.NewTicker(relayRefresh)
	defer ticker.Stop()
	defer func() {
		r.mu.Lock()
		defer r.mu.Unlock()
		r.retireLocked()
		r.status.State = "stopped"
	}()
	for {
		lookup, cancel := context.WithTimeout(ctx, relayLookupTimeout)
		ips, err := net.DefaultResolver.LookupNetIP(lookup, "ip4", r.host)
		cancel()
		if ctx.Err() != nil {
			return
		}
		local, localErr := net.InterfaceAddrs()
		r.update(time.Now(), ips, err, local, localErr)
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
		}
	}
}

func (r *DNSRelay) update(now time.Time, ips []netip.Addr, err error, local []net.Addr, localErr error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	s := &r.status
	s.LastAttempt = &now
	switch {
	case localErr != nil || (r.endpointIP.IsValid() && !publicRelayIP(r.endpointIP, local) && err != nil):
		s.State, s.Reason = "blocked", "local_network"
	case err != nil:
		var dnsErr *net.DNSError
		if errors.As(err, &dnsErr) && dnsErr.IsNotFound {
			s.State, s.Reason = "blocked", "no_ipv4"
		} else if r.validLocked(now) {
			s.State, s.Reason = "stale", "lookup_failed"
			return
		} else {
			s.State, s.Reason = "error", "lookup_failed"
			if s.LastSuccess != nil {
				s.State = "expired"
			}
		}
	case len(ips) == 0:
		s.State, s.Reason = "blocked", "no_ipv4"
	default:
		for _, ip := range ips {
			if !publicRelayIP(ip, local) || ip == r.clientAddr.Addr() {
				s.State, s.Reason = "blocked", "unsafe_address"
				r.retireLocked()
				return
			}
			if ip != ips[0] {
				s.State, s.Reason = "blocked", "multiple_addresses"
				r.retireLocked()
				return
			}
		}
		if ips[0] != r.endpointIP || !r.validLocked(now) {
			r.retireLocked()
		}
		expires := now.Add(relayLease)
		r.endpointIP = ips[0]
		s.IP, s.State, s.Reason = ips[0].String(), "ready", ""
		s.LastSuccess, s.ExpiresAt = &now, &expires
		return
	}
	r.retireLocked()
}

func (r *DNSRelay) retireLocked() {
	r.endpointIP = netip.Addr{}
	r.status.IP = ""
	r.status.ExpiresAt = nil
	// Closing the connected peer wakes the HY2 receive loop. The next
	// datagram recreates only this session, even with the same session ID.
	for c := range r.sessions {
		delete(r.sessions, c)
		_ = c.socket.Close()
	}
}

func (r *DNSRelay) validLocked(now time.Time) bool {
	return r.endpointIP.IsValid() && r.status.ExpiresAt != nil && now.Before(*r.status.ExpiresAt)
}

func (r *DNSRelay) Status() DNSRelayStatus {
	r.mu.RLock()
	defer r.mu.RUnlock()
	s := r.status
	if r.endpointIP.IsValid() && !r.validLocked(time.Now()) {
		s.State, s.IP, s.Reason = "expired", "", "lookup_failed"
		s.ExpiresAt = nil
	}
	return s
}

func (r *DNSRelay) UDP(addr *AddrEx) (UDPConn, error) {
	if err := r.CheckUDP(addr); err != nil {
		return nil, err
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	if !r.validLocked(time.Now()) {
		return nil, errRelayUnavailable
	}
	peer := netip.AddrPortFrom(r.endpointIP, r.port)
	sock, err := net.DialUDP("udp4", nil, net.UDPAddrFromAddrPort(peer))
	if err != nil {
		return nil, err
	}
	c := &dnsRelayConn{socket: sock, relay: r, peer: AddrEx{Host: r.clientAddr.Addr().String(), Port: r.clientAddr.Port()}}
	r.sessions[c] = struct{}{}
	return c, nil
}

type dnsRelayConn struct {
	socket *net.UDPConn
	relay  *DNSRelay
	peer   AddrEx
}

func (c *dnsRelayConn) Close() error {
	r := c.relay
	r.mu.Lock()
	defer r.mu.Unlock()
	if _, active := r.sessions[c]; !active {
		return nil
	}
	delete(r.sessions, c)
	return c.socket.Close()
}

func (c *dnsRelayConn) ReadFrom(b []byte) (int, *AddrEx, error) {
	n, err := c.socket.Read(b)
	if err != nil {
		return 0, nil, err
	}
	r := c.relay
	r.mu.RLock()
	defer r.mu.RUnlock()
	if _, active := r.sessions[c]; !active || !r.validLocked(time.Now()) {
		return 0, nil, errRelayUnavailable
	}
	return n, &c.peer, nil
}

func (c *dnsRelayConn) WriteTo(b []byte, addr *AddrEx) (int, error) {
	r := c.relay
	if err := r.CheckUDP(addr); err != nil {
		return 0, err
	}
	r.mu.RLock()
	defer r.mu.RUnlock()
	if _, active := r.sessions[c]; !active || !r.validLocked(time.Now()) {
		return 0, errRelayUnavailable
	}
	return c.socket.Write(b)
}
