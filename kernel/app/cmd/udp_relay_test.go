package cmd

import (
	"crypto/tls"
	"net"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/apernet/hysteria/core/v2/client"
	"github.com/apernet/hysteria/core/v2/server"
	"github.com/stretchr/testify/require"
)

func TestUDPRelayRequiresStrictRouting(t *testing.T) {
	c := serverConfig{Outbounds: []serverConfigOutboundEntry{
		{Name: "WG", Type: "udpRelay", UDPRelay: serverConfigOutboundUDPRelay{Addr: "127.0.0.1:51820"}},
	}}
	require.ErrorContains(t, c.fillOutboundConfig(&server.Config{}), "requires strict user outbound routing")
	c.UserOutbounds = map[string]string{"relay": "WG"}
	c.ACL.Rules = []serverConfigACLRule{{Outbound: "WG"}}
	require.ErrorContains(t, c.fillOutboundConfig(&server.Config{}), "cannot combine user outbound routing with ACL")
	c.ACL.Rules = nil
	c.Outbounds[0].UDPRelay.Disabled = true
	config := &server.Config{}
	require.NoError(t, c.fillOutboundConfig(config))
	_, selected, ok := config.OutboundSelector.Select("relay")
	require.False(t, ok)
	require.Nil(t, selected)
}

func TestUDPRelayThroughQUIC(t *testing.T) {
	t.Run("direct endpoint", func(t *testing.T) { testUDPRelayThroughQUIC(t, false) })
	t.Run("logical endpoint", func(t *testing.T) { testUDPRelayThroughQUIC(t, true) })
}

func testUDPRelayThroughQUIC(t *testing.T, mapped bool) {
	t.Helper()
	listen := func() *net.UDPConn {
		conn, err := net.ListenUDP("udp4", &net.UDPAddr{IP: net.IPv4(127, 0, 0, 1)})
		require.NoError(t, err)
		t.Cleanup(func() { _ = conn.Close() })
		return conn
	}
	peer, other, listener := listen(), listen(), listen()
	endpoint, wrongPort := peer.LocalAddr().String(), other.LocalAddr().String()
	target, clientAddr := endpoint, ""
	if mapped {
		target, clientAddr = "198.18.0.1:9000", "198.18.0.1:9000"
	}
	_, port, err := net.SplitHostPort(target)
	require.NoError(t, err)
	wrongIP := net.JoinHostPort("127.0.0.2", port)

	tcpTarget := httptest.NewTLSServer(nil)
	t.Cleanup(tcpTarget.Close)
	c := serverConfig{
		Outbounds: []serverConfigOutboundEntry{
			{Name: "DIRECT", Type: "direct"},
			{Name: "WG", Type: "udpRelay", UDPRelay: serverConfigOutboundUDPRelay{Addr: endpoint, ClientAddr: clientAddr}},
		},
		UserOutbounds: map[string]string{"relay": "wg", "ordinary": "DIRECT"},
		Auth: serverConfigAuth{
			Type: "userpass", UserPass: map[string]string{"relay": "demo", "ordinary": "demo", "unbound": "demo"},
		},
	}
	config := &server.Config{
		Conn:        listener,
		TLSConfig:   server.TLSConfig{Certificates: []tls.Certificate{tcpTarget.TLS.Certificates[0]}},
		RequestHook: &redirectUDPRelayTestHook{target: target},
	}
	require.NoError(t, c.fillOutboundConfig(config))
	require.NoError(t, c.fillAuthenticator(config))
	s, err := server.NewServer(config)
	require.NoError(t, err)
	t.Cleanup(func() { _ = s.Close() })
	go func() { _ = s.Serve() }()

	dial := func(auth string) (client.Client, error) {
		c, _, err := client.NewClient(&client.Config{
			ServerAddr: listener.LocalAddr(), Auth: auth,
			TLSConfig: client.TLSConfig{InsecureSkipVerify: true},
		})
		if err == nil {
			t.Cleanup(func() { _ = c.Close() })
		}
		return c, err
	}
	relay, err := dial("relay:demo")
	require.NoError(t, err)
	_, err = relay.TCP(tcpTarget.Listener.Addr().String())
	require.ErrorContains(t, err, "does not support TCP")

	udp, err := relay.UDP()
	require.NoError(t, err)
	t.Cleanup(func() { _ = udp.Close() })
	got := make(chan string, 1)
	go func() {
		payload, from, err := udp.Receive()
		if err == nil {
			got <- string(payload) + " from " + from
		}
	}()
	require.NoError(t, udp.Send([]byte("first"), target))
	buf := make([]byte, 64)
	require.NoError(t, peer.SetReadDeadline(time.Now().Add(2*time.Second)))
	n, source, err := peer.ReadFromUDP(buf)
	require.NoError(t, err)
	require.Equal(t, "first", string(buf[:n]))
	_, err = peer.WriteToUDP([]byte("reply"), source)
	require.NoError(t, err)
	select {
	case reply := <-got:
		require.Equal(t, "reply from "+target, reply)
	case <-time.After(2 * time.Second):
		t.Fatal("no reply from fixed UDP peer")
	}

	wrongFirst, err := relay.UDP()
	require.NoError(t, err)
	t.Cleanup(func() { _ = wrongFirst.Close() })
	require.NoError(t, wrongFirst.Send([]byte("hook must not rewrite this"), wrongPort))
	require.NoError(t, udp.Send([]byte("incorrect port"), wrongPort))
	require.NoError(t, udp.Send([]byte("incorrect IP"), wrongIP))
	if mapped {
		require.NoError(t, udp.Send([]byte("physical loopback address"), endpoint))
		require.NoError(t, udp.Send([]byte("incorrect logical port"), "198.18.0.1:9001"))
	}
	require.NoError(t, other.SetReadDeadline(time.Now().Add(150*time.Millisecond)))
	_, _, err = other.ReadFromUDP(buf)
	var timeout net.Error
	require.ErrorAs(t, err, &timeout)
	require.True(t, timeout.Timeout())
	require.NoError(t, peer.SetReadDeadline(time.Now().Add(150*time.Millisecond)))
	_, _, err = peer.ReadFromUDP(buf)
	require.ErrorAs(t, err, &timeout)
	require.True(t, timeout.Timeout(), "incorrect targets must not be rewritten to the peer")

	ordinary, err := dial("ordinary:demo")
	require.NoError(t, err)
	tcp, err := ordinary.TCP(tcpTarget.Listener.Addr().String())
	require.NoError(t, err)
	require.NoError(t, tcp.Close())
	_, err = dial("unbound:demo")
	require.Error(t, err)
}

type redirectUDPRelayTestHook struct{ target string }

func (*redirectUDPRelayTestHook) Check(isUDP bool, _ string) bool { return isUDP }

func (*redirectUDPRelayTestHook) TCP(server.HyStream, *string) ([]byte, error) { return nil, nil }

func (h *redirectUDPRelayTestHook) UDP(_ [][]byte, addr *string) (bool, error) {
	*addr = h.target
	return true, nil
}

func TestUDPRelayDNSConfig(t *testing.T) {
	good := serverConfigOutboundUDPRelay{Host: "exit.example", Port: 51820, ClientAddr: "198.18.0.1:9000"}
	c := serverConfig{UserOutbounds: map[string]string{"strict": "exit"}, Outbounds: []serverConfigOutboundEntry{{Name: "exit", Type: "udpRelay", UDPRelay: good}}}
	config := &server.Config{}
	require.NoError(t, c.fillOutboundConfig(config))
	require.Contains(t, dnsRelays(config), "exit")
	_, ob, ok := config.OutboundSelector.Select("strict")
	require.True(t, ok)
	require.NoError(t, ob.CheckUDP(nil, good.ClientAddr))
	require.Error(t, ob.CheckUDP(nil, "11.22.33.41:51820"))
	_, err := ob.UDP(nil, good.ClientAddr)
	require.Error(t, err)
	for _, alter := range []func(*serverConfigOutboundUDPRelay){
		func(cfg *serverConfigOutboundUDPRelay) { cfg.Addr = "127.0.0.1:51820" },
		func(cfg *serverConfigOutboundUDPRelay) { cfg.Port = -1 },
		func(cfg *serverConfigOutboundUDPRelay) { cfg.Port = 65536 },
		func(cfg *serverConfigOutboundUDPRelay) { cfg.Port = 0 },
		func(cfg *serverConfigOutboundUDPRelay) { cfg.Host = "" },
		func(cfg *serverConfigOutboundUDPRelay) { cfg.ClientAddr = "" },
	} {
		c.Outbounds[0].UDPRelay = good
		alter(&c.Outbounds[0].UDPRelay)
		require.Error(t, c.fillOutboundConfig(&server.Config{}))
	}
	good.Disabled = true
	c.Outbounds[0].UDPRelay = good
	require.NoError(t, c.fillOutboundConfig(config))
	require.Empty(t, dnsRelays(config))
	_, _, ok = config.OutboundSelector.Select("strict")
	require.False(t, ok)
}
