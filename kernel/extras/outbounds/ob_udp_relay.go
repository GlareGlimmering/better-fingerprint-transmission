package outbounds

import (
	"errors"
	"net"
	"net/netip"
)

var errUDPRelayTarget = errors.New("UDP relay refused a destination other than its configured endpoint")

type udpRelayOutbound struct {
	endpoint   netip.AddrPort
	clientAddr netip.AddrPort
}

func NewUDPRelayOutbound(addr string) (PluggableOutbound, error) {
	endpoint, err := parseUDPRelayAddr(addr)
	if err != nil {
		return nil, err
	}
	return &udpRelayOutbound{endpoint: endpoint, clientAddr: endpoint}, nil
}

// NewMappedUDPRelayOutbound keeps legacy loopback mappings and allows a
// dedicated benchmark-network target for a fixed remote endpoint.
func NewMappedUDPRelayOutbound(addr, clientAddr string) (PluggableOutbound, error) {
	endpoint, err := parseUDPRelayAddr(addr)
	if err != nil {
		return nil, err
	}
	if endpoint.Addr().IsLoopback() {
		return NewLocalUDPRelayOutbound(addr, clientAddr)
	}
	target, err := parseUDPRelayAddr(clientAddr)
	if err != nil || !netip.MustParsePrefix("198.18.0.0/15").Contains(target.Addr()) || target.Addr() == endpoint.Addr() {
		return nil, errors.New("fixed relay requires a distinct logical clientAddr in 198.18.0.0/15")
	}
	return &udpRelayOutbound{endpoint: endpoint, clientAddr: target}, nil
}

// NewLocalUDPRelayOutbound maps exactly one client address to a loopback peer.
func NewLocalUDPRelayOutbound(addr, clientAddr string) (PluggableOutbound, error) {
	endpoint, err := parseUDPRelayAddr(addr)
	if err != nil || !endpoint.Addr().IsLoopback() {
		return nil, errors.New("UDP relay addr must be a literal IPv4 loopback address with a nonzero port when clientAddr is set")
	}
	target, err := parseUDPRelayAddr(clientAddr)
	if err != nil || target == endpoint {
		return nil, errors.New("UDP relay clientAddr must be a literal unicast IPv4 address with a nonzero port, distinct from addr")
	}
	return &udpRelayOutbound{endpoint: endpoint, clientAddr: target}, nil
}

func parseUDPRelayAddr(addr string) (netip.AddrPort, error) {
	endpoint, err := netip.ParseAddrPort(addr)
	if err != nil || !endpoint.Addr().Is4() || endpoint.Port() == 0 ||
		endpoint.Addr().IsUnspecified() || endpoint.Addr().IsMulticast() ||
		endpoint.Addr() == netip.AddrFrom4([4]byte{255, 255, 255, 255}) {
		return netip.AddrPort{}, errors.New("UDP relay endpoint must be a literal unicast IPv4 address with a nonzero port")
	}
	return endpoint, nil
}

func (*udpRelayOutbound) DisableRequestHook() bool { return true }

func (*udpRelayOutbound) TCP(*AddrEx) (net.Conn, error) {
	return nil, errors.New("UDP relay does not support TCP")
}

func (o *udpRelayOutbound) CheckUDP(addr *AddrEx) error {
	ip, err := netip.ParseAddr(addr.Host)
	if err != nil || ip != o.clientAddr.Addr() || addr.Port != o.clientAddr.Port() {
		return errUDPRelayTarget
	}
	return nil
}

func (o *udpRelayOutbound) UDP(addr *AddrEx) (UDPConn, error) {
	if err := o.CheckUDP(addr); err != nil {
		return nil, err
	}
	// A connected UDP socket accepts datagrams only from the configured peer.
	conn, err := net.DialUDP("udp4", nil, net.UDPAddrFromAddrPort(o.endpoint))
	if err != nil {
		return nil, err
	}
	return &udpRelayConn{
		UDPConn: conn, outbound: o,
		peer: AddrEx{Host: o.clientAddr.Addr().String(), Port: o.clientAddr.Port()},
	}, nil
}

type udpRelayConn struct {
	*net.UDPConn
	outbound *udpRelayOutbound
	peer     AddrEx
}

func (c *udpRelayConn) ReadFrom(b []byte) (int, *AddrEx, error) {
	n, err := c.Read(b)
	if err != nil {
		return n, nil, err
	}
	return n, &c.peer, nil
}

func (c *udpRelayConn) WriteTo(b []byte, addr *AddrEx) (int, error) {
	if err := c.outbound.CheckUDP(addr); err != nil {
		return 0, err
	}
	return c.Write(b)
}
