package localexit

import (
	"encoding/json"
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

func TestIndependentExitKeys(t *testing.T) {
	path := filepath.Join(t.TempDir(), "peers.json")
	master, err := GeneratePrivateKey()
	if err != nil {
		t.Fatal(err)
	}
	legacy := Peer{ID: "old", TunnelIPv4: "10.77.0.2", PeerDraft: PeerDraft{PublicKey: fixtureKey(t)}}
	old, err := legacy.Setup(master)
	public, _ := PublicKey(master)
	if err != nil || old != public+":10.77.0.2" {
		t.Fatal("legacy setup changed")
	}
	pool := netip.MustParsePrefix("10.77.0.1/24")
	peers := []Peer{legacy}
	for i := 0; i < 2; i++ {
		peers, _, err = EditPeer(peers, "", PeerDraft{PublicKey: fixtureKey(t)}, pool, public)
		if err != nil {
			t.Fatal(err)
		}
	}
	a, b := peers[1], peers[2]
	first, _ := a.Setup(master)
	second, _ := b.Setup(master)
	if a.Endpoint() == b.Endpoint() || a.Endpoint() == legacy.Endpoint() || strings.Split(first, ":")[0] == strings.Split(second, ":")[0] || !strings.HasSuffix(first, ":"+a.TunnelIPv4) {
		t.Fatal("shared identity or bad format")
	}
	if err := SavePeers(path, peers); err != nil {
		t.Fatal(err)
	}
	loaded, err := LoadPeers(path)
	if err != nil || !reflect.DeepEqual(peers, loaded) {
		t.Fatal("lost identity on reload")
	}
	data, _ := json.Marshal(loaded)
	if strings.Contains(string(data), a.secret) || strings.Contains(string(data), "exitPrivateKey") {
		t.Fatal("private key exposed")
	}
	if err := loaded[1].NewIdentity(loaded); err != nil {
		t.Fatal(err)
	}
	after, _ := loaded[1].Setup(master)
	still, _ := loaded[2].Setup(master)
	if first == after || second != still || loaded[1].Endpoint() != a.Endpoint() || loaded[1].TunnelIPv4 != a.TunnelIPv4 {
		t.Fatal("rotation isolation failed")
	}
}
