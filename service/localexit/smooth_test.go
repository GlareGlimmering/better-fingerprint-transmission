package localexit

import (
	"net/netip"
	"slices"
	"testing"
)

func TestSmoothDownloadScope(t *testing.T) {
	pool := netip.MustParsePrefix("10.18.4.1/24")
	key := fixtureKey(t)
	src := []string{"192.168.10.235/32", "192.168.10.248/32"}
	draft := PeerDraft{PublicKey: fixtureKey(t), Sources: src, SmoothDownloads: src}
	peers, p, err := EditPeer(nil, "", draft, pool, key)
	if err != nil {
		t.Fatal(err)
	}
	file := t.TempDir() + "/peers.json"
	if err = SavePeers(file, peers); err != nil {
		t.Fatal(err)
	}
	peers, err = LoadPeers(file)
	if err != nil || !slices.Equal(peers[0].SmoothDownloads, src) {
		t.Fatal("selection not restored", err)
	}
	for _, bad := range [][]string{{src[0], src[0]}, {"192.168.10.10/32"}, {"0.0.0.0/0"}} {
		draft.SmoothDownloads = bad
		if _, _, err = EditPeer(peers, p.ID, draft, pool, key); err == nil {
			t.Fatal("invalid selection accepted")
		}
	}
	draft.SmoothDownloads = nil
	_, updated, err := EditPeer(peers, p.ID, draft, pool, key)
	if err != nil || len(updated.SmoothDownloads) != 0 || updated.TunnelIPv4 != p.TunnelIPv4 || updated.PublicKey != p.PublicKey {
		t.Fatal("disable changed identity", err)
	}
}
