package client

import (
	"sync"
	"testing"

	"github.com/apernet/hysteria/core/v2/internal/protocol"
	"github.com/apernet/quic-go"
	"github.com/stretchr/testify/require"
)

func TestConcurrentFragmentSend(t *testing.T) {
	var ids []uint16
	u := &udpConn{ID: 3, SendFunc: func(_ []byte, m *protocol.UDPMessage) error {
		if m.Size() > 1200 {
			return &quic.DatagramTooLargeError{MaxDatagramPayloadSize: 1200}
		}
		ids = append(ids, m.PacketID)
		return nil
	}}
	var wg sync.WaitGroup
	for range 64 {
		wg.Go(func() {
			if err := u.Send(make([]byte, 1452), "exit:99"); err != nil {
				t.Error(err)
			}
		})
	}
	wg.Wait()
	require.Len(t, ids, 128)
	for i, id := range ids {
		require.Equal(t, uint16(i/2+1), id)
	}
}
