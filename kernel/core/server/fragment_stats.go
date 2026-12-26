package server

import "sync/atomic"

// Process-wide counts at the HY2 boundary, independent of account billing.
type fragmentCounters struct {
	received, parts, assembled, expired, conflicts, evictions atomic.Uint64
	original, split, sent, failed, busy, largest, sendMicros  atomic.Uint64
}

var udpFragments fragmentCounters

func UDPFragmentStats() map[string]map[string]uint64 {
	c := &udpFragments
	return map[string]map[string]uint64{
		"uplink":   {"received": c.received.Load(), "fragments": c.parts.Load(), "reassembled": c.assembled.Load(), "expired": c.expired.Load(), "conflicts": c.conflicts.Load(), "evicted": c.evictions.Load()},
		"downlink": {"original": c.original.Load(), "fragmented": c.split.Load(), "fragmentsSent": c.sent.Load(), "sendFailures": c.failed.Load(), "idExhausted": c.busy.Load(), "maxFragmentPayload": c.largest.Load(), "sendMicros": c.sendMicros.Load()},
	}
}

func recordFragment(size uint64) {
	udpFragments.sent.Add(1)
	for old := udpFragments.largest.Load(); old < size; old = udpFragments.largest.Load() {
		if udpFragments.largest.CompareAndSwap(old, size) {
			break
		}
	}
}
