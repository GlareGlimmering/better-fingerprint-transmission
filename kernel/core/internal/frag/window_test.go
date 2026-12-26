package frag

import (
	"testing"
	"time"

	"github.com/apernet/hysteria/core/v2/internal/protocol"
	"github.com/stretchr/testify/require"
)

func TestSequenceWrapAndQuarantine(t *testing.T) {
	var s Sequence
	for i := 1; i <= 65535; i++ {
		id, err := s.next(time.Duration(i) * time.Microsecond)
		if err != nil || int(id) != i {
			t.Fatalf("group %d got %d, %v", i, id, err)
		}
	}
	for range 3 {
		id, err := s.next(ReuseDelay)
		require.ErrorIs(t, err, ErrIDBusy)
		require.Zero(t, id)
	}
	for i := 1; i <= 65535; i++ {
		id, err := s.next(ReuseDelay + time.Second)
		if err != nil || int(id) != i {
			t.Fatalf("second cycle %d got %d, %v", i, id, err)
		}
	}
}

func fragment(id uint16, part uint8, data string) *protocol.UDPMessage {
	return &protocol.UDPMessage{SessionID: 42, PacketID: id, FragID: part, FragCount: 2, Addr: "exit:99", Data: []byte(data)}
}
func TestInterleavedFragments(t *testing.T) {
	var d Defragger
	now := time.Now()
	for _, m := range []*protocol.UDPMessage{fragment(1, 0, "A"), fragment(2, 1, "b"), fragment(3, 1, "c"), fragment(2, 1, "b"), fragment(4, 0, "D")} {
		require.Nil(t, d.feed(m, now))
	}
	require.Equal(t, "Bb", string(d.feed(fragment(2, 0, "B"), now).Data))
	require.Equal(t, "Aa", string(d.feed(fragment(1, 1, "a"), now).Data))
	require.Nil(t, d.feed(fragment(1, 1, "a"), now))
	require.Nil(t, d.feed(fragment(1, 0, "A"), now))
	// Lost head and lost tail. Delayed fragments must not revive either.
	now = now.Add(groupTTL)
	require.Nil(t, d.feed(fragment(3, 0, "C"), now))
	require.Nil(t, d.feed(fragment(4, 1, "d"), now))
	require.EqualValues(t, 2, d.Expired)
	require.Zero(t, d.buffered)
	require.Empty(t, d.groups)
	// The first packet after a long idle period may be a valid wrap.
	require.Nil(t, d.feed(fragment(5, 0, "old"), now))
	now = now.Add(ReuseDelay)
	require.Nil(t, d.feed(fragment(5, 1, "tail"), now))
	require.Equal(t, "newtail", string(d.feed(fragment(5, 0, "new"), now).Data))
}
func TestConflictInvalidatesWholeGroup(t *testing.T) {
	for _, change := range []func(*protocol.UDPMessage){
		func(m *protocol.UDPMessage) { m.Addr = "other:99" },
		func(m *protocol.UDPMessage) { m.SessionID++ },
		func(m *protocol.UDPMessage) { m.FragCount++ },
		func(m *protocol.UDPMessage) { m.FragID = 0 },
	} {
		var d Defragger
		require.Nil(t, d.Feed(fragment(1, 0, "a")))
		m := fragment(1, 1, "b")
		change(m)
		require.Nil(t, d.Feed(m))
		require.Nil(t, d.Feed(fragment(1, 1, "c")))
		require.EqualValues(t, 1, d.Conflicts)
		require.Zero(t, d.buffered)
	}
}
func TestReassemblyBounds(t *testing.T) {
	var d Defragger
	for i := 0; i < 100; i++ {
		m := fragment(uint16(i), 0, "x")
		m.Data = make([]byte, 4096)
		require.Nil(t, d.Feed(m))
		require.LessOrEqual(t, len(d.groups), maxGroups)
		require.LessOrEqual(t, d.buffered, maxBuffered)
	}
	require.Positive(t, d.Evictions)
	require.Nil(t, d.Feed(fragment(99, 1, "extra")))
	require.LessOrEqual(t, d.buffered, maxBuffered)
}

func TestWrapAfterMissingTail(t *testing.T) {
	var s Sequence
	var d Defragger
	now := time.Now()
	for n := 0; n < 65538; n++ {
		elapsed := time.Duration(n) * time.Millisecond
		id, err := s.next(elapsed)
		if err != nil {
			t.Fatal(err)
		}
		head := fragment(id, 0, "head")
		if n == 0 {
			head.Data = []byte("stale")
		}
		if d.feed(head, now.Add(elapsed)) != nil {
			t.Fatal("premature completion")
		}
		if n == 0 {
			continue
		}
		msg := d.feed(fragment(id, 1, "tail"), now.Add(elapsed))
		if msg == nil || string(msg.Data) != "headtail" {
			t.Fatalf("bad group %d", n)
		}
	}
	require.EqualValues(t, 1, d.Expired)
}
