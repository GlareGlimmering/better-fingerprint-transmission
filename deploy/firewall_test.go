package deploy

import "testing"

func TestTableOwnership(t *testing.T) {
	const spec = `{"nftables":[{"table":{"family":"inet","name":"hui_porthopping"}},{"chain":{"family":"inet","table":"hui_porthopping","name":"prerouting","type":"nat","hook":"prerouting","prio":-100,"policy":"accept"}}`
	if !OwnsHopTable(spec+"]}") || OwnsHopTable(spec+`,{"rule":{"family":"inet","table":"hui_porthopping","chain":"prerouting","comment":"custom"}}]}`) || OwnsHopTable(`{"nftables":[{"table":{"family":"inet","name":"hui_porthopping"}}]}`) {
		t.Fatal("unsafe table ownership")
	}
}
