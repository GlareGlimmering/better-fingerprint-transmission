package service

import (
	"encoding/json"
	"strings"
	"testing"

	"h-ui/dao"
	"h-ui/model/bo"
	"h-ui/model/constant"
	"h-ui/model/entity"
)

func TestRelayClientProfileUsesSavedAccountBinding(t *testing.T) {
	id, credential := setupSubscriptionTestDatabase(t)
	t.Setenv(nodeAddressEnvironment, "93.184.216.34")
	if err := UpdateSubscriptionTemplate("{USERNAME}", "{SERVER_IP}"); err != nil {
		t.Fatal(err)
	}
	if _, err := BuildRelayClientProfile(id, 51821, ""); err == nil {
		t.Fatal("unbound account was eligible for export")
	}
	config := `listen: :8443
acme:
  domains: [tls.example.test]
obfs:
  type: salamander
  salamander: {password: fixture-obfs}
outbounds:
  - name: LANE_A
    type: udpRelay
    udpRelay: {addr: 192.0.2.10:51820}
  - name: LANE_B
    type: udpRelay
    udpRelay: {addr: 192.0.2.20:51830}
trafficStats:
  listen: 127.0.0.1:9999
  secret: stats-secret
`
	saveConfig := func(yaml string) {
		t.Helper()
		if err := dao.UpdateConfig([]string{constant.Hysteria2Config}, map[string]interface{}{"value": yaml}); err != nil {
			t.Fatal(err)
		}
	}
	saveConfig(config)
	if err := dao.UpdateAccount([]int64{id}, map[string]interface{}{"outbound": "lane_b"}); err != nil {
		t.Fatal(err)
	}

	profile, err := BuildRelayClientProfile(id, 51821, "")
	if err != nil {
		t.Fatal(err)
	}
	input := relayClientInput{
		Type: "direct", Listen: "127.0.0.1", ListenPort: 51821, Network: "udp",
		OverrideAddress: "192.0.2.20", OverridePort: 51830,
	}
	if len(profile.Inbounds) != 1 || profile.Inbounds[0] != input {
		t.Fatalf("exported input does not match the saved relay: %+v", profile.Inbounds)
	}
	if len(profile.Outbounds) != 1 {
		t.Fatal("expected exactly one transport outbound")
	}
	output := profile.Outbounds[0]
	if output.Type != "hysteria2" || output.Network != "udp" || output.Password != credential || output.Server != "93.184.216.34" ||
		output.ServerPort != 8443 || !output.TLS.Enabled || output.TLS.Insecure || output.TLS.ServerName != "tls.example.test" ||
		output.Obfs == nil || output.Obfs.Type != "salamander" || output.Obfs.Password != "fixture-obfs" {
		t.Fatal("transport configuration or TLS settings did not match")
	}
	serialized, err := json.Marshal(profile)
	if err != nil || strings.Contains(string(serialized), "stats-secret") {
		t.Fatal("profile leaked internal settings or failed to serialize")
	}

	saveConfig(strings.Replace(config, "192.0.2.20:51830", "192.0.2.25:51831", 1))
	profile, err = BuildRelayClientProfile(id, 51900, "alternate.example.test")
	if err != nil || profile.Inbounds[0].OverrideAddress != "192.0.2.25" || profile.Inbounds[0].OverridePort != 51831 ||
		profile.Inbounds[0].ListenPort != 51900 || profile.Outbounds[0].TLS.ServerName != "alternate.example.test" {
		t.Fatal("a new export did not reflect the latest endpoint or local parameters")
	}

	for _, setting := range []string{"disableUDP: true\n", "obfs: {type: gecko}\n"} {
		plain := strings.ReplaceAll(config, "obfs:\n  type: salamander\n  salamander: {password: fixture-obfs}\n", "")
		saveConfig(setting + plain)
		if _, err := BuildRelayClientProfile(id, 51821, ""); err == nil {
			t.Fatal("incompatible transport configuration was exported")
		}
	}
	saveConfig(config)
	if err := dao.UpdateAccount([]int64{id}, map[string]interface{}{"deleted": 1}); err != nil {
		t.Fatal(err)
	}
	if _, err := BuildRelayClientProfile(id, 51821, ""); err == nil {
		t.Fatal("disabled account was eligible for export")
	}
}

func TestLegacyRelayAccountInventoryOnlyListsAdapterBindings(t *testing.T) {
	outbounds := bo.XraySettings{Outbounds: []bo.XrayManagedOutbound{
		{Name: "a", Protocol: "vless"}, {Name: "b", Protocol: "http"}, {Name: "c", Protocol: "socks5"},
	}}
	var accounts []entity.Account
	for _, name := range []string{"A", "b", "c", "DIRECT", "RELAY", ""} {
		username, outbound := "user-"+name, name
		accounts = append(accounts, entity.Account{Username: &username, Outbound: &outbound})
	}
	result := legacyRelayAccounts(outbounds, accounts)
	if len(result) != 2 || result[0].Outbound != "A" || result[1].Outbound != "b" {
		t.Fatalf("unexpected adapter account inventory: %+v", result)
	}
}
