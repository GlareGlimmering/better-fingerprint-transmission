package service

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"gopkg.in/yaml.v3"
	"h-ui/model/bo"
	"h-ui/model/entity"
)

func TestDNSRelayAllocationEditingAndExport(t *testing.T) {
	var cfg bo.Hysteria2ServerConfig
	listen := ":443"
	cfg.Listen = &listen
	change := func(previous, name, addr string) {
		t.Helper()
		if err := changeFixedUDPRelay(&cfg, previous, &FixedUDPRelay{Name: name, Addr: addr, ClientAddr: localExitTarget}, nil); err != nil {
			t.Fatal(err)
		}
	}
	change("", "fixed", "198.18.0.2:1234")
	change("", "nat", "192.0.2.15:1122")
	target := cfg.Outbounds[1].UDPRelay.ClientAddr
	change("nat", "nat", "192.0.2.33:53000")
	if target == "" || target == localExitTarget || cfg.Outbounds[1].UDPRelay.ClientAddr != target {
		t.Fatal("unstable fixed relay")
	}
	change("nat", "nat", "Exit.Example.com.:51824")
	change("", "next", "second.example.com:65535")
	other := cfg.Outbounds[2].UDPRelay.ClientAddr
	if cfg.Outbounds[1].UDPRelay.ClientAddr != target || other == target || other == "" {
		t.Fatal("target collision or client override")
	}
	change("nat", "nat", "alt.example.com:1")
	cfg.UserOutbounds = map[string]string{"tester": "nat"}
	stored, err := yaml.Marshal(cfg)
	if err != nil {
		t.Fatal(err)
	}
	runtime, err := runtimeHysteria2YAML(stored)
	if err != nil || strings.Contains(string(runtime), "addr:") || strings.Contains(string(runtime), "second.example") {
		t.Fatalf("invalid runtime mapping: %s, %v", runtime, err)
	}
	var loaded bo.Hysteria2ServerConfig
	if err := yaml.Unmarshal(runtime, &loaded); err != nil {
		t.Fatal(err)
	}
	r := loaded.Outbounds[0].UDPRelay
	if r.Host != "alt.example.com" || r.Port != 1 || r.ClientAddr != target || r.Addr != "" {
		t.Fatalf("lost mapping: %+v", r)
	}
	binding, pass := "nat", "fixture"
	account := entity.Account{Outbound: &binding, ConPass: &pass}
	profile, err := relayClientProfile(loaded, account, 51871, "relay.example.test")
	if err != nil {
		t.Fatal(err)
	}
	data, _ := json.Marshal(profile)
	if strings.Contains(string(data), r.Host) || profile.Inbounds[0].OverrideAddress != strings.Split(target, ":")[0] || profile.Inbounds[0].OverridePort != 9000 {
		t.Fatal("wrong Local target")
	}
	if changeFixedUDPRelay(&cfg, "nat", nil, []entity.Account{account}) == nil {
		t.Fatal("deleted assigned relay")
	}
	if err := changeFixedUDPRelay(&cfg, "nat", nil, nil); err != nil {
		t.Fatal(err)
	}
	if cfg.Outbounds[0].UDPRelay.Addr != "198.18.0.2:1234" || cfg.Outbounds[1].UDPRelay.ClientAddr != other {
		t.Fatal("unrelated relay changed")
	}
}

func TestDNSRelayValidationAndKernelGate(t *testing.T) {
	var cfg bo.Hysteria2ServerConfig
	for _, addr := range []string{"foo:23", "foo.123:23", "a..b:1", "foo.test:65536", "foo.test:0", "[foo.test]:80", "bad_.name:53", "[::1]:123"} {
		if changeFixedUDPRelay(&cfg, "", &FixedUDPRelay{Name: "DNS", Addr: addr}, nil) == nil {
			t.Fatalf("accepted %s", addr)
		}
	}
	if err := changeFixedUDPRelay(&cfg, "", &FixedUDPRelay{Name: "DNS", Addr: "exit.example.com:51824"}, nil); err != nil {
		t.Fatal(err)
	}
	r := cfg.Outbounds[0].UDPRelay
	good := *r
	for _, target := range []string{"", localExitTarget, "198.18.0.1:1000", "127.0.0.1:22", "198.18.0.3:0"} {
		r.ClientAddr = target
		if ValidateHysteria2OutboundConfig(cfg) == nil {
			t.Fatal("accepted invalid logical target")
		}
	}
	*r = good
	r.Addr = "127.0.0.1:3000"
	if ValidateHysteria2OutboundConfig(cfg) == nil {
		t.Fatal("accepted both modes")
	}
	*r = good
	if changeFixedUDPRelay(&cfg, "", &FixedUDPRelay{Name: "collision", Addr: good.ClientAddr}, nil) == nil {
		t.Fatal("overlapping fixed target")
	}
	path := filepath.Join(t.TempDir(), "core")
	if err := os.WriteFile(path, []byte("#!/bin/sh\necho '{\"udpRelay\":1,\"udpRelayClientAddr\":1}'\n"), 0700); err != nil {
		t.Fatal(err)
	}
	if err := validateUDPRelayKernel(cfg, path); err == nil || !strings.Contains(err.Error(), "udpRelayDNS") {
		t.Fatalf("old core not blocked: %v", err)
	}
	if binary := os.Getenv("BFT_CORE_TEST_BINARY"); binary != "" {
		if err := validateUDPRelayKernel(cfg, binary); err != nil {
			t.Fatal(err)
		}
	}
}

func TestLegacyFixedTargetContinuity(t *testing.T) {
	name, kind := "old", "udpRelay"
	cfg := bo.Hysteria2ServerConfig{Outbounds: []bo.ServerConfigOutboundEntry{{Name: &name, Type: &kind, UDPRelay: &bo.ServerConfigOutboundUDPRelay{Addr: "192.0.2.2:1234"}}}}
	if err := changeFixedUDPRelay(&cfg, name, &FixedUDPRelay{Name: "keep", Addr: "192.0.2.2:1234"}, nil); err != nil || cfg.Outbounds[0].UDPRelay.ClientAddr != "" {
		t.Fatal("legacy target changed", err)
	}
	if err := changeFixedUDPRelay(&cfg, "keep", &FixedUDPRelay{Name: "keep", Addr: "192.0.2.3:1235"}, nil); err != nil || cfg.Outbounds[0].UDPRelay.ClientAddr == "" {
		t.Fatal("new target missing", err)
	}
}
