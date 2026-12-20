package service

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net"
	"net/netip"
	"os/exec"
	"slices"
	"strconv"
	"strings"
	"time"

	"gopkg.in/yaml.v3"
	"h-ui/dao"
	"h-ui/model/bo"
	"h-ui/model/constant"
	"h-ui/model/entity"
	"h-ui/util"
)

var mappedRelayTargets = netip.MustParsePrefix("198.18.0.0/15")

type FixedUDPRelay struct {
	Name       string `json:"name" validate:"required,max=64"`
	Addr       string `json:"addr" validate:"required"`
	ClientAddr string `json:"clientAddr,omitempty"`
}

type FixedUDPRelayInventory struct {
	RelayIP                  string               `json:"relayIP,omitempty"`
	Bindings                 map[string][]string  `json:"bindings"`
	DNSSupported             bool                 `json:"dnsSupported"`
	Supported                bool                 `json:"supported"`
	Relays                   []FixedUDPRelay      `json:"relays"`
	LegacyAdapterAccounts    []legacyRelayAccount `json:"legacyAdapterAccounts"`
	LegacyAdapterCheckFailed bool                 `json:"legacyAdapterCheckFailed"`
}

type legacyRelayAccount struct {
	Username string `json:"username"`
	Outbound string `json:"outbound"`
}

func ListFixedUDPRelays() (FixedUDPRelayInventory, error) {
	config, err := GetHysteria2Config()
	if err != nil {
		return FixedUDPRelayInventory{}, err
	}
	caps := readUDPRelayCapabilities(util.GetHysteria2BinPath())
	list := FixedUDPRelayInventory{
		Supported:    caps.UDPRelay == 1,
		DNSSupported: caps.supportsDNS(),
		Relays:       []FixedUDPRelay{},
	}
	for _, entry := range config.Outbounds {
		if isUDPRelay(entry) && entry.Name != nil && entry.UDPRelay != nil {
			if !localExitOutboundMatches(entry, *entry.Name) {
				relay := entry.UDPRelay
				item := FixedUDPRelay{Name: *entry.Name, Addr: relay.Addr, ClientAddr: relay.ClientAddr}
				if relay.Host != "" {
					item.Addr = net.JoinHostPort(relay.Host, strconv.Itoa(int(relay.Port)))
				}
				list.Relays = append(list.Relays, item)
			}
		}
	}
	list.RelayIP, _ = NodeAddress()
	list.Bindings, err = routeBindings()
	if err != nil {
		return FixedUDPRelayInventory{}, err
	}
	list.LegacyAdapterAccounts, err = listLegacyRelayAccounts()
	list.LegacyAdapterCheckFailed = err != nil
	return list, nil
}

// Expose only display names to the authenticated route editor.
func routeBindings() (map[string][]string, error) {
	accounts, err := dao.ListAccount("role = ?", "user")
	if err != nil {
		return nil, err
	}
	m := make(map[string][]string)
	for _, a := range accounts {
		if key := strings.ToLower(AccountOutbound(a)); key != "" && a.Username != nil {
			m[key] = append(m[key], *a.Username)
		}
	}
	return m, nil
}

func listLegacyRelayAccounts() ([]legacyRelayAccount, error) {
	settings, err := loadXraySettings(constant.XrayActiveConfig)
	if err != nil {
		return nil, err
	}
	if len(settings.Outbounds) == 0 {
		return nil, nil
	}
	accounts, err := dao.ListAccount("role = ?", "user")
	if err != nil {
		return nil, err
	}
	return legacyRelayAccounts(settings, accounts), nil
}

func legacyRelayAccounts(settings bo.XraySettings, accounts []entity.Account) []legacyRelayAccount {
	adapters := make(map[string]bool)
	for _, node := range settings.Outbounds {
		if node.Protocol == "vless" || node.Protocol == "http" {
			adapters[strings.ToLower(node.Name)] = true
		}
	}
	var result []legacyRelayAccount
	for _, account := range accounts {
		binding := AccountOutbound(account)
		if account.Username != nil && adapters[strings.ToLower(binding)] {
			result = append(result, legacyRelayAccount{Username: *account.Username, Outbound: binding})
		}
	}
	return result
}

// ChangeFixedUDPRelay adds a relay when previous is empty and removes it when next is nil.
func ChangeFixedUDPRelay(previous string, next *FixedUDPRelay) error {
	previous = strings.TrimSpace(previous)
	if previous == "" && next == nil {
		return errors.New("UDP relay name is required")
	}
	return runHysteria2Lifecycle(func() error {
		hysteria2ConfigApplyMutex.Lock()
		defer hysteria2ConfigApplyMutex.Unlock()
		config, err := GetHysteria2Config()
		if err != nil {
			return err
		}
		var accounts []entity.Account
		if previous != "" && (next == nil || previous != strings.TrimSpace(next.Name)) {
			accounts, err = dao.ListAccount("role = ?", "user")
			if err != nil {
				return err
			}
		}
		if err := changeFixedUDPRelay(&config, previous, next, accounts); err != nil {
			return err
		}
		if next != nil && previous != "" && OutboundInUse(previous, accounts) {
			return saveBoundRelay(config, accounts, previous, strings.TrimSpace(next.Name))
		}
		return saveHysteria2OutboundChange(config)
	})
}

// The caller holds both lifecycle and configuration locks. Validate using
// prospective bindings before writing anything or stopping the old process.
func saveBoundRelay(config bo.Hysteria2ServerConfig, accounts []entity.Account, previous, name string) error {
	before, after := map[int64]string{}, map[int64]string{}
	var active []entity.Account
	for _, a := range accounts {
		if strings.EqualFold(strings.TrimSpace(AccountOutbound(a)), previous) {
			before[*a.Id], after[*a.Id] = *a.Outbound, name
			a.Outbound = &name
		}
		if a.Deleted != nil && *a.Deleted == 0 {
			active = append(active, a)
		}
	}
	config, err := prepareManagedOutbounds(config, active)
	if err != nil {
		return err
	}
	if (config.Listen == nil || strings.TrimSpace(*config.Listen) == "") && !Hysteria2IsRunning() {
		return saveTransportDraft(config, func(data []byte) error {
			return dao.PersistRelayBindings(data, after)
		})
	}
	ops := defaultHysteria2ConfigApplyOps()
	ops.prepare = marshalManagedTransport
	// The apply path writes the candidate once, then the snapshot on rollback.
	ops.writeDB = func(data []byte) error {
		err := dao.PersistRelayBindings(data, after)
		after = before
		return err
	}
	return applyHysteria2Config(config, ops)
}

func changeFixedUDPRelay(config *bo.Hysteria2ServerConfig, previous string, next *FixedUDPRelay, accounts []entity.Account) error {
	index := -1
	if previous != "" {
		index = slices.IndexFunc(config.Outbounds, func(entry bo.ServerConfigOutboundEntry) bool {
			return isUDPRelay(entry) && entry.Name != nil && strings.EqualFold(*entry.Name, previous)
		})
		if index < 0 {
			return fmt.Errorf("UDP relay %q not found", previous)
		}
		if localExitOutboundMatches(config.Outbounds[index], *config.Outbounds[index].Name) {
			return errors.New("a local Exit mapping must be changed through its peer manager")
		}
		if next == nil && OutboundInUse(previous, accounts) {
			return fmt.Errorf("UDP relay %q is still assigned to an account", previous)
		}
	}
	if next == nil {
		config.Outbounds = slices.Delete(config.Outbounds, index, index+1)
		return nil
	}
	name, kind := strings.TrimSpace(next.Name), "udpRelay"
	relay := &bo.ServerConfigOutboundUDPRelay{Addr: strings.TrimSpace(next.Addr)}
	if host, port, err := net.SplitHostPort(relay.Addr); err == nil && validRelayDomain(host) && !strings.HasPrefix(relay.Addr, "[") {
		number, err := strconv.ParseUint(port, 10, 16)
		if err != nil || number == 0 {
			return errors.New("UDP relay port must be between 1 and 65535")
		}
		relay = &bo.ServerConfigOutboundUDPRelay{Host: strings.ToLower(strings.TrimSuffix(host, ".")), Port: uint16(number)}
	}
	// Keep the legacy direct target on unrelated edits, including renames.
	if index >= 0 {
		old := config.Outbounds[index].UDPRelay
		if old != nil {
			relay.ClientAddr = old.ClientAddr
		}
	}
	if ep, err := netip.ParseAddrPort(relay.Addr); err == nil && ep.Addr().IsLoopback() && (index < 0 || config.Outbounds[index].UDPRelay == nil || config.Outbounds[index].UDPRelay.Addr != relay.Addr) {
		return errors.New("use the local Exit peer manager for loopback")
	}
	if relay.ClientAddr == "" && (index < 0 || config.Outbounds[index].UDPRelay == nil || config.Outbounds[index].UDPRelay.Addr != relay.Addr) {
		endpoint, _ := netip.ParseAddrPort(relay.Addr)
		target, err := allocateRelayTarget(config.Outbounds, endpoint.Addr())
		if err != nil {
			return err
		}
		relay.ClientAddr = target
	}
	entry := bo.ServerConfigOutboundEntry{Name: &name, Type: &kind, UDPRelay: relay}
	if err := validateOutboundEntry(entry); err != nil {
		return err
	}
	outbounds := slices.Clone(config.Outbounds)
	if index < 0 {
		outbounds = append(outbounds, entry)
	} else {
		outbounds[index] = entry
	}
	if _, err := outboundNames(outbounds); err != nil {
		return err
	}
	if err := validateRelayTargets(outbounds); err != nil {
		return err
	}
	config.Outbounds = outbounds
	return nil
}

func isUDPRelay(entry bo.ServerConfigOutboundEntry) bool {
	return entry.Type != nil && strings.EqualFold(*entry.Type, "udpRelay")
}

func hasUDPRelay(config bo.Hysteria2ServerConfig) bool {
	for _, entry := range config.Outbounds {
		if isUDPRelay(entry) {
			return true
		}
	}
	return false
}

type udpRelayCapabilities struct {
	UDPRelay           int `json:"udpRelay"`
	UDPRelayClientAddr int `json:"udpRelayClientAddr"`
	UDPRelayDNS        int `json:"udpRelayDNS"`
}

func (c udpRelayCapabilities) supportsDNS() bool {
	return c.UDPRelay == 1 && c.UDPRelayClientAddr == 1 && c.UDPRelayDNS == 1
}

func kernelSupportsUDPRelay(path string) bool {
	return readUDPRelayCapabilities(path).UDPRelay == 1
}

func readUDPRelayCapabilities(path string) udpRelayCapabilities {
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	output, err := exec.CommandContext(ctx, path, "version", "--json").Output()
	var caps udpRelayCapabilities
	if err != nil || json.Unmarshal(output, &caps) != nil {
		return udpRelayCapabilities{}
	}
	return caps
}

func validateUDPRelayKernel(config bo.Hysteria2ServerConfig, kernelPath string) error {
	if !hasUDPRelay(config) {
		return nil
	}
	caps := readUDPRelayCapabilities(kernelPath)
	if caps.UDPRelay != 1 {
		return errors.New("installed Hysteria2 kernel does not support fixed UDP relay (udpRelay: 1)")
	}
	for _, entry := range config.Outbounds {
		if !isUDPRelay(entry) || entry.UDPRelay == nil {
			continue
		}
		if entry.UDPRelay.Host != "" || (entry.UDPRelay.ClientAddr != "" && entry.Name != nil && !localExitOutboundMatches(entry, *entry.Name)) {
			if !caps.supportsDNS() {
				return errors.New("mapped remote relays require a paired BFT Core with udpRelayDNS: 1 and udpRelayClientAddr: 1")
			}
			return verifyPairedCore(kernelPath)
		}
		if entry.UDPRelay.ClientAddr != "" && caps.UDPRelayClientAddr != 1 {
			return errors.New("installed Hysteria2 kernel does not support local Exit mapping (udpRelayClientAddr: 1)")
		}
	}
	return nil
}

// Keep unbound relay definitions in panel storage for account selection.
func runtimeHysteria2YAML(content []byte) ([]byte, error) {
	var config bo.Hysteria2ServerConfig
	if err := yaml.Unmarshal(content, &config); err != nil {
		return nil, err
	}
	if !hasUDPRelay(config) {
		return content, nil
	}
	bound := map[string]bool{}
	for _, name := range config.UserOutbounds {
		bound[strings.ToLower(name)] = true
	}
	outbounds := config.Outbounds[:0]
	for _, entry := range config.Outbounds {
		if !isUDPRelay(entry) || (entry.Name != nil && bound[strings.ToLower(*entry.Name)]) {
			outbounds = append(outbounds, entry)
		}
	}
	config.Outbounds = outbounds
	return yaml.Marshal(config)
}

// Existing account bindings promise a fixed relay. A config edit cannot
// reuse its name for an unrestricted outbound, even if the endpoint changes.
func preserveUDPRelayTypes(previous, next []byte) error {
	var old, current bo.Hysteria2ServerConfig
	if yaml.Unmarshal(previous, &old) != nil || !hasUDPRelay(old) {
		return nil
	}
	if err := yaml.Unmarshal(next, &current); err != nil {
		return err
	}
	for _, before := range old.Outbounds {
		if !isUDPRelay(before) || before.Name == nil {
			continue
		}
		for _, after := range current.Outbounds {
			if after.Name != nil && strings.EqualFold(*before.Name, *after.Name) && !isUDPRelay(after) {
				return fmt.Errorf("UDP relay %q cannot change outbound type", *before.Name)
			}
		}
	}
	return nil
}
