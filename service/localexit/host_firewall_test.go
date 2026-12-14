package localexit

import "testing"

func TestHostDeviceMembership(t *testing.T) {
	peers := []Peer{{}, {slot: 1}, {slot: 2, Disabled: true}, {slot: 3}}
	if got := deviceNames(peers); got != `{ "bft-relay-exit", "bft-ex-1", "bft-ex-3" }` {
		t.Fatal(got)
	}
	if got := deviceNames(peers[2:]); got != `{ "bft-relay-exit", "bft-ex-3" }` {
		t.Fatal(got)
	}
}
