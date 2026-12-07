package localexit

import (
	"net/netip"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
)

func TestPeerStoreRoundTripAndRejectsInvalidInventory(t *testing.T) {
	path := filepath.Join(t.TempDir(), "peers.json")
	if peers, err := LoadPeers(path); err != nil || len(peers) != 0 {
		t.Fatalf("missing inventory returned %+v, %v", peers, err)
	}
	want := []Peer{{
		ID: "local-peer", TunnelIPv4: "10.77.0.2", Disabled: true,
		PeerDraft: PeerDraft{Name: "Device", PublicKey: fixtureKey(t), Sources: []string{"192.168.10.140/32"}},
	}}
	if err := SavePeers(path, want); err != nil {
		t.Fatal(err)
	}
	info, err := os.Stat(path)
	if err != nil {
		t.Fatal(err)
	}
	if info.Mode().Perm() != 0600 {
		t.Fatalf("unexpected inventory permissions: %s", info.Mode())
	}
	got, err := LoadPeers(path)
	if err != nil || !reflect.DeepEqual(got, want) {
		t.Fatalf("inventory did not survive reload: %+v, %v", got, err)
	}
	bad := []Peer{{PeerDraft: PeerDraft{Name: strings.Repeat("x", inventoryLimit)}}}
	if err := SavePeers(path, bad); err == nil {
		t.Fatal("saved an oversized inventory")
	}
	got, err = LoadPeers(path)
	if err != nil || !reflect.DeepEqual(got, want) {
		t.Fatalf("failed save changed existing inventory: %+v, %v", got, err)
	}
	if err := os.WriteFile(path, []byte("[] []"), 0600); err != nil {
		t.Fatal(err)
	}
	if _, err := LoadPeers(path); err == nil {
		t.Fatal("loaded corrupt state")
	}
}

func TestTwoPeerAddressesSurviveEditAndReload(t *testing.T) {
	path := filepath.Join(t.TempDir(), "peers.json")
	pool := netip.MustParsePrefix("10.77.0.1/24")
	exitKey := fixtureKey(t)
	first := PeerDraft{PublicKey: fixtureKey(t), Sources: []string{"192.168.10.140"}}
	peers, p1, err := EditPeer(nil, "", first, pool, exitKey)
	if err != nil {
		t.Fatal(err)
	}
	peers, p2, err := EditPeer(peers, "", PeerDraft{PublicKey: fixtureKey(t)}, pool, exitKey)
	if err != nil || p1.TunnelIPv4 == p2.TunnelIPv4 {
		t.Fatalf("expected unique assignments: %s, %s (%v)", p1.TunnelIPv4, p2.TunnelIPv4, err)
	}
	first.Name, first.Sources = "Updated", []string{"192.168.10.141", "192.168.10.142"}
	peers, _, err = EditPeer(peers, p1.ID, first, pool, exitKey)
	if err != nil {
		t.Fatal(err)
	}
	if err := SavePeers(path, peers); err != nil {
		t.Fatal(err)
	}
	saved, err := LoadPeers(path)
	if err != nil || len(saved) != 2 || saved[0].TunnelIPv4 != p1.TunnelIPv4 || saved[1].TunnelIPv4 != p2.TunnelIPv4 ||
		!reflect.DeepEqual(saved[0].Sources, []string{"192.168.10.141/32", "192.168.10.142/32"}) {
		t.Fatalf("reload lost assigned addresses or sources: %+v (%v)", saved, err)
	}
}
