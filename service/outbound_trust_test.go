package service

import (
	"bytes"
	"crypto/x509"
	"encoding/json"
	"encoding/pem"
	"os"
	"os/exec"
	"path/filepath"
	"testing"
	"time"

	"h-ui/model/bo"
	"h-ui/model/constant"
)

func TestOutboundTrustAcceptsCertificatesOnly(t *testing.T) {
	leaf := makeTestCertificate(t, false)
	ca := makeTestCertificate(t, true)
	for _, input := range [][]byte{leaf, ca, append(append([]byte(nil), leaf...), ca...)} {
		data, status, err := parseOutboundTrust(input)
		if err != nil || !status.Valid || status.Fingerprint == "" || !bytes.Equal(data, input) {
			t.Fatalf("valid PEM certificate rejected: %v", err)
		}
	}
	block, _ := pem.Decode(leaf)
	cert, _ := x509.ParseCertificate(block.Bytes)
	pool := x509.NewCertPool()
	pool.AppendCertsFromPEM(leaf)
	if _, err := cert.Verify(x509.VerifyOptions{Roots: pool}); err != nil {
		t.Fatalf("self-signed leaf cannot be trusted explicitly: %v", err)
	}
	if _, err := cert.Verify(x509.VerifyOptions{Roots: pool, DNSName: "wrong.test"}); err == nil {
		t.Fatal("explicit trust must not skip the server name check")
	}
	key := []byte("-----BEGIN PRIVATE KEY-----\nYQ==\n-----END PRIVATE KEY-----\n")
	for _, input := range [][]byte{nil, []byte("not PEM"), key, append(append([]byte(nil), ca...), key...)} {
		if _, _, err := parseOutboundTrust(input); err == nil {
			t.Fatal("accepted a non-certificate or private key")
		}
	}
}

func TestSharedAndCustomOutboundTrustAndLegacyMigration(t *testing.T) {
	setupSubscriptionTestDatabase(t)
	oldPaths := managedXrayPaths
	managedXrayPaths = testXrayPaths(t.TempDir())
	t.Cleanup(func() { managedXrayPaths = oldPaths })

	shared := makeTestCertificate(t, false)
	source := filepath.Join(t.TempDir(), "fullchain.pem")
	if err := os.WriteFile(source, shared, 0600); err != nil {
		t.Fatal(err)
	}
	link := filepath.Join(t.TempDir(), "renewal-link.pem")
	if err := os.Symlink(source, link); err != nil {
		t.Fatal(err)
	}
	if _, err := ImportXrayCA(link); err != nil {
		t.Fatal(err)
	}
	if err := os.Remove(source); err != nil {
		t.Fatal(err)
	}
	if got, err := hy2OutboundTrust(bo.XrayManagedOutbound{Protocol: "hy2", CAMode: "shared"}); err != nil || !bytes.Equal(got, shared) {
		t.Fatalf("shared import did not save an independent copy: %v", err)
	}

	settings := normalizeXraySettings(validXraySettings())
	vless := settings.Outbounds[0]
	if vless.CAMode != "shared" {
		t.Fatal("legacy VLESS CA did not map to shared")
	}
	legacy := hy2TestNode(t)
	custom := []byte(legacy.HY2CA)
	settings.Outbounds = append(settings.Outbounds, legacy)
	if err := SaveXrayDraft(settings); err != nil {
		t.Fatal(err)
	}
	settings, err := loadXraySettings(constant.XrayDraftConfig)
	if err != nil || settings.Outbounds[1].CAMode != "custom" || settings.Outbounds[1].CAPEM != string(custom) {
		t.Fatalf("legacy HY2 CA was not retained: %v", err)
	}
	settings.Outbounds[1].CAPEM = ""
	if err := SaveXrayDraft(settings); err != nil {
		t.Fatalf("unrelated edit could not retain the existing CA: %v", err)
	}
	settings, _ = loadXraySettings(constant.XrayDraftConfig)
	if got, err := hy2OutboundTrust(settings.Outbounds[1]); err != nil || !bytes.Equal(got, custom) {
		t.Fatalf("HY2 custom CA was not used: %v", err)
	}
	vless.ID, vless.Name, vless.OutboundTag, vless.SOCKSPort = "per-node", "Custom VLESS", "custom-vless", 11808
	vless.CAMode, vless.CAPEM = "custom", string(custom)
	settings.Outbounds = append(settings.Outbounds, vless)
	if err := SaveXrayDraft(settings); err != nil {
		t.Fatal(err)
	}
	masked, _ := json.Marshal(maskedXraySettings(settings))
	if bytes.Contains(masked, []byte("BEGIN CERTIFICATE")) || bytes.Contains(masked, []byte(legacy.Password)) {
		t.Fatal("certificate data or credentials leaked through settings")
	}
	data, err := GenerateXrayConfig(settings)
	var config bo.XrayConfig
	if err != nil || json.Unmarshal(data, &config) != nil || len(config.Outbounds) != 3 {
		t.Fatalf("invalid Xray config: %v", err)
	}
	for _, out := range config.Outbounds[1:] {
		if tls := out.StreamSettings.TLSSettings; !tls.DisableSystemRoot || tls.AllowInsecure || tls.ServerName == "" {
			t.Fatal("outbound TLS policy changed")
		}
	}
	if config.Outbounds[1].StreamSettings.TLSSettings.Certificates[0].CertificateFile != managedXrayPaths.ca ||
		len(config.Outbounds[2].StreamSettings.TLSSettings.Certificates[0].Certificate) == 0 {
		t.Fatal("Xray did not configure independent shared and custom trust")
	}
	if binary := os.Getenv("BFT_XRAY_TEST_BINARY"); binary != "" {
		path := filepath.Join(t.TempDir(), "xray.json")
		if err := os.WriteFile(path, data, 0600); err != nil {
			t.Fatal(err)
		}
		if out, err := exec.Command(binary, "run", "-test", "-c", path).CombinedOutput(); err != nil {
			t.Fatalf("pinned Xray rejected the generated certificate configuration: %s", out)
		}
	}
}

func TestLegacySystemTrustIsPreservedOnlyForExistingNodes(t *testing.T) {
	setupSubscriptionTestDatabase(t)
	settings := normalizeXraySettings(bo.XraySettings{
		Name: "legacy", Address: "example.com", Port: 443, UUID: testXrayUUID, TLSSNI: "example.com",
	})
	if err := SaveXrayDraft(settings); err == nil {
		t.Fatal("new VLESS node was accepted without shared/custom trust")
	}
	storeNodeTestSettings(t, constant.XrayActiveConfig, settings)
	storeNodeTestSettings(t, constant.XrayDraftConfig, settings)
	if err := SaveXrayDraft(settings); err != nil {
		t.Fatalf("existing system-trust node did not survive an unchanged save: %v", err)
	}
}

func TestSharedCAUpdateRestoresPreviousCertificateWhenXrayRestartFails(t *testing.T) {
	setupSubscriptionTestDatabase(t)
	paths, factory := managedXrayPaths, xrayRuntimeFactory
	managedXrayPaths = testXrayPaths(t.TempDir())
	t.Cleanup(func() { managedXrayPaths, xrayRuntimeFactory = paths, factory })
	runtime := &fakeXrayRuntime{running: true, failFirstRestart: true}
	xrayRuntimeFactory = func() xrayRuntime { return runtime }
	original := makeTestCertificate(t, true)
	if _, err := SaveXrayCA(original); err != nil {
		t.Fatal(err)
	}
	storeNodeTestSettings(t, constant.XrayActiveConfig, normalizeXraySettings(validXraySettings()))
	if _, err := SaveXrayCA(makeTestCertificate(t, true)); err == nil {
		t.Fatal("Xray restart failure was reported as success")
	}
	saved, err := os.ReadFile(managedXrayPaths.ca)
	if err != nil || !bytes.Equal(saved, original) || runtime.restartCalls != 2 || runtime.readyCalls != 1 {
		t.Fatal("previous shared certificate was not restored and verified")
	}
}

func TestSharedCARefreshOnlyStopsSharedAdapters(t *testing.T) {
	settings := bo.DefaultXraySettings()
	custom := hy2TestNode(t)
	normalizeOutboundTrust(&custom)
	shared := custom
	shared.ID, shared.CAMode, shared.CAPEM = "shared-node", "shared", ""
	settings.Outbounds = []bo.XrayManagedOutbound{custom, shared}
	set := hy2AdapterSet{nodes: map[string]*hy2Adapter{}}
	set.reconcile(settings)
	defer set.reconcile(bo.XraySettings{})
	oldShared, oldCustom := set.lookup(shared), set.lookup(custom)
	set.reconcileTrust(settings, true)
	if set.lookup(shared) == oldShared || set.lookup(custom) != oldCustom {
		t.Fatal("shared CA rotation did not target only shared HY2 nodes")
	}
	select {
	case <-oldShared.done:
	case <-time.After(time.Second):
		t.Fatal("previous shared adapter was left running")
	}
}
