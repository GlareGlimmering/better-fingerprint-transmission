package service

import (
	"bufio"
	"bytes"
	"context"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/x509"
	"encoding/json"
	"encoding/pem"
	"io"
	"math/big"
	"net"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"gopkg.in/yaml.v3"
	"h-ui/dao"
	"h-ui/model/bo"
	"h-ui/model/constant"
	"h-ui/model/entity"
	"h-ui/model/vo"
	"h-ui/util"
)

func hy2TestNode(t *testing.T) bo.XrayManagedOutbound {
	return bo.XrayManagedOutbound{
		ID: "hy2-test", Name: "remote-hy2", Protocol: "hy2", Enabled: true, Address: "127.0.0.1", Port: 17734,
		Username: "relay-a", Password: "fixture-key", LocalSecret: "fixture-local-key", TLSSNI: "exit.test",
		HY2CA: string(makeTestCertificate(t, true)), SOCKSListen: "127.0.0.1", SOCKSPort: 11092, Network: "tcp",
		ProbeTCP: "127.0.0.1:18080", ProbeUDP: "127.0.0.1:18081", OutboundTag: "fixture",
	}
}

func TestHY2OutboundConfigAndBindingGate(t *testing.T) {
	setupSubscriptionTestDatabase(t)
	node := hy2TestNode(t)
	settings := bo.DefaultXraySettings()
	settings.Outbounds = append(settings.Outbounds, node)
	if err := validateXraySettings(settings, false); err != nil {
		t.Fatal(err)
	}
	var client struct {
		Auth string
		TLS  struct {
			SNI      string
			CA       string
			Insecure bool
		}
	}
	data, err := hy2ClientYAML(node, "ca.pem")
	if err != nil || yaml.Unmarshal(data, &client) != nil ||
		client.TLS.Insecure || client.TLS.SNI != node.TLSSNI || client.TLS.CA != "ca.pem" || client.Auth != "relay-a:fixture-key" {
		t.Fatal("invalid HY2 client TLS or authentication configuration")
	}
	managed, err := MergeManagedOutboundNodes(bo.Hysteria2ServerConfig{}, settings)
	if err != nil {
		t.Fatal(err)
	}
	found := false
	for _, mapping := range managed.Outbounds {
		if *mapping.Name == node.Name {
			found = mapping.SOCKS5 != nil && *mapping.SOCKS5.Addr == hy2SOCKSAddress(node) && *mapping.SOCKS5.Password == node.LocalSecret
		}
	}
	if !found {
		t.Fatal("HY2 node did not compile to its authenticated loopback adapter")
	}
	raw, err := json.Marshal(maskedXraySettings(settings))
	if err != nil || bytes.Contains(raw, []byte(node.Password)) || bytes.Contains(raw, []byte(node.LocalSecret)) || bytes.Contains(raw, []byte("BEGIN CERTIFICATE")) {
		t.Fatal("HY2 credentials reached settings response")
	}
	xray, err := GenerateXrayConfig(settings)
	if err != nil || bytes.Contains(xray, []byte(node.Name)) || hasXrayAdapters(settings) {
		t.Fatal("HY2 unexpectedly depends on Xray")
	}
	storeNodeTestSettings(t, constant.XrayDraftConfig, settings)
	if _, err := CanonicalAccountOutbound(node.Name); err == nil {
		t.Fatal("unapplied HY2 draft was selectable")
	}
	storeNodeTestSettings(t, constant.XrayActiveConfig, settings)
	normalizeOutboundTrust(&node)
	adapter := &hy2Adapter{node: node, state: "listening", tcp: time.Now()}
	hy2Adapters.nodes[node.ID] = adapter
	t.Cleanup(func() { delete(hy2Adapters.nodes, node.ID) })
	if requireHY2BindingProof(node.Name) == nil {
		t.Fatal("TCP-only proof permitted binding")
	}
	adapter.udp = time.Now()
	if err := requireHY2BindingProof(strings.ToUpper(node.Name)); err != nil {
		t.Fatal(err)
	}
	adapter.reset("exit_unreachable")
	if requireHY2BindingProof(node.Name) == nil {
		t.Fatal("lost adapter generation retained proof")
	}
	if err := requireHY2BindingProof("DIRECT"); err != nil {
		t.Fatal(err)
	}
}

func TestHY2OutboundPairedCoreIntegration(t *testing.T) {
	binary := os.Getenv("BFT_CORE_TEST_BINARY")
	if binary == "" {
		t.Skip("set BFT_CORE_TEST_BINARY to the pinned Linux Core")
	}
	binary, err := filepath.Abs(binary)
	if err != nil {
		t.Fatal(err)
	}
	if err := verifyHY2AdapterCore(binary); err != nil {
		t.Fatal(err)
	}
	node := hy2TestNode(t)
	ca, stopExit, stopUDPEcho := startHY2TestExit(t, binary, &node)
	node.HY2CA = ca
	for _, scenario := range []struct {
		name, want string
		change     func(*bo.XrayManagedOutbound)
	}{
		{"wrong CA", "tls_failed", func(n *bo.XrayManagedOutbound) { n.HY2CA = string(makeTestCertificate(t, true)) }},
		{"wrong SNI", "tls_failed", func(n *bo.XrayManagedOutbound) { n.TLSSNI = "wrong.test" }},
		{"wrong key", "auth_failed", func(n *bo.XrayManagedOutbound) { n.Password = "wrong-key" }},
	} {
		t.Run(scenario.name, func(t *testing.T) {
			candidate := node
			scenario.change(&candidate)
			ctx, cancel := context.WithTimeout(context.Background(), 8*time.Second)
			defer cancel()
			if got := (&hy2Adapter{node: candidate}).run(ctx, binary); got != scenario.want {
				t.Fatalf("diagnostic = %s, want %s", got, scenario.want)
			}
		})
	}
	id, _ := setupSubscriptionTestDatabase(t)
	oldPaths := managedXrayPaths
	managedXrayPaths = testXrayPaths(t.TempDir())
	t.Cleanup(func() { managedXrayPaths = oldPaths })
	if _, err := SaveXrayCA([]byte(ca)); err != nil {
		t.Fatal(err)
	}
	node.CAMode, node.HY2CA = "shared", ""
	cwd, err := os.Getwd()
	if err != nil {
		t.Fatal(err)
	}
	if err := os.Chdir(t.TempDir()); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.Chdir(cwd) })
	if err := os.Mkdir(constant.BinDir, 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(binary, util.GetHysteria2BinPath()); err != nil {
		t.Fatal(err)
	}
	if err := dao.UpdateConfig([]string{constant.Hysteria2Config}, map[string]interface{}{"value": "{}"}); err != nil {
		t.Fatal(err)
	}
	ordinary := normalizeXraySettings(validXraySettings())
	ordinary.Outbounds = append(ordinary.Outbounds, node)
	storeNodeTestSettings(t, constant.XrayActiveConfig, validXraySettings())
	storeNodeTestSettings(t, constant.XrayDraftConfig, ordinary)
	if err := ApplyXrayDraft(); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(StopHY2Adapters)
	active, _ := loadXraySettings(constant.XrayActiveConfig)
	for _, candidate := range active.Outbounds {
		if candidate.ID == node.ID {
			node = candidate
		}
	}
	adapter := hy2Adapters.lookup(node)
	if adapter == nil {
		t.Fatal("applying the draft did not start a managed adapter")
	}
	accountApplyHysteria2Config = saveHysteria2OutboundChange
	update := entity.Account{BaseEntity: entity.BaseEntity{Id: &id}, Outbound: &node.Name}
	if _, err := UpdateAccountWithResult(update); err == nil {
		t.Fatal("bind succeeded before probes")
	}
	deadline := time.Now().Add(12 * time.Second)
	for {
		state, _ := adapter.status()
		if state == "listening" {
			break
		}
		if time.Now().After(deadline) {
			t.Fatal("paired adapter did not start:", state)
		}
		time.Sleep(50 * time.Millisecond)
	}
	for _, protocol := range []string{"tcp", "udp"} {
		result := TestXrayOutbound(node.ID, protocol)
		if !result.LocalProxyAvailable || !result.RemoteConnectivity {
			t.Fatalf("%s echo failed: %+v", protocol, result)
		}
	}
	if _, ready := adapter.status(); !ready {
		t.Fatal("both successful probes did not unlock binding")
	}
	before, err := GetAccount(id)
	if err != nil {
		t.Fatal(err)
	}
	if result, err := UpdateAccountWithResult(update); err != nil || !result.OutboundChanged {
		t.Fatalf("bind after probes: %+v, %v", result, err)
	}
	stopUDPEcho()
	if result := adapter.test(vo.XrayTestVo{Protocol: "udp", Supported: true}); result.RemoteConnectivity {
		t.Fatal("UDP incorrectly succeeded with the UDP echo endpoint down")
	}
	if result := adapter.test(vo.XrayTestVo{Protocol: "tcp", Supported: true}); !result.RemoteConnectivity {
		t.Fatal("UDP-only failure broke the independent TCP path")
	}
	if _, ready := adapter.status(); ready {
		t.Fatal("UDP-only failure retained binding eligibility")
	}
	stopExit()
	if result := adapter.test(vo.XrayTestVo{Protocol: "tcp", Supported: true}); result.RemoteConnectivity {
		t.Fatal("TCP traffic fell back to the still-available echo target after exit shutdown")
	}
	fallback := ordinary.Outbounds[0].Name
	update.Outbound = &fallback
	if _, err := UpdateAccountWithResult(update); err != nil {
		t.Fatalf("manual rebind to VLESS failed while the HY2 exit was down: %v", err)
	}
	after, err := GetAccount(id)
	if err != nil || AccountOutbound(after) != fallback || *after.ConPass != *before.ConPass || *after.Quota != *before.Quota {
		t.Fatal("manual rebind did not preserve the original account")
	}
}

func startHY2TestExit(t *testing.T, binary string, node *bo.XrayManagedOutbound) (string, func(), func()) {
	t.Helper()
	tcp, err := net.Listen("tcp4", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = tcp.Close() })
	node.ProbeTCP = tcp.Addr().String()
	go func() {
		for {
			conn, err := tcp.Accept()
			if err != nil {
				return
			}
			go func() {
				defer conn.Close()
				_ = conn.SetDeadline(time.Now().Add(4 * time.Second))
				_, _ = io.CopyN(conn, conn, 32)
			}()
		}
	}()

	udp, err := net.ListenPacket("udp4", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = udp.Close() })
	node.ProbeUDP = udp.LocalAddr().String()
	go func() {
		buf := make([]byte, 1024)
		for {
			n, source, err := udp.ReadFrom(buf)
			if err != nil {
				return
			}
			_, _ = udp.WriteTo(buf[:n], source)
		}
	}()

	exitPort, err := net.ListenUDP("udp4", &net.UDPAddr{IP: net.IPv4(127, 0, 0, 1)})
	if err != nil {
		t.Fatal(err)
	}
	node.Port = uint16(exitPort.LocalAddr().(*net.UDPAddr).Port)
	_ = exitPort.Close()
	socksPort, err := net.Listen("tcp4", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	node.SOCKSPort = uint16(socksPort.Addr().(*net.TCPAddr).Port)
	_ = socksPort.Close()

	private, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	template := x509.Certificate{
		SerialNumber: big.NewInt(1), DNSNames: []string{node.TLSSNI},
		NotBefore: time.Now().Add(-time.Hour), NotAfter: time.Now().Add(time.Hour),
		IsCA: true, BasicConstraintsValid: true, KeyUsage: x509.KeyUsageCertSign | x509.KeyUsageDigitalSignature,
	}
	cert, err := x509.CreateCertificate(rand.Reader, &template, &template, &private.PublicKey, private)
	if err != nil {
		t.Fatal(err)
	}
	key, err := x509.MarshalECPrivateKey(private)
	if err != nil {
		t.Fatal(err)
	}
	dir := t.TempDir()
	write := func(name string, data []byte) string {
		path := filepath.Join(dir, name)
		if err := os.WriteFile(path, data, 0600); err != nil {
			t.Fatal(err)
		}
		return path
	}
	ca := pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: cert})
	cfg, err := yaml.Marshal(map[string]interface{}{
		"listen": exitPort.LocalAddr().String(),
		"tls": map[string]string{
			"cert": write("cert.pem", ca),
			"key":  write("key.pem", pem.EncodeToMemory(&pem.Block{Type: "EC PRIVATE KEY", Bytes: key})),
		},
		"auth": map[string]interface{}{"type": "userpass", "userpass": map[string]string{node.Username: node.Password}},
	})
	if err != nil {
		t.Fatal(err)
	}
	process := exec.Command(binary, "server", "-c", write("server.yaml", cfg), "--log-format", "json", "--disable-update-check")
	pipe, err := process.StderrPipe()
	if err != nil {
		t.Fatal(err)
	}
	if err := process.Start(); err != nil {
		t.Fatal(err)
	}
	stop := func() {
		if process.ProcessState == nil {
			_ = process.Process.Kill()
			_ = process.Wait()
		}
	}
	t.Cleanup(stop)
	started := make(chan bool, 1)
	go func() {
		scanner := bufio.NewScanner(pipe)
		for scanner.Scan() {
			if bytes.Contains(scanner.Bytes(), []byte("server up and running")) {
				select {
				case started <- true:
				default:
				}
			}
		}
	}()
	select {
	case <-started:
	case <-time.After(5 * time.Second):
		t.Fatal("paired test exit did not report readiness")
	}
	return string(ca), stop, func() { _ = udp.Close() }
}
