package service

import (
	"fmt"
	"net"
	"path/filepath"
	"strings"
	"time"

	"h-ui/model/bo"
	"h-ui/model/constant"
	"h-ui/model/vo"
	"h-ui/service/localexit"
	"h-ui/util"
)

// GetAccountOutboundOptions reads applied inventory, not editable drafts. It
// never edits historical HY2 rules or changes existing account bindings.
func GetAccountOutboundOptions() (vo.AccountOutboundOptions, error) {
	active, err := loadXraySettings(constant.XrayActiveConfig)
	if err != nil {
		return vo.AccountOutboundOptions{}, err
	}
	draft, err := loadXraySettings(constant.XrayDraftConfig)
	if err != nil {
		return vo.AccountOutboundOptions{}, err
	}
	config, err := GetHysteria2Config()
	if err != nil {
		return vo.AccountOutboundOptions{}, err
	}
	options := accountOutboundOptions(active, draft, config, func(address string) bool {
		conn, err := net.DialTimeout("tcp", address, 150*time.Millisecond)
		if err != nil {
			return false
		}
		_ = conn.Close()
		return true
	})
	if hasUDPRelay(config) {
		caps := readUDPRelayCapabilities(util.GetHysteria2BinPath())
		for i := len(options.Options) - 1; i >= 0; i-- {
			item := options.Options[i]
			if item.Type == "udprelay" && (caps.UDPRelay != 1 || item.Source == "local_exit" && caps.UDPRelayClientAddr != 1 || item.Source == "dns_relay" && !caps.supportsDNS()) {
				item.Reason = "kernel_incompatible"
				options.Unavailable = append(options.Unavailable, item)
				options.Options = append(options.Options[:i], options.Options[i+1:]...)
			}
		}
	}
	if peers, err := localexit.LoadPeers(filepath.Join(localExitDir, "peers.json")); err == nil {
		for _, peer := range peers {
			for _, option := range [][]vo.AccountOutboundOption{options.Options, options.Unavailable} {
				for i := range option {
					if option[i].Name == peer.ID {
						option[i].Label = peer.Name
					}
				}
			}
		}
	}
	return options, nil
}

func accountOutboundOptions(active, draft bo.XraySettings, config bo.Hysteria2ServerConfig, localReady func(string) bool) vo.AccountOutboundOptions {
	result := vo.AccountOutboundOptions{Options: []vo.AccountOutboundOption{{Name: "DIRECT", Type: "direct", Source: "builtin"}}, Unavailable: []vo.AccountOutboundOption{}}
	seen := map[string]bool{"direct": true}
	known := map[string]bool{}
	adapterEndpoints := map[string]bool{}
	for _, node := range draft.Outbounds {
		known[strings.ToLower(node.Name)] = true
	}
	for _, node := range active.Outbounds {
		if node.Enabled && (node.Protocol == "vless" || node.Protocol == "http" || node.Protocol == "hy2") {
			adapterEndpoints[net.JoinHostPort(node.SOCKSListen, fmt.Sprint(node.SOCKSPort))] = true
		}
		key := strings.ToLower(node.Name)
		known[key] = true
		if seen[key] {
			continue
		}
		seen[key] = true
		item := vo.AccountOutboundOption{Name: node.Name, Type: node.Protocol, Source: "managed"}
		if node.Enabled {
			if node.Protocol == "hy2" {
				adapter := hy2Adapters.lookup(node)
				ready := false
				if adapter != nil {
					_, ready = adapter.status()
				}
				if !ready {
					item.Reason = "hy2_probe_required"
					result.Unavailable = append(result.Unavailable, item)
					continue
				}
			}
			result.Options = append(result.Options, item)
		} else {
			item.Reason = "disabled"
			result.Unavailable = append(result.Unavailable, item)
		}
	}
	for _, rule := range config.Outbounds {
		if rule.Name == nil || rule.Type == nil {
			continue
		}
		name := *rule.Name
		key := strings.ToLower(name)
		if seen[key] {
			continue
		}
		seen[key] = true
		item := vo.AccountOutboundOption{Name: name, Type: strings.ToLower(*rule.Type), Source: "native"}
		if localExitOutboundMatches(rule, name) {
			item.Source = "local_exit"
		} else if isUDPRelay(rule) && rule.UDPRelay != nil && rule.UDPRelay.Host != "" {
			item.Source = "dns_relay"
		}
		if known[key] {
			item.Source = "managed"
			item.Reason = "not_applied"
			result.Unavailable = append(result.Unavailable, item)
			continue
		}
		if item.Type != "direct" && item.Type != "socks5" && item.Type != "udprelay" {
			continue
		}
		if item.Type == "socks5" && rule.SOCKS5 != nil && rule.SOCKS5.Addr != nil {
			address := *rule.SOCKS5.Addr
			if adapterEndpoints[address] {
				item.Source = "legacy_unverified"
				item.Reason = "local_mapping_unverified"
				result.Unavailable = append(result.Unavailable, item)
				continue
			}
			host, _, err := net.SplitHostPort(address)
			if err == nil && (strings.EqualFold(host, "localhost") || net.ParseIP(host).IsLoopback()) && !localReady(address) {
				// No ownership claim is made from an address. An unavailable local
				// endpoint is not selectable, but its original config is retained.
				item.Source = "legacy_unverified"
				item.Reason = "local_proxy_unavailable"
				result.Unavailable = append(result.Unavailable, item)
				continue
			}
		}
		result.Options = append(result.Options, item)
	}
	return result
}
