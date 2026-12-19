package outbounds

import (
	"net"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
)

func TestUDPRelayEndpointValidation(t *testing.T) {
	for _, addr := range []string{
		"example.test:51820", "192.0.2.1:0", "[::1]:51820", "[::ffff:192.0.2.1]:51820",
		"0.0.0.0:51820", "255.255.255.255:51820", "224.0.0.1:51820",
	} {
		_, err := NewUDPRelayOutbound(addr)
		require.Error(t, err, addr)
	}
}

func TestUDPRelayRejectsRetargetingAndUnexpectedReplies(t *testing.T) {
	listen := func() *net.UDPConn {
		conn, err := net.ListenUDP("udp4", &net.UDPAddr{IP: net.IPv4(127, 0, 0, 1)})
		require.NoError(t, err)
		t.Cleanup(func() { _ = conn.Close() })
		require.NoError(t, conn.SetDeadline(time.Now().Add(2*time.Second)))
		return conn
	}
	peer, stranger := listen(), listen()
	target := &AddrEx{Host: "127.0.0.1", Port: uint16(peer.LocalAddr().(*net.UDPAddr).Port)}
	outbound, err := NewUDPRelayOutbound(target.String())
	require.NoError(t, err)

	_, err = outbound.TCP(target)
	require.Error(t, err)
	conn, err := outbound.UDP(target)
	require.NoError(t, err)
	t.Cleanup(func() { _ = conn.Close() })
	require.NoError(t, conn.(*udpRelayConn).SetDeadline(time.Now().Add(2*time.Second)))

	for _, addr := range []*AddrEx{
		{Host: "127.0.0.2", Port: target.Port},
		{Host: target.Host, Port: uint16(stranger.LocalAddr().(*net.UDPAddr).Port)},
		{Host: "localhost", Port: target.Port, ResolveInfo: &ResolveInfo{IPv4: net.IPv4(127, 0, 0, 1)}},
	} {
		require.ErrorIs(t, outbound.CheckUDP(addr), errUDPRelayTarget)
		_, err = outbound.UDP(addr)
		require.ErrorIs(t, err, errUDPRelayTarget)
		_, err = conn.WriteTo([]byte("blocked"), addr)
		require.ErrorIs(t, err, errUDPRelayTarget)
	}
	_, err = conn.WriteTo([]byte("hello"), target)
	require.NoError(t, err)
	buf := make([]byte, 64)
	n, source, err := peer.ReadFromUDP(buf)
	require.NoError(t, err)
	require.Equal(t, "hello", string(buf[:n]))

	_, err = stranger.WriteToUDP([]byte("wrong source port"), source)
	require.NoError(t, err)
	_, err = peer.WriteToUDP([]byte("from configured peer"), source)
	require.NoError(t, err)
	n, from, err := conn.ReadFrom(buf)
	require.NoError(t, err)
	require.Equal(t, "from configured peer", string(buf[:n]))
	require.Equal(t, target.String(), from.String())
}

func TestLocalUDPRelayRequiresDistinctClientAddrAndLoopback(t *testing.T) {
	for _, addr := range []string{"192.0.2.10:51820", "0.0.0.0:51820", "localhost:51820", "[::1]:51820"} {
		_, err := NewLocalUDPRelayOutbound(addr, "198.18.0.1:9000")
		require.ErrorContains(t, err, "loopback", addr)
	}
	for _, target := range []string{"local.test:9000", "198.18.0.1:0", "127.0.0.1:51820"} {
		_, err := NewLocalUDPRelayOutbound("127.0.0.1:51820", target)
		require.ErrorContains(t, err, "clientAddr", target)
	}
	outbound, err := NewLocalUDPRelayOutbound("127.0.0.1:51820", "198.18.0.1:9000")
	require.NoError(t, err)
	require.NoError(t, outbound.CheckUDP(&AddrEx{Host: "198.18.0.1", Port: 9000}))
	require.ErrorIs(t, outbound.CheckUDP(&AddrEx{Host: "127.0.0.1", Port: 51820}), errUDPRelayTarget)
}

func TestFixedMappedTarget(t *testing.T) {
	ob, err := NewMappedUDPRelayOutbound("192.0.2.10:51820", "198.19.1.2:9000")
	require.NoError(t, err)
	r := ob.(*udpRelayOutbound)
	require.Equal(t, "192.0.2.10:51820", r.endpoint.String())
	require.NoError(t, r.CheckUDP(&AddrEx{Host: "198.19.1.2", Port: 9000}))
	require.Error(t, r.CheckUDP(&AddrEx{Host: "192.0.2.10", Port: 51820}))
	require.Error(t, r.CheckUDP(&AddrEx{Host: "198.19.1.2", Port: 9001}))
	_, err = NewMappedUDPRelayOutbound("192.0.2.10:51820", "10.0.0.1:9000")
	require.Error(t, err)
}
