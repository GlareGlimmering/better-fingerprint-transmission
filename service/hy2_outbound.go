package service

import (
	"bufio"
	"bytes"
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"io"
	"net"
	"net/netip"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"sync"
	"time"

	"gopkg.in/yaml.v3"
	"h-ui/dao"
	"h-ui/model/bo"
	"h-ui/model/constant"
	"h-ui/model/vo"
	"h-ui/util"
)

const (
	hy2AdapterUser = "bft"
	hy2ProbeTTL    = 5 * time.Minute
)

var hy2Identity = regexp.MustCompile(`^[A-Za-z0-9_.-]{1,64}$`)
var hy2Adapters = hy2AdapterSet{nodes: map[string]*hy2Adapter{}}

type hy2AdapterSet struct {
	mu    sync.RWMutex
	nodes map[string]*hy2Adapter
}

type hy2Adapter struct {
	node   bo.XrayManagedOutbound
	cancel context.CancelFunc
	done   chan struct{}

	mu         sync.Mutex
	state      string
	pid        int
	generation uint64
	tcp, udp   time.Time
	probeError [2]string
}

func validateHY2Outbound(node bo.XrayManagedOutbound) error {
	if !hy2Identity.MatchString(node.Username) || strings.TrimSpace(node.Password) == "" ||
		len(node.Password) > 1024 || strings.ContainsAny(node.Password, "\x00\r\n") {
		return errors.New("HY2 requires a valid relay identity and key")
	}
	if !validDomain(node.TLSSNI) {
		return errors.New("HY2 requires a DNS certificate name")
	}
	for _, target := range []string{node.ProbeTCP, node.ProbeUDP} {
		addr, err := netip.ParseAddrPort(target)
		if err != nil || addr.Port() == 0 || addr.Addr().Zone() != "" || addr.Addr().IsMulticast() || addr.Addr().IsUnspecified() {
			return errors.New("HY2 TCP and UDP probes require unicast IP:port echo endpoints")
		}
	}
	return nil
}

func verifyHY2AdapterCore(path string) error {
	version, digest := constant.ManagedHysteria2Pin()
	file, err := os.Open(path)
	if err != nil {
		return errors.New("paired BFT Core is unavailable")
	}
	defer file.Close()
	hash := sha256.New()
	if _, err := io.Copy(hash, file); err != nil || hex.EncodeToString(hash.Sum(nil)) != digest {
		return errors.New("BFT Core does not match the paired SHA-256")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	output, err := exec.CommandContext(ctx, path, "version", "--json").Output()
	var identity struct{ Version string }
	if err != nil || json.Unmarshal(output, &identity) != nil || identity.Version != version {
		return errors.New("BFT Core does not report the paired version")
	}
	return nil
}

func startAppliedHY2Adapters() error {
	xrayOperationMutex.Lock()
	defer xrayOperationMutex.Unlock()
	settings, err := loadXraySettings(constant.XrayActiveConfig)
	if err == nil {
		hy2Adapters.reconcile(settings)
	}
	return err
}

func StopHY2Adapters() {
	hy2Adapters.reconcile(bo.XraySettings{})
}

func (set *hy2AdapterSet) reconcile(settings bo.XraySettings) {
	set.reconcileTrust(settings, false)
}

func (set *hy2AdapterSet) reconcileTrust(settings bo.XraySettings, sharedChanged bool) {
	set.mu.Lock()
	defer set.mu.Unlock()
	wanted := map[string]bo.XrayManagedOutbound{}
	for _, node := range settings.Outbounds {
		if node.Protocol == "hy2" && node.Enabled {
			wanted[node.ID] = node
		}
	}
	for id, existing := range set.nodes {
		if existing.node != wanted[id] || (sharedChanged && existing.node.CAMode == "shared") {
			existing.cancel()
		}
	}
	for id, existing := range set.nodes {
		if existing.node != wanted[id] || (sharedChanged && existing.node.CAMode == "shared") {
			<-existing.done
			delete(set.nodes, id)
		}
	}
	for id, node := range wanted {
		if set.nodes[id] == nil {
			ctx, cancel := context.WithCancel(context.Background())
			adapter := &hy2Adapter{node: node, cancel: cancel, done: make(chan struct{}), state: "starting"}
			set.nodes[id] = adapter
			go adapter.supervise(ctx, util.GetHysteria2BinPath())
		}
	}
}

func (set *hy2AdapterSet) lookup(node bo.XrayManagedOutbound) *hy2Adapter {
	set.mu.RLock()
	defer set.mu.RUnlock()
	adapter := set.nodes[node.ID]
	if adapter != nil && adapter.node == node {
		return adapter
	}
	return nil
}

func hy2SOCKSAddress(node bo.XrayManagedOutbound) string {
	return net.JoinHostPort("127.0.0.1", strconv.Itoa(int(node.SOCKSPort)))
}

func hy2ClientYAML(node bo.XrayManagedOutbound, caPath string) ([]byte, error) {
	return yaml.Marshal(map[string]interface{}{
		"server": net.JoinHostPort(node.Address, strconv.Itoa(int(node.Port))),
		"auth":   node.Username + ":" + node.Password,
		"tls":    map[string]interface{}{"sni": node.TLSSNI, "ca": caPath, "insecure": false},
		"socks5": map[string]interface{}{"listen": hy2SOCKSAddress(node), "username": hy2AdapterUser, "password": node.LocalSecret},
	})
}

func (a *hy2Adapter) reset(state string) {
	a.mu.Lock()
	defer a.mu.Unlock()
	a.state, a.pid = state, 0
	a.generation++
	a.tcp, a.udp = time.Time{}, time.Time{}
	a.probeError = [2]string{}
}

func (a *hy2Adapter) supervise(ctx context.Context, binary string) {
	defer close(a.done)
	for ctx.Err() == nil {
		a.reset(a.run(ctx, binary))
		timer := time.NewTimer(5 * time.Second)
		select {
		case <-ctx.Done():
			timer.Stop()
		case <-timer.C:
		}
	}
}

func (a *hy2Adapter) run(parent context.Context, binary string) string {
	if err := verifyHY2AdapterCore(binary); err != nil {
		return "core_mismatch"
	}
	ctx, cancel := context.WithCancel(parent)
	defer cancel()
	dir, err := os.MkdirTemp("", "bft-hy2-outbound-")
	if err != nil {
		return "local_error"
	}
	defer os.RemoveAll(dir)
	caPath, path := filepath.Join(dir, "ca.pem"), filepath.Join(dir, "client.yaml")
	cert, err := hy2OutboundTrust(a.node)
	if err != nil {
		return "tls_failed"
	}
	if err := os.WriteFile(caPath, cert, 0600); err != nil {
		return "local_error"
	}
	data, err := hy2ClientYAML(a.node, caPath)
	if err != nil || os.WriteFile(path, data, 0600) != nil {
		return "local_error"
	}
	reader, writer := io.Pipe()
	defer reader.Close()
	cmd := exec.CommandContext(ctx, binary, "client", "-c", path, "--log-format", "json", "--log-level", "info", "--disable-update-check")
	// The upstream client emits a share URI containing credentials. Never send
	// raw child logs to the journal, disk, or API.
	cmd.Stdout, cmd.Stderr = writer, writer
	if err := cmd.Start(); err != nil {
		_ = writer.Close()
		return "local_error"
	}
	finished := make(chan struct{})
	go func() {
		_ = cmd.Wait()
		_ = writer.Close()
		close(finished)
	}()
	startup := time.AfterFunc(15*time.Second, cancel)
	defer startup.Stop()
	result := "adapter_down"
	ready := false
	healthDone := make(chan struct{})
	defer func() {
		if ready {
			cancel()
			<-healthDone
		}
	}()
	scanner := bufio.NewScanner(reader)
	for scanner.Scan() {
		var event struct {
			Level string
			Msg   string
			Error string
		}
		if json.Unmarshal(scanner.Bytes(), &event) != nil {
			continue
		}
		switch event.Msg {
		case "SOCKS5 server listening":
			startup.Stop()
			_ = os.Remove(path)
			a.mu.Lock()
			a.state, a.pid = "listening", cmd.Process.Pid
			a.mu.Unlock()
			if !ready {
				ready = true
				go func() {
					defer close(healthDone)
					a.monitor(ctx)
				}()
			}
		case "connected to server":
			a.mu.Lock()
			a.generation++
			a.tcp, a.udp = time.Time{}, time.Time{}
			a.probeError = [2]string{}
			a.mu.Unlock()
		case "SOCKS5 TCP error", "SOCKS5 UDP error":
			state := hy2ClientError(event.Error)
			if state != "adapter_down" {
				a.mu.Lock()
				a.state = state
				a.tcp, a.udp = time.Time{}, time.Time{}
				a.mu.Unlock()
			}
		default:
			if event.Level == "fatal" {
				result = hy2ClientError(event.Error)
			}
		}
	}
	if scanner.Err() != nil {
		_ = reader.Close()
		cancel()
	}
	<-finished
	if !ready && ctx.Err() != nil {
		return "exit_unreachable"
	}
	return result
}

func hy2ClientError(detail string) string {
	detail = strings.ToLower(detail)
	switch {
	case strings.Contains(detail, "authentication error"):
		return "auth_failed"
	case strings.Contains(detail, "x509:") || strings.Contains(detail, "tls:") || strings.Contains(detail, "crypto_error"):
		return "tls_failed"
	case strings.Contains(detail, "connect error:") || strings.Contains(detail, "no recent network activity"):
		return "exit_unreachable"
	default:
		return "adapter_down"
	}
}

func (a *hy2Adapter) status() (string, bool) {
	a.mu.Lock()
	defer a.mu.Unlock()
	if a.state == "listening" {
		for _, failure := range a.probeError {
			if failure != "" {
				return failure, false
			}
		}
	}
	return a.state, a.state == "listening" && time.Since(a.tcp) < hy2ProbeTTL && time.Since(a.udp) < hy2ProbeTTL
}

func (a *hy2Adapter) monitor(ctx context.Context) {
	ticker := time.NewTicker(20 * time.Second)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			for _, protocol := range []string{"tcp", "udp"} {
				if ctx.Err() != nil {
					return
				}
				a.test(vo.XrayTestVo{Protocol: protocol, Supported: true})
			}
		}
	}
}

func (a *hy2Adapter) test(result vo.XrayTestVo) vo.XrayTestVo {
	start := time.Now()
	a.mu.Lock()
	pid, generation, state := a.pid, a.generation, a.state
	a.mu.Unlock()
	inodes, err := processSocketInodes(pid)
	table, tableErr := os.ReadFile("/proc/net/tcp")
	if pid == 0 || err != nil || tableErr != nil || !tcpTableHasOwnedListener(table, "127.0.0.1", a.node.SOCKSPort, inodes) {
		result.Error = state
		return result
	}
	result.LocalProxyAvailable = true
	err = hy2EchoProbe(a.node, result.Protocol, 4*time.Second)
	a.mu.Lock()
	defer a.mu.Unlock()
	if pid != a.pid || generation != a.generation {
		result.Error = "adapter_changed"
		return result
	}
	tested := time.Time{}
	if err == nil {
		tested = time.Now()
		a.state = "listening"
		result.RemoteConnectivity = true
		result.LatencyMs = time.Since(start).Milliseconds()
	} else {
		result.Error = "tcp_probe_failed"
		if result.Protocol == "udp" {
			result.Error = "udp_probe_failed"
		}
		if a.state != "listening" {
			result.Error = a.state
		}
	}
	if result.Protocol == "tcp" {
		a.tcp = tested
		a.probeError[0] = result.Error
	} else {
		a.udp = tested
		a.probeError[1] = result.Error
	}
	return result
}

func hy2EchoProbe(node bo.XrayManagedOutbound, protocol string, timeout time.Duration) error {
	nonce := make([]byte, 32)
	if _, err := rand.Read(nonce); err != nil {
		return err
	}
	proxy := hy2SOCKSAddress(node)
	if protocol == "tcp" {
		target, _ := netip.ParseAddrPort(node.ProbeTCP)
		conn, err := socks5TCPConnectAuth(proxy, target.Addr().String(), target.Port(), hy2AdapterUser, node.LocalSecret, timeout)
		if err != nil {
			return err
		}
		defer conn.Close()
		_ = conn.SetDeadline(time.Now().Add(timeout))
		if _, err := conn.Write(nonce); err != nil {
			return err
		}
		reply := make([]byte, len(nonce))
		if _, err := io.ReadFull(conn, reply); err != nil || !bytes.Equal(reply, nonce) {
			return errors.New("TCP echo did not match")
		}
		return nil
	}
	target, _ := netip.ParseAddrPort(node.ProbeUDP)
	return socks5UDPExchange(proxy, hy2AdapterUser, node.LocalSecret, target.Addr().String(), target.Port(), nonce, timeout, true, func(reply []byte) error {
		if !bytes.Equal(reply, nonce) {
			return errors.New("UDP echo did not match")
		}
		return nil
	})
}

// Newly assigned accounts require proof from the currently supervised adapter.
// Existing bindings survive a restart or a failed probe and stay fail-closed.
func requireHY2BindingProof(name string) error {
	settings, err := loadXraySettings(constant.XrayActiveConfig)
	if err != nil {
		return err
	}
	for _, node := range settings.Outbounds {
		if node.Protocol == "hy2" && strings.EqualFold(node.Name, name) {
			adapter := hy2Adapters.lookup(node)
			if adapter != nil {
				if _, ready := adapter.status(); ready {
					return nil
				}
			}
			return errors.New("HY2 outbound needs successful TCP and UDP echo tests in the last five minutes before binding")
		}
	}
	return nil
}

func persistActiveOutboundNodes(settings bo.XraySettings) error {
	serialized, err := json.Marshal(settings)
	if err != nil {
		return err
	}
	return dao.UpdateConfig([]string{constant.XrayActiveConfig}, map[string]interface{}{"value": string(serialized)})
}

func splitHY2Nodes(nodes []bo.XrayManagedOutbound) (hy2, other []bo.XrayManagedOutbound) {
	for _, node := range nodes {
		if node.Protocol == "hy2" {
			hy2 = append(hy2, node)
		} else {
			other = append(other, node)
		}
	}
	return
}

func applyHY2OutboundDraft(previous, next bo.XraySettings) error {
	return runHysteria2Lifecycle(func() error {
		hysteria2ConfigApplyMutex.Lock()
		defer hysteria2ConfigApplyMutex.Unlock()
		if err := validateXraySettings(next, false); err != nil {
			return err
		}
		if err := validateSharedOutboundTrust(next); err != nil {
			return err
		}
		if err := validateXrayOutboundReferences(previous, next); err != nil {
			return err
		}
		hy2, _ := splitHY2Nodes(next.Outbounds)
		if len(hy2) > 0 {
			if err := verifyHY2AdapterCore(util.GetHysteria2BinPath()); err != nil {
				return err
			}
		}
		config, err := GetHysteria2Config()
		if err != nil {
			return err
		}
		for _, node := range hy2 {
			for _, rule := range config.Outbounds {
				if rule.Name == nil || !strings.EqualFold(*rule.Name, node.Name) {
					continue
				}
				owned := false
				for _, old := range previous.Outbounds {
					owned = owned || (old.ID == node.ID && managedAdapterRule(rule, old))
				}
				if !owned {
					return errors.New("HY2 node name conflicts with an existing transport outbound")
				}
			}
		}
		config = pruneRetiredManagedOutbounds(config, previous, next)
		if err := persistActiveOutboundNodes(next); err != nil {
			return err
		}
		// Existing HY2 nodes with account references cannot change in place.
		// Keep old adapter processes alive until the transport apply commits.
		if err := saveHysteria2OutboundChange(config); err != nil {
			return errors.Join(err, persistActiveOutboundNodes(previous))
		}
		hy2Adapters.reconcile(next)
		return nil
	})
}

// HY2 adapters have independent runtime state. Other workflows must consume
// only applied HY2 nodes even when an unapplied draft remains in the database.
func loadTransportOutboundNodes() (bo.XraySettings, error) {
	draft, err := loadXraySettings(constant.XrayDraftConfig)
	if err != nil {
		return draft, err
	}
	active, err := loadXraySettings(constant.XrayActiveConfig)
	if err != nil {
		return draft, err
	}
	hy2, _ := splitHY2Nodes(active.Outbounds)
	_, other := splitHY2Nodes(draft.Outbounds)
	draft.Outbounds = append(other, hy2...)
	return draft, nil
}

func RedactHY2AdapterCredentials(config *bo.Hysteria2ServerConfig) {
	settings, err := loadXraySettings(constant.XrayActiveConfig)
	for i := range config.Outbounds {
		entry := &config.Outbounds[i]
		if entry.Name == nil || entry.SOCKS5 == nil || entry.SOCKS5.Username == nil || *entry.SOCKS5.Username != hy2AdapterUser {
			continue
		}
		if err != nil {
			entry.SOCKS5.Password = nil
			continue
		}
		for _, node := range settings.Outbounds {
			if node.Protocol == "hy2" && strings.EqualFold(node.Name, *entry.Name) && managedAdapterRule(*entry, node) {
				entry.SOCKS5.Password = nil
				break
			}
		}
	}
}
