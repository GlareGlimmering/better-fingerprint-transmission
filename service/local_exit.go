package service

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/netip"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"h-ui/dao"
	"h-ui/model/bo"
	"h-ui/service/localexit"
	"h-ui/util"
)

const (
	localExitDir    = localexit.StateDir
	localExitUnit   = "bft-relay-exit.service"
	localExitTarget = "198.18.0.1:9000"
)

var localExitAddress = fmt.Sprintf("127.0.0.1:%d", localexit.Port)

type LocalExitInventory struct {
	LegacyIDs []string            `json:"legacyIDs,omitempty"`
	Bindings  map[string][]string `json:"bindings"`
	Ready     bool                `json:"ready"`
	Reason    string              `json:"reason,omitempty"`
	Peers     []localexit.Peer    `json:"peers"`
	KeySet    bool                `json:"keySet"`
	Targets   map[string]string   `json:"targets"`
	Tunnel    string              `json:"tunnel"`
}

type localExitSettings struct {
	PublicKey string `json:"publicKey"`
	Tunnel    string `json:"tunnel"`
}

func localExitSystemctl(args ...string) error {
	ctx, cancel := context.WithTimeout(context.Background(), 100*time.Second)
	defer cancel()
	_, err := exec.CommandContext(ctx, "systemctl", append(args, localExitUnit)...).CombinedOutput()
	if ctx.Err() != nil {
		return ctx.Err()
	}
	return err
}

func readLocalExitSettings() (localExitSettings, error) {
	var settings localExitSettings
	data, err := os.ReadFile(filepath.Join(localExitDir, "settings.json"))
	if err != nil {
		return settings, errors.New("the local BFT Exit service has not been configured")
	}
	if json.Unmarshal(data, &settings) != nil {
		return settings, errors.New("the local BFT Exit service settings are invalid")
	}
	settings.PublicKey, err = readLocalExitPublicKey()
	return settings, err
}

func ListLocalExitPeers() (LocalExitInventory, error) {
	hysteria2ConfigApplyMutex.Lock()
	defer hysteria2ConfigApplyMutex.Unlock()
	list := LocalExitInventory{Peers: []localexit.Peer{}}
	settings, err := readLocalExitSettings()
	if err != nil {
		list.Reason = err.Error()
		return list, nil
	}
	peers, err := localexit.LoadPeers(filepath.Join(localExitDir, "peers.json"))
	if err != nil {
		return list, err
	}
	if peers != nil {
		list.Peers = peers
		for i, p := range peers {
			list.Peers[i].PublicKey = ""
			if p.Endpoint() == localExitAddress {
				list.LegacyIDs = append(list.LegacyIDs, p.ID)
			}
		}
		list.Bindings, err = routeBindings()
		if err != nil {
			return list, err
		}
	}
	list.KeySet, list.Tunnel = true, settings.Tunnel
	list.Targets = map[string]string{}
	config, err := GetHysteria2Config()
	if err != nil {
		return list, err
	}
	for _, entry := range config.Outbounds {
		if entry.Name != nil && localExitOutboundMatches(entry, *entry.Name) {
			list.Targets[*entry.Name] = entry.UDPRelay.ClientAddr
		}
	}
	caps := readUDPRelayCapabilities(util.GetHysteria2BinPath())
	if caps.UDPRelay != 1 || caps.UDPRelayClientAddr != 1 {
		list.Reason = "the installed Core does not support local Exit mapping"
	} else if localExitSystemctl("is-active", "--quiet") != nil {
		list.Reason = "the local BFT Exit service is stopped"
	} else {
		list.Ready = true
	}
	return list, nil
}

func ChangeLocalExitPeer(previous string, draft *localexit.PeerDraft) error {
	return changeLocalExitPeer(previous, draft, false)
}

func changeLocalExitPeer(previous string, draft *localexit.PeerDraft, rotate bool) error {
	return runHysteria2Lifecycle(func() error {
		hysteria2ConfigApplyMutex.Lock()
		defer hysteria2ConfigApplyMutex.Unlock()
		settings, err := readLocalExitSettings()
		if err != nil {
			return err
		}
		pool, err := netip.ParsePrefix(settings.Tunnel)
		if err != nil {
			return errors.New("invalid local BFT Exit tunnel pool")
		}
		caps := readUDPRelayCapabilities(util.GetHysteria2BinPath())
		if caps.UDPRelay != 1 || caps.UDPRelayClientAddr != 1 {
			return errors.New("the installed Core does not support local Exit mapping")
		}
		if localExitSystemctl("is-active", "--quiet") != nil {
			return errors.New("the local BFT Exit service is stopped")
		}
		path := filepath.Join(localExitDir, "peers.json")
		peers, err := localexit.LoadPeers(path)
		if err != nil {
			return err
		}
		config, err := GetHysteria2Config()
		if err != nil {
			return err
		}
		var next []localexit.Peer
		if rotate {
			i := slices.IndexFunc(peers, func(p localexit.Peer) bool { return p.ID == previous })
			if i < 0 || peers[i].Disabled {
				return errors.New("Peer is missing or disabled")
			}
			next = slices.Clone(peers)
			if err := next[i].NewIdentity(peers); err != nil {
				return err
			}
			index := slices.IndexFunc(config.Outbounds, func(e bo.ServerConfigOutboundEntry) bool { return localExitOutboundMatches(e, previous) })
			if index < 0 || config.Outbounds[index].UDPRelay.Addr != peers[i].Endpoint() {
				return errors.New("Peer does not match the active route")
			}
			if next[i].Endpoint() == peers[i].Endpoint() {
				return changePeerIdentity(path, peers, next, i, localexit.Peer.ApplyIdentity)
			}
			config.Outbounds[index].UDPRelay.Addr = next[i].Endpoint()
		} else if draft == nil {
			index := slices.IndexFunc(peers, func(p localexit.Peer) bool { return p.ID == previous })
			if index < 0 {
				return errors.New("Peer no longer exists")
			}
			accounts, err := dao.ListAccount("role = ?", "user")
			if err != nil {
				return err
			}
			if OutboundInUse(previous, accounts) {
				return errors.New("this local Exit is still assigned to an account")
			}
			next = slices.Delete(slices.Clone(peers), index, index+1)
			config.Outbounds = slices.DeleteFunc(config.Outbounds, func(entry bo.ServerConfigOutboundEntry) bool {
				return localExitOutboundMatches(entry, previous)
			})
		} else {
			if previous != "" {
				for _, existing := range peers {
					if existing.ID == previous {
						draft.PublicKey = strings.TrimSpace(draft.PublicKey)
						if draft.PublicKey == "" {
							draft.PublicKey = existing.PublicKey
						} else if draft.PublicKey == existing.PublicKey {
							return errors.New("the new BFT Local public key must differ from the current key")
						}
					}
				}
			}
			if draft.AllowSSH && !localexit.HasSSHListener() {
				return errors.New("no verified IPv4 SSH listener found")
			}
			var peer localexit.Peer
			next, peer, err = localexit.EditPeer(peers, previous, *draft, pool, settings.PublicKey)
			if err != nil {
				return err
			}
			if previous == "" {
				name, kind := peer.ID, "udpRelay"
				target, err := allocateRelayTarget(config.Outbounds)
				if err != nil {
					return err
				}
				config.Outbounds = append(config.Outbounds, bo.ServerConfigOutboundEntry{
					Name: &name, Type: &kind,
					UDPRelay: &bo.ServerConfigOutboundUDPRelay{Addr: peer.Endpoint(), ClientAddr: target},
				})
			}
		}
		if _, err := outboundNames(config.Outbounds); err != nil {
			return err
		}
		apply := func() error {
			if previous != "" && draft != nil {
				return nil // The route ID and its two endpoints do not change.
			}
			return saveHysteria2OutboundChange(config)
		}
		if previous != "" && draft != nil && len(next) == len(peers) {
			for i, p := range peers {
				if p.ID == previous && p.AllowSSH != next[i].AllowSSH && slices.Equal(p.SmoothDownloads, next[i].SmoothDownloads) && p.PublicKey == next[i].PublicKey && p.TunnelIPv4 == next[i].TunnelIPv4 && slices.Equal(p.Sources, next[i].Sources) {
					// The rollback callback reads the restored inventory from disk.
					return applyLocalExitPeerChange(path, peers, next, localexit.RefreshPeerAccess, apply)
				}
			}
		}
		return applyLocalExitPeerChange(path, peers, next, func() error {
			if err := localExitSystemctl("reload"); err != nil {
				return fmt.Errorf("reload local BFT Exit: %w", err)
			}
			return localExitSystemctl("is-active", "--quiet")
		}, apply)
	})
}

func localExitOutboundMatches(e bo.ServerConfigOutboundEntry, id string) bool {
	if !isUDPRelay(e) || e.Name == nil || !strings.EqualFold(*e.Name, id) || e.UDPRelay == nil || e.UDPRelay.ClientAddr == "" {
		return false
	}
	if e.UDPRelay.Addr == localExitAddress {
		return true
	}
	addr, err := netip.ParseAddrPort(e.UDPRelay.Addr)
	return strings.HasPrefix(id, "local-") && err == nil && addr.Addr() == netip.MustParseAddr("127.0.0.1") && addr.Port() > localexit.Port && addr.Port() <= localexit.Port+localexit.MaxSlot
}

func applyLocalExitPeerChange(path string, old, next []localexit.Peer, reload, applyRoutes func() error) error {
	if err := localexit.SavePeers(path, next); err != nil {
		return err
	}
	err := reload()
	if err == nil {
		err = applyRoutes()
	}
	if err == nil {
		return nil
	}
	if restoreErr := localexit.SavePeers(path, old); restoreErr != nil {
		return errors.Join(err, fmt.Errorf("restore local Exit Peer inventory: %w", restoreErr))
	}
	if restoreErr := reload(); restoreErr != nil {
		return errors.Join(err, fmt.Errorf("restore local Exit runtime: %w", restoreErr))
	}
	return fmt.Errorf("%w; previous local Exit Peers restored", err)
}

func readLocalExitPublicKey() (string, error) {
	data, err := os.ReadFile(filepath.Join(localExitDir, localexit.PrivateKeyFile))
	if err != nil {
		return "", errors.New("the local Exit WireGuard key is unavailable")
	}
	return localexit.PublicKey(data)
}

func LocalExitSetup(id string) (string, error) {
	hysteria2ConfigApplyMutex.Lock()
	defer hysteria2ConfigApplyMutex.Unlock()
	peers, err := localexit.LoadPeers(filepath.Join(localExitDir, "peers.json"))
	if err != nil {
		return "", err
	}
	for _, peer := range peers {
		if peer.ID == id {
			master, err := os.ReadFile(filepath.Join(localExitDir, localexit.PrivateKeyFile))
			if err != nil {
				return "", err
			}
			return peer.Setup(master)
		}
	}
	return "", errors.New("Peer no longer exists")
}

func RotateLocalExitKey(id string) error {
	if id == "" {
		return errors.New("select a Peer to rotate")
	}
	return changeLocalExitPeer(id, nil, true)
}

func changePeerIdentity(path string, old, next []localexit.Peer, i int, apply func(localexit.Peer) error) error {
	if err := localexit.SavePeers(path, next); err != nil {
		return err
	}
	if err := apply(next[i]); err != nil {
		return errors.Join(err, localexit.SavePeers(path, old), apply(old[i]))
	}
	return nil
}
