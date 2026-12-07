package service

import (
	"encoding/json"
	"path/filepath"
	"strings"
	"testing"

	"h-ui/model/bo"
	"h-ui/model/entity"
	"h-ui/service/localexit"
)

func TestMappedRelayProfileExportsOnlyLogicalTarget(t *testing.T) {
	name, kind, credential, listen := "LOCAL", "udpRelay", "fixture-key", ":443"
	relay := &bo.ServerConfigOutboundUDPRelay{
		Addr: "127.0.0.1:51821", ClientAddr: "198.18.0.1:9000",
	}
	entry := bo.ServerConfigOutboundEntry{Name: &name, Type: &kind, UDPRelay: relay}
	config := bo.Hysteria2ServerConfig{Listen: &listen, Outbounds: []bo.ServerConfigOutboundEntry{entry}}
	account := entity.Account{Outbound: &name, ConPass: &credential}
	profile, err := relayClientProfile(config, account, 51871, "relay.example.test")
	if err != nil {
		t.Fatal(err)
	}
	if got := profile.Inbounds[0]; got.OverrideAddress != "198.18.0.1" || got.OverridePort != 9000 {
		t.Fatalf("unexpected logical target: %+v", got)
	}
	data, err := json.Marshal(profile)
	if err != nil || strings.Contains(string(data), "51821") {
		t.Fatalf("profile exposed the Exit endpoint or failed to serialize: %v", err)
	}
	for _, bad := range []bo.ServerConfigOutboundUDPRelay{
		{Addr: "192.0.2.1:51821", ClientAddr: "198.18.0.1:9000"},
		{Addr: "127.0.0.1:51821", ClientAddr: "127.0.0.1:9000"},
		{Addr: "127.0.0.1:51821", ClientAddr: "198.18.0.1:0"},
	} {
		*relay = bad
		if err := validateOutboundEntry(entry); err == nil {
			t.Errorf("accepted invalid mapping: %+v", bad)
		}
	}
}

func TestMappedRelayIsPreservedInRuntimeAndProtectedFromRemoteEditor(t *testing.T) {
	input := []byte("listen: :443\noutbounds:\n  - name: LOCAL\n    type: udpRelay\n    udpRelay: {addr: '127.0.0.1:51821', clientAddr: '198.18.0.1:9000'}\nuserOutbounds: {fixture: LOCAL}\n")
	runtime, err := runtimeHysteria2YAML(input)
	if err != nil || !strings.Contains(string(runtime), "clientAddr: 198.18.0.1:9000") {
		t.Fatalf("runtime lost the client endpoint: %s (%v)", runtime, err)
	}
	name, kind := "LOCAL", "udpRelay"
	config := bo.Hysteria2ServerConfig{Outbounds: []bo.ServerConfigOutboundEntry{{
		Name: &name, Type: &kind, UDPRelay: &bo.ServerConfigOutboundUDPRelay{
			Addr: "127.0.0.1:51821", ClientAddr: "198.18.0.1:9000",
		},
	}}}
	for _, change := range []*FixedUDPRelay{nil, {Name: name, Addr: "192.0.2.1:51821"}} {
		if err := changeFixedUDPRelay(&config, name, change, nil); err == nil {
			t.Fatal("remote relay editor accepted a change to a mapped local Exit")
		}
	}
}

func TestLocalProfileMetadataUsesOnlyTheBoundPeer(t *testing.T) {
	id, kind := "local-two", "udpRelay"
	config := bo.Hysteria2ServerConfig{Outbounds: []bo.ServerConfigOutboundEntry{{
		Name: &id, Type: &kind, UDPRelay: &bo.ServerConfigOutboundUDPRelay{
			Addr: localExitAddress, ClientAddr: localExitTarget,
		},
	}}}
	path := filepath.Join(t.TempDir(), "peers.json")
	if err := localexit.SavePeers(path, []localexit.Peer{
		{ID: "local-one", TunnelIPv4: "10.77.0.2"},
		{ID: id, TunnelIPv4: "10.77.0.3"},
	}); err != nil {
		t.Fatal(err)
	}
	var profile RelayClientProfile
	if err := profile.includeAssignedPeer(config, id, path); err != nil {
		t.Fatal(err)
	}
	body, err := json.Marshal(profile)
	if err != nil || !strings.Contains(string(body), `"bftPeer":{"tunnelIPv4":"10.77.0.3"}`) {
		t.Fatalf("unexpected profile metadata: %s (%v)", body, err)
	}
	if err := new(RelayClientProfile).includeAssignedPeer(config, id, path+".missing"); err == nil {
		t.Fatal("mapped profile silently omitted an unassigned address")
	}
}
