package server

import (
	"bytes"
	"sync"
	"testing"
	"time"

	"github.com/apernet/hysteria/core/v2/internal/frag"
	"github.com/apernet/hysteria/core/v2/internal/protocol"
	"github.com/apernet/quic-go"
	"github.com/stretchr/testify/require"
)

type splitIO struct {
	udpIO
	packets []protocol.UDPMessage
}

func (s *splitIO) SendMessage(_ []byte, m *protocol.UDPMessage) error {
	if m.Size() > 1200 {
		return &quic.DatagramTooLargeError{MaxDatagramPayloadSize: 1200}
	}
	s.packets = append(s.packets, *m)
	return nil
}

func TestSessionFragmentLifetime(t *testing.T) {
	manager := newUDPSessionManager(nil, nil, time.Minute)
	io := &splitIO{}
	send := func(id uint32, n int) {
		// Recreate the local entry without changing the peer's SessionID.
		e := &udpSessionEntry{manager: manager, ID: id, IO: io}
		msg := &protocol.UDPMessage{SessionID: id, FragCount: 1, Addr: "exit:99", Data: bytes.Repeat([]byte{byte(id)}, n)}
		require.NoError(t, e.sendMessageAutoFrag(nil, msg))
	}
	send(7, 100)
	send(7, 1452)
	send(8, 1452)
	manager.expireSequences(time.Now().Add(time.Second))
	send(7, 1452)
	require.Len(t, io.packets, 7)
	for i, want := range []uint16{0, 1, 1, 1, 1, 2, 2} {
		require.Equal(t, want, io.packets[i].PacketID)
	}
	require.Equal(t, uint8(0), io.packets[5].FragID)
	require.Equal(t, uint8(1), io.packets[6].FragID)
	manager.expireSequences(time.Now().Add(frag.ReuseDelay))
	require.Empty(t, manager.sequences)
}
func TestConcurrentPacketIDs(t *testing.T) {
	m := newUDPSessionManager(nil, nil, time.Minute)
	out := make(chan uint16, 4096)
	var wg sync.WaitGroup
	for range 8 {
		wg.Go(func() {
			for range 512 {
				id, err := m.nextPacketID(42)
				if err != nil {
					t.Error(err)
					return
				}
				out <- id
			}
		})
	}
	wg.Wait()
	close(out)
	ids := map[uint16]bool{}
	for id := range out {
		require.NotZero(t, id)
		require.False(t, ids[id])
		ids[id] = true
	}
	require.Len(t, ids, 4096)
}
