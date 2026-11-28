package outbounds

import (
	"errors"
	"net"
	"net/netip"
)

var errUDPRelayTarget = errors.New("UDP relay refused a destination other than its configured endpoint")

type udpRelayOutbound struct {
	endpoint netip.AddrPort
}

func NewUDPRelayOutbound(addr string) (PluggableOutbound, error) {
	endpoint, err := netip.ParseAddrPort(addr)
	if err != nil || !endpoint.Addr().Is4() || endpoint.Port() == 0 ||
		endpoint.Addr().IsUnspecified() || endpoint.Addr().IsMulticast() ||
		endpoint.Addr() == netip.AddrFrom4([4]byte{255, 255, 255, 255}) {
		return nil, errors.New("UDP relay endpoint must be a literal unicast IPv4 address with a nonzero port")
	}
	return &udpRelayOutbound{endpoint: endpoint}, nil
}

func (*udpRelayOutbound) DisableRequestHook() bool { return true }

func (*udpRelayOutbound) TCP(*AddrEx) (net.Conn, error) {
	return nil, errors.New("UDP relay does not support TCP")
}

func (o *udpRelayOutbound) CheckUDP(addr *AddrEx) error {
	ip, err := netip.ParseAddr(addr.Host)
	if err != nil || ip != o.endpoint.Addr() || addr.Port != o.endpoint.Port() {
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
		peer: AddrEx{Host: o.endpoint.Addr().String(), Port: o.endpoint.Port()},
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
