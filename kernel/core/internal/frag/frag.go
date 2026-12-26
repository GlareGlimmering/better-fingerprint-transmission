package frag

import (
	"bytes"
	"github.com/apernet/hysteria/core/v2/internal/protocol"
	"time"
)

func FragUDPMessage(m *protocol.UDPMessage, maxSize int) []protocol.UDPMessage {
	if m.Size() <= maxSize {
		return []protocol.UDPMessage{*m}
	}
	fullPayload := m.Data
	maxPayloadSize := maxSize - m.HeaderSize()
	if maxPayloadSize <= 0 {
		return nil
	}
	// UDPMessage.FragCount is a uint8 on the wire, so a message cannot be
	// split into more than 255 fragments. Compute the count with an int first
	// to avoid uint8 overflow producing a short (or empty) slice.
	fragCount := (len(fullPayload) + maxPayloadSize - 1) / maxPayloadSize // round up
	if fragCount > 255 {
		return nil
	}
	off := 0
	fragID := uint8(0)
	frags := make([]protocol.UDPMessage, fragCount)
	for off < len(fullPayload) {
		payloadSize := len(fullPayload) - off
		if payloadSize > maxPayloadSize {
			payloadSize = maxPayloadSize
		}
		frag := *m
		frag.FragID = fragID
		frag.FragCount = uint8(fragCount)
		frag.Data = fullPayload[off : off+payloadSize]
		frags[fragID] = frag
		off += payloadSize
		fragID++
	}
	return frags
}

// Defragger has a single owner per UDP session. Hold a small reorder
// window, with a fixed lifetime from the first fragment (duplicates do
// not extend it). Keep only compact copies, never the QUIC receive buffers.
const (
	maxGroups   = 16
	maxBuffered = 64 << 10
	groupTTL    = 2 * time.Second
)

type group struct {
	session     uint32
	addr        string
	parts       [][]byte
	count, size int
	start       time.Time
}

type Defragger struct {
	groups                        map[uint16]*group
	buffered                      int
	recent                        *[64]retired
	Expired, Conflicts, Evictions uint64
}

type retired struct {
	id    uint16
	until time.Duration
}

func (d *Defragger) retire(id uint16, now time.Time) {
	d.buffered -= d.groups[id].size
	delete(d.groups, id)
	d.recent[id%64] = retired{id, now.Sub(epoch) + groupTTL}
}

func (d *Defragger) Feed(m *protocol.UDPMessage) *protocol.UDPMessage {
	if m.FragCount <= 1 {
		return m
	}
	return d.feed(m, time.Now())
}

func (d *Defragger) feed(m *protocol.UDPMessage, now time.Time) *protocol.UDPMessage {
	if m.FragID >= m.FragCount || len(m.Data) == 0 {
		return nil
	}
	if d.groups == nil {
		d.groups = make(map[uint16]*group)
		d.recent = new([64]retired)
	}
	id := m.PacketID
	var oldest *group
	var oldestID uint16
	for key, g := range d.groups {
		if now.Sub(g.start) >= groupTTL {
			d.retire(key, g.start.Add(groupTTL))
			d.Expired++
		} else if oldest == nil || g.start.Before(oldest.start) {
			oldest, oldestID = g, key
		}
	}
	if seen := d.recent[id%64]; seen.id == id && now.Sub(epoch) < seen.until {
		return nil
	}
	g := d.groups[id]
	if g == nil {
		if len(d.groups) >= maxGroups {
			d.retire(oldestID, now)
			d.Evictions++
		}
		g = &group{session: m.SessionID, addr: m.Addr, parts: make([][]byte, m.FragCount), start: now}
		d.groups[id] = g
	}
	if g.session != m.SessionID || g.addr != m.Addr || len(g.parts) != int(m.FragCount) {
		d.retire(id, now)
		d.Conflicts++
		return nil
	}
	if part := g.parts[m.FragID]; part != nil {
		if !bytes.Equal(part, m.Data) {
			d.retire(id, now)
			d.Conflicts++
		}
		return nil
	}
	if d.buffered+len(m.Data) > maxBuffered || g.size+len(m.Data) > 65507 {
		d.retire(id, now)
		d.Evictions++
		return nil
	}
	g.parts[m.FragID] = bytes.Clone(m.Data)
	g.count++
	g.size += len(m.Data)
	d.buffered += len(m.Data)
	if g.count != len(g.parts) {
		return nil
	}
	result := *m
	result.Data = bytes.Join(g.parts, nil)
	result.FragID, result.FragCount = 0, 1
	d.retire(id, now)
	return &result
}
