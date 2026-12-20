package service

import (
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"gopkg.in/yaml.v3"
	"h-ui/dao"
	"h-ui/model/bo"
	"h-ui/model/constant"
	"h-ui/model/entity"
	"h-ui/util"
)

func TestUDPRelayRuntimeRequiresBinding(t *testing.T) {
	stored := []byte("outbounds:\n  - name: DIRECT\n    type: direct\n    direct: {}\n  - name: WG\n    type: udpRelay\n    udpRelay: {addr: '192.0.2.10:51820'}\n")
	idle, err := runtimeHysteria2YAML(stored)
	if err != nil || strings.Contains(string(idle), "udpRelay") {
		t.Fatalf("unbound relay entered runtime configuration: %s %v", idle, err)
	}
	bound := append(append([]byte{}, stored...), []byte("userOutbounds: {ordinary: DIRECT, relay: WG}\n")...)
	data, err := runtimeHysteria2YAML(bound)
	var config bo.Hysteria2ServerConfig
	if err != nil || yaml.Unmarshal(data, &config) != nil || len(config.Outbounds) != 2 ||
		config.Outbounds[1].UDPRelay == nil || config.Outbounds[1].UDPRelay.Addr != "192.0.2.10:51820" ||
		config.UserOutbounds["ordinary"] != "DIRECT" || config.UserOutbounds["relay"] != "WG" {
		t.Fatalf("configured relay or existing routing lost: %s %v", data, err)
	}
	if err := preserveUDPRelayTypes(stored, []byte("outbounds: [{name: wg, type: direct, direct: {}}]")); err == nil {
		t.Fatal("relay changed to unrestricted outbound")
	}
	for _, invalid := range []string{"example.org:51820", "[::1]:51820", "192.0.2.10:0", "255.255.255.255:42"} {
		config.Outbounds[1].UDPRelay.Addr = invalid
		if err := ValidateHysteria2OutboundConfig(config); err == nil {
			t.Errorf("accepted %q", invalid)
		}
	}
}

func TestUDPRelayKernelCapability(t *testing.T) {
	if runtime.GOOS != "linux" {
		t.Skip("shell fixture requires Linux")
	}
	path := filepath.Join(t.TempDir(), "hy2")
	for _, data := range []struct {
		json      string
		supported bool
	}{
		{`{"udpRelay":1}`, true}, {`{"udpRelay":2}`, false}, {`{}`, false}, {"invalid", false},
	} {
		if err := os.WriteFile(path, []byte("#!/bin/sh\nprintf '%s' '"+data.json+"'\n"), 0700); err != nil {
			t.Fatal(err)
		}
		if kernelSupportsUDPRelay(path) != data.supported {
			t.Fatalf("unexpected capability for %s", data.json)
		}
	}
}

func TestChangeFixedUDPRelayPreservesExistingConfiguration(t *testing.T) {
	var config bo.Hysteria2ServerConfig
	if err := yaml.Unmarshal([]byte("listen: ':443'\noutbounds: [{name: DIRECT, type: direct, direct: {}}]\nuserOutbounds: {ordinary: DIRECT}"), &config); err != nil {
		t.Fatal(err)
	}
	if err := changeFixedUDPRelay(&config, "", &FixedUDPRelay{Name: " WG ", Addr: " 192.0.2.10:51820 "}, nil); err != nil {
		t.Fatal(err)
	}
	relay := config.Outbounds[1]
	if len(config.Outbounds) != 2 || *config.Outbounds[0].Name != "DIRECT" ||
		!isUDPRelay(relay) || *relay.Name != "WG" || relay.UDPRelay.Addr != "192.0.2.10:51820" ||
		*config.Listen != ":443" || config.UserOutbounds["ordinary"] != "DIRECT" {
		t.Fatalf("unexpected relay merge: %#v", config)
	}
	for _, invalid := range []FixedUDPRelay{
		{Name: "wg", Addr: "192.0.2.20:51820"},
		{Name: "another", Addr: "bad_label.org:51820"},
		{Name: " ", Addr: "192.0.2.20:51820"},
	} {
		if err := changeFixedUDPRelay(&config, "", &invalid, nil); err == nil || len(config.Outbounds) != 2 {
			t.Fatalf("invalid relay altered config: %#v, %v", invalid, err)
		}
	}
}

func TestFixedUDPRelayEditAndDeleteRespectBindings(t *testing.T) {
	var config bo.Hysteria2ServerConfig
	if err := yaml.Unmarshal([]byte("outbounds: [{name: DIRECT, type: direct, direct: {}}, {name: WG, type: udpRelay, udpRelay: {addr: '192.0.2.10:51820'}}]"), &config); err != nil {
		t.Fatal(err)
	}
	bound := "wg"
	accounts := []entity.Account{{Outbound: &bound}}
	updated := FixedUDPRelay{Name: "WG", Addr: "192.0.2.20:51820"}
	if err := changeFixedUDPRelay(&config, "WG", &updated, accounts); err != nil || config.Outbounds[1].UDPRelay.Addr != updated.Addr {
		t.Fatalf("bound relay endpoint edit failed: %v", err)
	}
	renamed := FixedUDPRelay{Name: "WG_NEW", Addr: updated.Addr}
	if err := changeFixedUDPRelay(&config, "WG", nil, accounts); err == nil {
		t.Fatal("allowed deleting a bound relay")
	}
	if err := changeFixedUDPRelay(&config, "DIRECT", nil, nil); err == nil {
		t.Fatal("deleted a non-relay outbound")
	}
	duplicate := FixedUDPRelay{Name: "direct", Addr: updated.Addr}
	if err := changeFixedUDPRelay(&config, "WG", &duplicate, nil); err == nil || *config.Outbounds[1].Name != "WG" {
		t.Fatalf("duplicate rename changed the relay: %v", err)
	}
	if err := changeFixedUDPRelay(&config, "WG", &renamed, nil); err != nil {
		t.Fatal(err)
	}
	if err := changeFixedUDPRelay(&config, "WG_NEW", nil, nil); err != nil {
		t.Fatal(err)
	}
	if len(config.Outbounds) != 1 || *config.Outbounds[0].Name != "DIRECT" {
		t.Fatalf("unexpected surviving outbounds: %#v", config.Outbounds)
	}
}

func TestChangeFixedUDPRelayOnFreshInstall(t *testing.T) {
	if runtime.GOOS != "linux" {
		t.Skip("shell fixture requires Linux")
	}
	dir := t.TempDir()
	cwd, err := os.Getwd()
	if err != nil {
		t.Fatal(err)
	}
	if err := os.Chdir(dir); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := os.Chdir(cwd); err != nil {
			t.Error(err)
		}
	})
	t.Setenv("HUI_DATA", dir)
	if err := dao.InitSqliteSchema(); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = dao.CloseSqliteDB() })
	kernel := util.GetHysteria2BinPath()
	if err := os.MkdirAll(filepath.Dir(kernel), 0755); err != nil {
		t.Fatal(err)
	}
	kernelScript := "#!/bin/sh\nif [ \"$2\" = --json ]; then\nprintf '%s' '{\"udpRelay\":1}'\nelse\nprintf 'Version: %s\\n' '" + util.ManagedHysteria2Version() + "'\nfi\n"
	if err := os.WriteFile(kernel, []byte(kernelScript), 0700); err != nil {
		t.Fatal(err)
	}

	relay := &FixedUDPRelay{Name: "WG", Addr: "192.0.2.10:51820"}
	if ChangeFixedUDPRelay("", relay) == nil {
		t.Fatal("legacy core accepted mapped fixed endpoint")
	}
	binary := os.Getenv("BFT_CORE_TEST_BINARY")
	if binary == "" {
		return
	} // release integration supplies the paired executable
	dataCore, err := os.ReadFile(binary)
	if err != nil {
		t.Fatal(err)
	}
	if err = os.WriteFile(kernel, dataCore, 0700); err != nil {
		t.Fatal(err)
	}
	if err := ChangeFixedUDPRelay("", relay); err != nil {
		t.Fatalf("save relay before configuring transport: %v", err)
	}
	inventory, err := ListFixedUDPRelays()
	if err != nil || !inventory.Supported || len(inventory.Relays) != 1 || inventory.Relays[0].Addr != relay.Addr || inventory.Relays[0].Name != relay.Name || inventory.Relays[0].ClientAddr == "" {
		t.Fatalf("unexpected persisted relay inventory: %+v, %v", inventory, err)
	}
	if _, err := os.Stat(constant.Hysteria2ConfigPath); !os.IsNotExist(err) {
		t.Fatalf("saving the relay should not create a runtime YAML: %v", err)
	}
	relay.ClientAddr = inventory.Relays[0].ClientAddr
	config, err := GetHysteria2Config()
	if err != nil {
		t.Fatal(err)
	}
	if config.Listen != nil || config.TrafficStats != nil || Hysteria2IsRunning() {
		t.Fatal("saving the relay should leave the transport unconfigured and stopped")
	}

	username := "relay-account"
	result, err := SaveAccountWithResult(entity.Account{Username: &username, Outbound: &relay.Name}, nil)
	if err != nil || !result.OutboundChanged || result.Hysteria2Running || result.RuntimeApplied {
		t.Fatalf("save account before configuring transport: %+v, %v", result, err)
	}
	account, err := dao.GetAccount("username = ?", username)
	if err != nil || AccountOutbound(account) != relay.Name {
		t.Fatalf("account binding did not persist: %v", err)
	}
	if _, err := os.Stat(constant.Hysteria2ConfigPath); !os.IsNotExist(err) {
		t.Fatalf("saving the binding should not create a runtime YAML: %v", err)
	}
	config, err = GetHysteria2Config()
	if err != nil {
		t.Fatal(err)
	}
	if config.UserOutbounds[username] != relay.Name || config.TrafficStats != nil {
		t.Fatal("expected the binding in the saved draft without runtime settings")
	}

	startTestHysteria2AuthListener(t)
	listen, stats := ":443", "127.0.0.1:9999"
	config.Listen = &listen
	config.TrafficStats = &bo.ServerConfigTrafficStats{Listen: &stats}
	if err := ApplyHysteria2Config(config); err != nil {
		t.Fatalf("save transport config after creating relay: %v", err)
	}
	inventory, err = ListFixedUDPRelays()
	if err != nil || len(inventory.Relays) != 1 || inventory.Relays[0] != *relay {
		t.Fatalf("initial transport config lost the saved relay: %+v, %v", inventory, err)
	}
	data, err := os.ReadFile(constant.Hysteria2ConfigPath)
	if err != nil {
		t.Fatal(err)
	}
	var applied bo.Hysteria2ServerConfig
	if err := yaml.Unmarshal(data, &applied); err != nil {
		t.Fatal(err)
	}
	if applied.UserOutbounds[username] != relay.Name || !hasUDPRelay(applied) || applied.TrafficStats == nil {
		t.Fatal("initial transport configuration lost the account's fixed relay")
	}
	renamed := &FixedUDPRelay{Name: "NewExit", Addr: "192.0.2.40:40461"}
	if err := ChangeFixedUDPRelay("wg", renamed); err != nil {
		t.Fatal(err)
	}
	check := func() {
		t.Helper()
		account, err := dao.GetAccount("username = ?", username)
		if err != nil || AccountOutbound(account) != renamed.Name {
			t.Fatal("lost renamed binding", err)
		}
		data, err := os.ReadFile(constant.Hysteria2ConfigPath)
		if err != nil || yaml.Unmarshal(data, &applied) != nil || applied.UserOutbounds[username] != renamed.Name {
			t.Fatal("wrong runtime mapping", err)
		}
	}
	check()
	if ChangeFixedUDPRelay(renamed.Name, nil) == nil {
		t.Fatal("deleted renamed relay in use")
	}
	if err = os.WriteFile(kernel, []byte(kernelScript), 0700); err != nil {
		t.Fatal(err)
	}
	if ChangeFixedUDPRelay(renamed.Name, &FixedUDPRelay{Name: "DNS", Addr: "exit.example.test:40461"}) == nil {
		t.Fatal("old kernel accepted DNS")
	}
	check()
}
