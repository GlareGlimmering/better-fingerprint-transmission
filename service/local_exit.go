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
	Ready  bool             `json:"ready"`
	Reason string           `json:"reason,omitempty"`
	Peers  []localexit.Peer `json:"peers"`
	KeySet bool             `json:"keySet"`
	Target string           `json:"target,omitempty"`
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
	_, err := readLocalExitSettings()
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
	}
	list.KeySet, list.Target = true, localExitTarget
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
		if draft == nil {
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
			var peer localexit.Peer
			next, peer, err = localexit.EditPeer(peers, previous, *draft, pool, settings.PublicKey)
			if err != nil {
				return err
			}
			if previous == "" {
				name, kind := peer.ID, "udpRelay"
				config.Outbounds = append(config.Outbounds, bo.ServerConfigOutboundEntry{
					Name: &name, Type: &kind,
					UDPRelay: &bo.ServerConfigOutboundUDPRelay{Addr: localExitAddress, ClientAddr: localExitTarget},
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
		return applyLocalExitPeerChange(path, peers, next, func() error {
			if err := localExitSystemctl("reload"); err != nil {
				return fmt.Errorf("reload local BFT Exit: %w", err)
			}
			return localExitSystemctl("is-active", "--quiet")
		}, apply)
	})
}

func localExitOutboundMatches(e bo.ServerConfigOutboundEntry, id string) bool {
	return isUDPRelay(e) && e.Name != nil && strings.EqualFold(*e.Name, id) &&
		e.UDPRelay != nil && e.UDPRelay.Addr == localExitAddress && e.UDPRelay.ClientAddr == localExitTarget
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

func LocalExitPublicKey() (string, error) {
	hysteria2ConfigApplyMutex.Lock()
	defer hysteria2ConfigApplyMutex.Unlock()
	return readLocalExitPublicKey()
}

func readLocalExitPublicKey() (string, error) {
	data, err := os.ReadFile(filepath.Join(localExitDir, localexit.PrivateKeyFile))
	if err != nil {
		return "", errors.New("the local Exit WireGuard key is unavailable")
	}
	return localexit.PublicKey(data)
}

func RotateLocalExitKey() error {
	hysteria2ConfigApplyMutex.Lock()
	defer hysteria2ConfigApplyMutex.Unlock()
	if localExitSystemctl("is-active", "--quiet") != nil {
		return errors.New("the local BFT Exit service is stopped")
	}
	path := filepath.Join(localExitDir, localexit.PrivateKeyFile)
	old, err := os.ReadFile(path)
	if err != nil {
		return errors.New("the local Exit WireGuard key is unavailable")
	}
	next, err := localexit.GeneratePrivateKey()
	if err != nil {
		return err
	}
	return rotateLocalExitKey(path, old, next, func() error {
		if err := localExitSystemctl("reload"); err != nil {
			return fmt.Errorf("reload local BFT Exit after key change: %w", err)
		}
		return localExitSystemctl("is-active", "--quiet")
	})
}

func rotateLocalExitKey(path string, old, next []byte, reload func() error) error {
	if err := atomicWriteFile(path, next, 0600); err != nil {
		return err
	}
	applyErr := reload()
	if applyErr == nil {
		return nil
	}
	if err := atomicWriteFile(path, old, 0600); err != nil {
		return errors.Join(applyErr, fmt.Errorf("restore previous local Exit key: %w", err))
	}
	if err := reload(); err != nil {
		return errors.Join(applyErr, fmt.Errorf("restore local Exit runtime: %w", err))
	}
	return fmt.Errorf("%w; previous local Exit key restored", applyErr)
}
