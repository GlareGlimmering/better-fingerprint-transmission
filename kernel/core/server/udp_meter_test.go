package server

import (
	"context"
	"crypto/tls"
	"fmt"
	"testing"
	"time"

	"github.com/apernet/hysteria/core/v2/internal/protocol"
	"github.com/apernet/quic-go"
	"github.com/stretchr/testify/require"
)

type udpMeterLog struct {
	TrafficLogger
	calls int
	rx    uint64
	deny  bool
}

func (l *udpMeterLog) LogTraffic(_ string, tx, rx uint64) bool {
	l.calls++
	l.rx += rx
	return !l.deny
}

// Use the real QUIC size check. Closing just before fragment 1 exercises a
// transport failure after fragment 0 has already been submitted.
type meterSender struct {
	*udpIOImpl
	partial bool
	sent    int
}

func (s *meterSender) SendMessage(b []byte, m *protocol.UDPMessage) error {
	if s.partial && m.FragID == 1 {
		_ = s.Conn.CloseWithError(0, "fixture")
	}
	err := s.udpIOImpl.SendMessage(b, m)
	if err == nil {
		s.sent++
	}
	return err
}

func meterTransport(t *testing.T) *quic.Conn {
	t.Helper()
	cert, err := tls.LoadX509KeyPair("../internal/integration_tests/test.crt", "../internal/integration_tests/test.key")
	require.NoError(t, err)
	qc := &quic.Config{EnableDatagrams: true, DisablePathMTUDiscovery: true}
	ln, err := quic.ListenAddr("127.0.0.1:0", &tls.Config{Certificates: []tls.Certificate{cert}, NextProtos: []string{"meter"}}, qc)
	require.NoError(t, err)
	t.Cleanup(func() { _ = ln.Close() })
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	peer, err := quic.DialAddr(ctx, ln.Addr().String(), &tls.Config{InsecureSkipVerify: true, NextProtos: []string{"meter"}}, qc.Clone())
	require.NoError(t, err)
	t.Cleanup(func() { _ = peer.CloseWithError(0, "") })
	conn, err := ln.Accept(ctx)
	require.NoError(t, err)
	t.Cleanup(func() { _ = conn.CloseWithError(0, "") })
	return conn
}

func TestUDPDownlinkMeter(t *testing.T) {
	for _, rate := range []int{-1, 0, 1} {
		for _, tc := range []struct {
			name string
			size int
		}{
			{"plain", 1000}, {"split", 1452}, {"large", 3000}, {"noLogger", 3000}, {"quota", 3000}, {"partial", 3000}, {"rate", 3000},
		} {
			if tc.name == "rate" && rate <= 0 {
				continue
			}
			t.Run(fmt.Sprintf("rate%d/%s", rate, tc.name), func(t *testing.T) {
				l := &udpMeterLog{deny: tc.name == "quota"}
				u := &udpIOImpl{Conn: meterTransport(t)}
				if tc.name != "noLogger" {
					u.TrafficLogger = l
				}
				if rate >= 0 {
					u.Bandwidth = NewPayloadBudget(BandwidthPolicy{Version: 1, DownloadMbps: rate})
				}
				if tc.name == "rate" {
					u.Bandwidth.download.SetBurst(1)
				}
				s := &meterSender{udpIOImpl: u, partial: tc.name == "partial"}
				e := &udpSessionEntry{IO: s, ID: 1, manager: &udpSessionManager{}}
				msg := &protocol.UDPMessage{SessionID: 1, FragCount: 1, Addr: "fixed", Data: make([]byte, tc.size)}
				allowed := u.allowPayload(false, tc.size)
				var err error
				if allowed {
					err = e.sendMessageAutoFrag(make([]byte, protocol.MaxUDPSize), msg)
				}
				t.Logf("input=%d callbacks=%d rx=%d accepted frames=%d", tc.size, l.calls, l.rx, s.sent)
				if tc.name == "noLogger" || tc.name == "rate" {
					require.Zero(t, l.calls)
				} else {
					require.Equal(t, 1, l.calls)
					require.Equal(t, uint64(tc.size), l.rx)
				}
				switch tc.name {
				case "quota":
					if rate < 0 {
						require.ErrorIs(t, err, errDisconnect)
					} else {
						require.False(t, allowed)
					}
					require.Zero(t, s.sent)
					require.Error(t, u.Conn.Context().Err())
				case "rate":
					require.False(t, allowed)
					require.Zero(t, s.sent)
					require.NoError(t, u.Conn.Context().Err())
				case "partial":
					require.Error(t, err)
					require.Equal(t, 1, s.sent)
				default:
					require.NoError(t, err)
					if tc.name == "plain" {
						require.Equal(t, 1, s.sent)
					} else {
						require.Greater(t, s.sent, 1)
					}
				}
			})
		}
	}
}
