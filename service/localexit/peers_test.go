package localexit

import (
	"crypto/ecdh"
	"crypto/rand"
	"encoding/base64"
	"net/netip"
	"slices"
	"testing"
)

func fixtureKey(t *testing.T) string {
	t.Helper()
	key, err := ecdh.X25519().GenerateKey(rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	return base64.StdEncoding.EncodeToString(key.PublicKey().Bytes())
}

func TestEditPeerAllocatesAndPreservesIdentity(t *testing.T) {
	pool := netip.MustParsePrefix("10.77.0.1/24")
	draft := PeerDraft{PublicKey: fixtureKey(t), Sources: []string{"192.168.10.140"}}
	exitKey := fixtureKey(t)
	peers, peer, err := EditPeer(nil, "", draft, pool, exitKey)
	if err != nil {
		t.Fatal(err)
	}
	if peer.Name != "Peer "+peer.TunnelIPv4 || !privateTunnelRange.Contains(netipAddr(peer.TunnelIPv4)) || pool.Contains(netipAddr(peer.TunnelIPv4)) ||
		peer.Disabled || !slices.Equal(peer.Sources, []string{"192.168.10.140/32"}) {
		t.Fatalf("invalid default Peer: %+v", peer)
	}
	peers[0].Disabled = true
	replacement := PeerDraft{Name: "Edited", PublicKey: fixtureKey(t), Sources: draft.Sources}
	updated, edited, err := EditPeer(peers, peer.ID, replacement, pool, exitKey)
	if err != nil || edited.ID != peer.ID || edited.TunnelIPv4 != peer.TunnelIPv4 || !edited.Disabled {
		t.Fatalf("editing changed identity, tunnel allocation or enabled state: %+v, %v", edited, err)
	}
	_, added, err := EditPeer(updated, "", PeerDraft{PublicKey: draft.PublicKey}, pool, exitKey)
	if err != nil || added.ID == peer.ID {
		t.Fatalf("re-registering a previously rotated key reused the Peer identity: %+v, %v", added, err)
	}
	if peers[0].Name != peer.Name || draft.Sources[0] != "192.168.10.140" {
		t.Fatal("edit mutated previous state or draft")
	}
}

func TestEditPeerRejectsDuplicateKeysAndSourceAddresses(t *testing.T) {
	pool := netip.MustParsePrefix("10.77.0.1/24")
	exitKey, peerKey, another := fixtureKey(t), fixtureKey(t), fixtureKey(t)
	peers, _, err := EditPeer(nil, "", PeerDraft{PublicKey: peerKey, Sources: []string{"192.168.10.140"}}, pool, exitKey)
	if err != nil {
		t.Fatal(err)
	}
	peers[0].Disabled = true // Disabled peers retain their reservations.
	for _, bad := range []PeerDraft{
		{PublicKey: peerKey},
		{PublicKey: exitKey},
		{PublicKey: "AAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAA="},
		{PublicKey: another, Sources: []string{"192.168.10.140/32"}},
		{PublicKey: another, Sources: []string{"192.168.10.141", "192.168.10.141/32"}},
		{PublicKey: another, Sources: []string{"10.77.0.200/32"}},
		{PublicKey: another, Sources: []string{"192.168.10.0/24"}},
		{PublicKey: another, Sources: make([]string, MaxSources+1)},
	} {
		if _, _, err := EditPeer(peers, "", bad, pool, exitKey); err == nil {
			t.Fatalf("accepted invalid candidate: %+v", bad)
		}
	}
}

func TestPeerRoutesPreserveLegacyAndAddRandomHostRoute(t *testing.T) {
	pool := netip.MustParsePrefix("10.77.0.1/24")
	peer := Peer{TunnelIPv4: "10.43.52.17", PeerDraft: PeerDraft{Sources: []string{"192.168.1.5/32"}}}
	if got := peerRoutes(pool, peer); !slices.Equal(got, []string{"10.43.52.17/32", "192.168.1.5/32"}) {
		t.Fatalf("wrong host routes: %v", got)
	}
	peer.TunnelIPv4 = "10.77.0.2"
	if got := peerRoutes(pool, peer); !slices.Equal(got, peer.Sources) {
		t.Fatalf("wrong legacy routes: %v", got)
	}
}
