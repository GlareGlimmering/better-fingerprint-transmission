package trafficlogger

import (
	"bytes"
	"encoding/json"
	"net"
	"testing"
	"time"

	"github.com/apernet/hysteria/core/v2/server"
	"github.com/stretchr/testify/require"
)

// Check what settlement actually receives after a real bidirectional HY2 exchange.
func TestUDPDownlinkBatch(t *testing.T) {
	for name, policy := range map[string]*server.BandwidthPolicy{
		"nil": nil, "zero": {Version: 1}, "positive": {Version: 1, UploadMbps: 1, DownloadMbps: 1},
	} {
		t.Run(name, func(t *testing.T) {
			stats, dial := settlementServerWithBandwidth(t, policy)
			c, err := dial("meter")
			require.NoError(t, err)
			defer c.Close()
			session, err := c.UDP()
			require.NoError(t, err)
			defer session.Close()
			peer, err := net.ListenPacket("udp4", "127.0.0.1:0")
			require.NoError(t, err)
			defer peer.Close()
			for _, size := range []int{1000, 1452, 3000} {
				data := bytes.Repeat([]byte{byte(size)}, size)
				require.NoError(t, session.Send(data, peer.LocalAddr().String()))
				buf := make([]byte, 4096)
				require.NoError(t, peer.SetDeadline(time.Now().Add(3*time.Second)))
				n, addr, err := peer.ReadFrom(buf)
				require.NoError(t, err)
				require.Equal(t, data, buf[:n])
				_, err = peer.WriteTo(data, addr)
				require.NoError(t, err)
				got := make(chan []byte, 1)
				go func() { b, _, _ := session.Receive(); got <- b }()
				select {
				case b := <-got:
					require.Equal(t, data, b)
				case <-time.After(3 * time.Second):
					t.Fatal("missing reply")
				}
				first := callStats(stats, "GET", "/traffic/batch", "")
				require.Equal(t, 200, first.Code)
				var batch trafficBatch
				require.NoError(t, json.Unmarshal(first.Body.Bytes(), &batch))
				user := batch.Users["account:42"]
				require.NotNil(t, user)
				t.Logf("size=%d tx=%d rx=%d", size, user.Tx, user.Rx)
				require.EqualValues(t, size, user.Tx)
				require.EqualValues(t, size, user.Rx)
				require.Equal(t, first.Body.String(), callStats(stats, "GET", "/traffic/batch", "").Body.String())
				receipt, err := json.Marshal(batch.batchReceipt)
				require.NoError(t, err)
				require.Equal(t, 204, callStats(stats, "POST", "/traffic/ack", string(receipt)).Code)
			}
			var last trafficBatch
			require.NoError(t, json.Unmarshal(callStats(stats, "GET", "/traffic/batch", "").Body.Bytes(), &last))
			require.Empty(t, last.Users)
		})
	}
}
