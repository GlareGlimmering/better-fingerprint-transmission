package service

import (
	"errors"
	"net/netip"
	"path/filepath"
	"strconv"
	"strings"

	"h-ui/dao"
	"h-ui/model/bo"
	"h-ui/model/entity"
	"h-ui/service/localexit"
	"h-ui/util"
)

type RelayClientProfile struct {
	Inbounds  []relayClientInput  `json:"inbounds"`
	Outbounds []relayClientOutput `json:"outbounds"`
	BFTPeer   *relayClientPeer    `json:"bftPeer,omitempty"`
}

type relayClientPeer struct {
	TunnelIPv4 string `json:"tunnelIPv4"`
}

type relayClientInput struct {
	Type            string `json:"type"`
	Listen          string `json:"listen"`
	ListenPort      uint16 `json:"listen_port"`
	Network         string `json:"network"`
	OverrideAddress string `json:"override_address"`
	OverridePort    uint16 `json:"override_port"`
}

type relayClientOutput struct {
	Type       string           `json:"type"`
	Server     string           `json:"server"`
	ServerPort uint16           `json:"server_port"`
	Password   string           `json:"password"`
	Network    string           `json:"network"`
	TLS        relayClientTLS   `json:"tls"`
	Obfs       *relayClientObfs `json:"obfs,omitempty"`
}

type relayClientTLS struct {
	Enabled    bool   `json:"enabled"`
	ServerName string `json:"server_name"`
	Insecure   bool   `json:"insecure"`
}

type relayClientObfs struct {
	Type     string `json:"type"`
	Password string `json:"password"`
}

// BuildRelayClientProfile exports the saved binding for one account. It does
// not change the runtime or substitute another outbound for a missing relay.
func BuildRelayClientProfile(accountID int64, listenPort uint16, serverName string) (RelayClientProfile, error) {
	return buildRelayClientProfile(accountID, listenPort, serverName, "")
}

// BuildRelayClientProfileWithPeer includes BFT metadata for Local provisioning.
func BuildRelayClientProfileWithPeer(accountID int64, listenPort uint16, serverName string) (RelayClientProfile, error) {
	return buildRelayClientProfile(accountID, listenPort, serverName, filepath.Join(localExitDir, "peers.json"))
}

func buildRelayClientProfile(accountID int64, listenPort uint16, serverName, peersPath string) (RelayClientProfile, error) {
	hysteria2ConfigApplyMutex.Lock()
	defer hysteria2ConfigApplyMutex.Unlock()
	account, accountErr := dao.GetAccount("id = ? and role = ? and deleted = 0", accountID, "user")
	config, configErr := GetHysteria2Config()
	if accountErr != nil {
		return RelayClientProfile{}, errors.New("active relay account not found")
	}
	if configErr != nil {
		return RelayClientProfile{}, configErr
	}

	for _, entry := range config.Outbounds {
		if isUDPRelay(entry) && entry.Name != nil && strings.EqualFold(*entry.Name, AccountOutbound(account)) && entry.UDPRelay != nil && entry.UDPRelay.Host != "" {
			if err := validateUDPRelayKernel(config, util.GetHysteria2BinPath()); err != nil {
				return RelayClientProfile{}, err
			}
		}
	}
	profile, err := relayClientProfile(config, account, listenPort, serverName)
	if err != nil {
		return RelayClientProfile{}, err
	}
	if peersPath != "" {
		if err := profile.includeAssignedPeer(config, AccountOutbound(account), peersPath); err != nil {
			return RelayClientProfile{}, err
		}
	}
	node, err := subscriptionNodeForAccount(account)
	if err != nil {
		return RelayClientProfile{}, err
	}
	profile.Outbounds[0].Server = node.Address
	if profile.Outbounds[0].TLS.ServerName == "" {
		profile.Outbounds[0].TLS.ServerName = node.Address
	}
	return profile, nil
}

func (profile *RelayClientProfile) includeAssignedPeer(config bo.Hysteria2ServerConfig, binding, path string) error {
	for _, entry := range config.Outbounds {
		if !localExitOutboundMatches(entry, binding) {
			continue
		}
		peers, err := localexit.LoadPeers(path)
		if err != nil {
			return err
		}
		for _, peer := range peers {
			if !strings.EqualFold(peer.ID, binding) || peer.Disabled {
				continue
			}
			if addr, err := netip.ParseAddr(peer.TunnelIPv4); err == nil && addr.Is4() {
				profile.BFTPeer = &relayClientPeer{TunnelIPv4: addr.String()}
				return nil
			}
		}
		return errors.New("assigned local Exit Peer IPv4 is unavailable")
	}
	return nil
}

func relayClientProfile(config bo.Hysteria2ServerConfig, account entity.Account, listenPort uint16, serverName string) (RelayClientProfile, error) {
	var profile RelayClientProfile
	if listenPort == 0 {
		return profile, errors.New("a local UDP port is required")
	}
	if account.ConPass == nil || *account.ConPass == "" {
		return profile, errors.New("account has no connection credential")
	}
	if config.DisableUDP != nil && *config.DisableUDP {
		return profile, errors.New("UDP is disabled in transport settings")
	}
	var relay *bo.ServerConfigOutboundEntry
	binding := AccountOutbound(account)
	for i := range config.Outbounds {
		entry := &config.Outbounds[i]
		if isUDPRelay(*entry) && entry.Name != nil && strings.EqualFold(*entry.Name, binding) {
			relay = entry
			break
		}
	}
	if relay == nil || validateOutboundEntry(*relay) != nil {
		return profile, errors.New("account must be bound to a valid fixed UDP relay")
	}
	if config.Listen == nil {
		return profile, errors.New("transport UDP listen port is not configured")
	}
	port, err := strconv.ParseUint(hysteria2ListenPort(*config.Listen), 10, 16)
	if err != nil || port == 0 {
		return profile, errors.New("transport UDP listen port is invalid")
	}
	serverName = strings.TrimSpace(serverName)
	if serverName == "" && config.ACME != nil && len(config.ACME.Domains) > 0 {
		serverName = config.ACME.Domains[0]
	}
	if serverName != "" && validateServerHost(serverName) != nil {
		return profile, errors.New("TLS server name must be a valid host")
	}

	output := relayClientOutput{
		Type: "hysteria2", ServerPort: uint16(port), Password: *account.ConPass, Network: "udp",
		TLS: relayClientTLS{Enabled: true, ServerName: serverName},
	}
	if config.Obfs != nil && config.Obfs.Type != nil && *config.Obfs.Type != "" {
		if *config.Obfs.Type != "salamander" || config.Obfs.Salamander == nil ||
			config.Obfs.Salamander.Password == nil || *config.Obfs.Salamander.Password == "" {
			return profile, errors.New("transport obfuscation mode is not supported by the BFT Local profile")
		}
		output.Obfs = &relayClientObfs{Type: "salamander", Password: *config.Obfs.Salamander.Password}
	}

	// A domain or mapped Exit is never a Local destination.
	target := relay.UDPRelay.Addr
	if relay.UDPRelay.ClientAddr != "" {
		target = relay.UDPRelay.ClientAddr
	}
	endpoint, err := netip.ParseAddrPort(target)
	if err != nil {
		return profile, errors.New("fixed UDP relay endpoint is invalid")
	}
	profile.Inbounds = []relayClientInput{{
		Type: "direct", Listen: "127.0.0.1", ListenPort: listenPort, Network: "udp",
		OverrideAddress: endpoint.Addr().String(), OverridePort: endpoint.Port(),
	}}
	profile.Outbounds = []relayClientOutput{output}
	return profile, nil
}
