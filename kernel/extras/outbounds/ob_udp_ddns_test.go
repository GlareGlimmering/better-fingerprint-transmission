package outbounds

import (
	"errors"
	"net"
	"net/netip"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
)

func TestDNSRelayConfigAndBinding(t *testing.T) {
	for _, host := range []string{"", "localhost", "bad..test", "-bad.test", "bad-.test", "abc:80", "1.2.3.4", "::1", "https://exit.example", "a b.test", "x.test.."} {
		_, err := NewDNSRelay(host, 51820, "198.18.0.1:9000")
		require.Error(t, err, host)
	}
	_, err := NewDNSRelay("exit.example", 0, "198.18.0.1:9000")
	require.Error(t, err)
	_, err = NewDNSRelay("exit.example", 51820, "name:9000")
	require.Error(t, err)
	r, err := NewDNSRelay("Exit.Example.", 51820, "198.18.0.1:9000")
	require.NoError(t, err)
	require.Equal(t, "exit.example.", r.host)
	require.True(t, r.DisableRequestHook())
	target := &AddrEx{Host: "198.18.0.1", Port: 9000}
	require.NoError(t, r.CheckUDP(target))
	_, err = r.TCP(target)
	require.Error(t, err)
	_, err = r.UDP(target)
	require.ErrorIs(t, err, errRelayUnavailable)
	for _, bad := range []AddrEx{{Host: "198.18.0.2", Port: 9000}, {Host: "198.18.0.1", Port: 9001}, {Host: "exit.example", Port: 51820}, {Host: "11.22.33.41", Port: 51820}} {
		_, err = r.UDP(&bad)
		require.ErrorIs(t, err, errUDPRelayTarget)
	}
}

func TestDNSRelayRebinding(t *testing.T) {
	r, err := NewDNSRelay("exit.example", 51820, "198.18.0.1:9000")
	require.NoError(t, err)
	valid := netip.MustParseAddr("11.22.33.41")
	local := []net.Addr{&net.IPNet{IP: net.IPv4(11, 22, 34, 1), Mask: net.CIDRMask(24, 32)}}
	for _, bad := range []string{"0.0.0.1", "127.0.0.1", "10.1.2.3", "172.16.2.2", "192.168.1.1", "100.100.100.200", "169.254.169.254", "168.63.129.16", "192.0.0.10", "192.0.2.1", "198.18.0.2", "198.51.100.1", "203.0.113.4", "224.0.0.1", "240.1.2.3", "255.255.255.255", "11.22.34.1", "11.22.34.22", "::1", "::ffff:11.22.33.41", "2001:db8::1"} {
		ip := netip.MustParseAddr(bad)
		for _, answer := range [][]netip.Addr{{ip}, {valid, ip}, {ip, valid}} {
			r.update(time.Now(), []netip.Addr{valid}, nil, local, nil)
			require.Equal(t, "ready", r.Status().State)
			r.update(time.Now(), answer, nil, local, nil)
			require.Equal(t, "blocked", r.Status().State, bad)
			require.Empty(t, r.Status().IP, bad)
		}
	}
	r.update(time.Now(), []netip.Addr{valid, netip.MustParseAddr("11.22.33.42")}, nil, local, nil)
	require.Equal(t, "multiple_addresses", r.Status().Reason)
	r.update(time.Now(), []netip.Addr{valid}, nil, nil, errors.New("cannot enumerate interfaces"))
	require.Equal(t, "local_network", r.Status().Reason)
}

func TestDNSRelayLease(t *testing.T) {
	r, err := NewDNSRelay("exit.example", 51820, "198.18.0.1:9000")
	require.NoError(t, err)
	now := time.Now()
	valid := []netip.Addr{netip.MustParseAddr("11.22.33.41")}
	fail := &net.DNSError{IsTemporary: true}
	r.update(now, nil, fail, nil, nil)
	require.Equal(t, "error", r.Status().State)
	r.update(now, valid, nil, nil, nil)
	r.update(now.Add(relayLease-time.Second), nil, fail, nil, nil)
	s := r.Status()
	require.Equal(t, "stale", s.State)
	require.Equal(t, now, *s.LastSuccess)
	require.Equal(t, now.Add(relayLease), *s.ExpiresAt)
	r.update(now.Add(relayLease), nil, fail, nil, nil)
	require.Equal(t, "expired", r.Status().State)
	require.Empty(t, r.Status().IP)
	r.update(now, valid, nil, nil, nil)
	r.update(now, nil, &net.DNSError{IsNotFound: true}, nil, nil)
	require.Equal(t, "blocked", r.Status().State)
	require.Empty(t, r.Status().IP)
	r.update(now.Add(-relayLease), valid, nil, nil, nil)
	require.Equal(t, "expired", r.Status().State)
	_, err = r.UDP(&AddrEx{Host: "198.18.0.1", Port: 9000})
	require.ErrorIs(t, err, errRelayUnavailable)
	r.update(now, valid, nil, nil, nil)
	require.Equal(t, "ready", r.Status().State)
}

func TestDNSRelayRetiresOnlyChangedSessions(t *testing.T) {
	r, err := NewDNSRelay("exit.example", 51820, "198.18.0.1:9000")
	require.NoError(t, err)
	first := []netip.Addr{netip.MustParseAddr("11.22.33.41")}
	r.update(time.Now(), first, nil, nil, nil)
	// Use local sockets without relaxing any production address checks.
	peer, err := net.ListenUDP("udp4", &net.UDPAddr{IP: net.IPv4(127, 0, 0, 1)})
	require.NoError(t, err)
	defer peer.Close()
	sock, err := net.DialUDP("udp4", nil, peer.LocalAddr().(*net.UDPAddr))
	require.NoError(t, err)
	defer sock.Close()
	c := &dnsRelayConn{relay: r, socket: sock}
	r.sessions[c] = struct{}{}
	addr := &AddrEx{Host: "198.18.0.1", Port: 9000}
	_, err = c.WriteTo([]byte("wrong"), &AddrEx{Host: "127.0.0.1", Port: 51820})
	require.ErrorIs(t, err, errUDPRelayTarget)
	r.update(time.Now(), first, nil, nil, nil)
	_, err = c.WriteTo([]byte("ok"), addr)
	require.NoError(t, err)
	done := make(chan error, 1)
	go func() { _, _, err := c.ReadFrom(make([]byte, 32)); done <- err }()
	r.update(time.Now(), []netip.Addr{netip.MustParseAddr("11.22.33.42")}, nil, nil, nil)
	select {
	case err := <-done:
		require.Error(t, err)
	case <-time.After(time.Second):
		t.Fatal("blocked read survived rotation")
	}
	_, err = c.WriteTo([]byte("stale"), addr)
	require.ErrorIs(t, err, errRelayUnavailable)
	require.NoError(t, c.Close())
	require.Empty(t, r.sessions)
}
