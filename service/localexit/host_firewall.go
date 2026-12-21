package localexit

import (
	"errors"
	"fmt"
	"os"
	"strings"
)

// The host administrator owns the forward policy and jump. Only the named
// interface set below is delegated to Exit via an explicit nftables include.
const (
	hostInclude  = `include "/run/bft-relay-exit/*.nft"`
	runtimeRules = "/run/bft-relay-exit/active.nft"
	hostSet      = "inet filter bft_relay_devices"
)

func hostIntegration() (bool, error) {
	config, err := os.ReadFile("/etc/nftables.conf")
	if os.IsNotExist(err) {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	for _, line := range strings.Split(string(config), "\n") {
		if strings.TrimSpace(line) == hostInclude {
			return true, nil
		}
	}
	return false, nil
}

func deviceNames(peers []Peer) string {
	names := []string{fmt.Sprintf("%q", Device)}
	for _, peer := range peers {
		if peer.slot != 0 && !peer.Disabled {
			names = append(names, fmt.Sprintf("%q", peer.device()))
		}
	}
	return "{ " + strings.Join(names, ", ") + " }"
}

// RefreshPeerAccess changes only the filter. Recreating WireGuard interfaces
// would discard live handshakes for every peer on an SSH permission edit.
func RefreshPeerAccess() error {
	link, owned, err := detectResources()
	if err != nil {
		return err
	}
	if !link || !owned {
		return errors.New("local Exit is not active")
	}
	settings, _, peers, _, err := loadNetwork()
	if err != nil {
		return err
	}
	ssh := sshExceptions(peers)
	return installFirewall(settings.WAN, true, peers, ssh)
}

func applyFirewall(wan string, existing bool, peers []Peer) error {
	return installFirewall(wan, existing, peers, sshExceptions(peers))
}
func installFirewall(wan string, existing bool, peers []Peer, ssh string) error {
	live := firewall(wan, existing, peers, ssh)
	enabled, err := hostIntegration()
	if err != nil {
		return err
	}
	var remove, members string
	if enabled {
		remove = "flush set " + hostSet + "\n"
		members = "add element " + hostSet + " " + deviceNames(peers) + "\n"
	} else {
		cfg, e := os.ReadFile(nftConfig)
		if e != nil && !os.IsNotExist(e) {
			return e
		}
		if !strings.Contains(string(cfg), managedInclude) {
			_, err = networkCommand(live, "nft", "-f", "-")
			return err
		}
		drop, del, e := forwardState()
		if e != nil {
			return e
		}
		remove = del
		if drop {
			members = peerForwardRules(wan, peers)
		}
	}
	// Boot starts with an empty host set. A later nftables reload consumes
	// the same policy and membership as the running service in one transaction.
	f, err := os.CreateTemp("/run/bft-relay-exit", ".rules-*")
	if err != nil {
		return err
	}
	defer os.Remove(f.Name())
	_, err = f.WriteString(firewall(wan, false, peers, ssh) + members)
	if err = errors.Join(err, f.Close()); err != nil {
		return err
	}
	if _, err = networkCommand(live+remove+members, "nft", "-f", "-"); err != nil {
		return err
	}
	return os.Rename(f.Name(), runtimeRules)
}

func clearHostFirewall() error {
	enabled, err := hostIntegration()
	if err != nil {
		return err
	}
	if err = os.Remove(runtimeRules); err != nil && !os.IsNotExist(err) {
		return err
	}
	if !enabled {
		_, del, e := forwardState()
		if del == "" {
			return nil
		}
		if _, err = networkCommand(del, "nft", "-f", "-"); err != nil {
			return errors.Join(e, err)
		}
		return nil
	}
	_, err = networkCommand("flush set "+hostSet+"\n", "nft", "-f", "-")
	return err
}
