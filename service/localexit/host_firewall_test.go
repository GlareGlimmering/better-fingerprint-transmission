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

func TestDetectEmptyForward(t *testing.T) {
	const drop = `{"nftables":[{"chain":{"family":"inet","table":"filter","name":"forward","hook":"forward","policy":"drop"}}`
	active, del, err := inspectForward([]byte(drop + `]}`))
	if !active || del != "" || err != nil {
		t.Fatal(active, del, err)
	}
	const rule = `,{"rule":{"family":"inet","table":"filter","chain":"forward","handle":123,"comment":"`
	active, del, err = inspectForward([]byte(drop + rule + ruleOwner + `"}}]}`))
	if !active || del != "delete rule inet filter forward handle 123\n" || err != nil {
		t.Fatal(active, del, err)
	}
	if _, _, err = inspectForward([]byte(drop + rule + `admin"}}]}`)); err == nil {
		t.Fatal("custom policy must require opt-in")
	}
}
