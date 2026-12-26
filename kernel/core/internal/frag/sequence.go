package frag

import (
	"errors"
	"time"
)

// sing-quic v0.5.3 retains incomplete groups for ten seconds after a
// fragment arrives. Allow another two seconds for transport delay.
const ReuseDelay = 12 * time.Second

var ErrIDBusy = errors.New("UDP fragment ID reuse window exhausted")

// Sequence belongs to one sender and one wire session. The caller serializes
// access. Track the last use of each 1024-ID block to avoid 65535 timestamps.
// The zero value is ready to use. Zero is reserved for unfragmented sends.
type Sequence struct {
	last  uint16
	until [64]time.Duration
}

var epoch = time.Now()

func (s *Sequence) Next() (uint16, error) { return s.next(time.Since(epoch)) }

func (s *Sequence) next(now time.Duration) (uint16, error) {
	id := s.last + 1
	if id == 0 {
		id = 1
	}
	block := id >> 10
	if (id == 1 || id&1023 == 0) && now < s.until[block] {
		return 0, ErrIDBusy
	}
	s.until[block] = now + ReuseDelay
	s.last = id
	return id, nil
}
