package localexit

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strings"
)

const nftConfig = "/etc/nftables.conf"
const managedInclude = hostInclude + " # managed by bft-relay-exit"
const ruleOwner = "bft-relay-exit:peer-forward"

var emptyForward = regexp.MustCompile(`(?s)\bchain\s+forward\s*\{\s*type\s+filter\s+hook\s+forward\s+priority\s+(?:filter|0)\s*;\s*policy\s+drop\s*;\s*\}`)

// Only adopt the empty default-drop chain. Never insert above site rules.
func inspectForward(data []byte) (bool, string, error) {
	type item struct {
		Family, Table, Name, Hook, Policy, Chain, Comment string
		Handle                                            int
	}
	var doc struct{ Nftables []struct{ Chain, Rule *item } }
	if err := json.Unmarshal(data, &doc); err != nil {
		return false, "", err
	}
	drop, custom := false, false
	var remove strings.Builder
	for _, entry := range doc.Nftables {
		if c := entry.Chain; c != nil && c.Hook == "forward" && (c.Family == "ip" || c.Family == "inet") && c.Policy == "drop" {
			if c.Family != "inet" || c.Table != "filter" || c.Name != "forward" {
				return false, "", fmt.Errorf("host forward policy drops traffic in %s %s %s; configure explicit local Exit integration", c.Family, c.Table, c.Name)
			}
			drop = true
		}
		if r := entry.Rule; r != nil && r.Family == "inet" && r.Table == "filter" && r.Chain == "forward" {
			if r.Comment == ruleOwner && r.Handle > 0 {
				fmt.Fprintf(&remove, "delete rule inet filter forward handle %d\n", r.Handle)
			} else {
				custom = true
			}
		}
	}
	if drop && custom {
		return false, remove.String(), errors.New("custom inet filter forward policy: configure the documented local Exit set and jump")
	}
	return drop, remove.String(), nil
}

func forwardState() (bool, string, error) {
	data, err := networkCommand("", "nft", "-j", "list", "ruleset")
	if err != nil {
		return false, "", err
	}
	return inspectForward(data)
}

func peerForwardRules(wan string, peers []Peer) string {
	var b strings.Builder
	for _, peer := range peers {
		if peer.Disabled {
			continue
		}
		ips := "{ " + strings.Join(append([]string{peer.TunnelIPv4}, peer.Sources...), ", ") + " }"
		fmt.Fprintf(&b, "add rule inet filter forward iifname %q oifname %q ip saddr %s counter accept comment %q\n", peer.device(), wan, ips, ruleOwner)
		fmt.Fprintf(&b, "add rule inet filter forward iifname %q oifname %q ip daddr %s ct state established,related counter accept comment %q\n", wan, peer.device(), ips, ruleOwner)
	}
	return b.String()
}

// A trailing wildcard is harmless before the oneshot starts and after it stops.
func configureHost(check bool) error {
	delegated, err := hostIntegration()
	if err != nil || delegated {
		return err
	}
	drop, _, err := forwardState()
	if err != nil {
		return err
	}
	cfg, err := os.ReadFile(nftConfig)
	if os.IsNotExist(err) && !drop {
		return nil
	}
	if err != nil {
		return err
	}
	if !bytes.Contains(cfg, []byte("flush ruleset")) {
		if drop {
			return errors.New("host policy needs explicit local Exit forwarding integration")
		}
		return nil
	}
	if drop && !emptyForward.Match(cfg) {
		return errors.New("runtime and persistent forward policies do not match; review /etc/nftables.conf")
	}
	if bytes.Contains(cfg, []byte(managedInclude)) {
		return nil
	}
	updated := append(bytes.Clone(cfg), []byte("\n"+managedInclude+"\n")...)
	if _, err = networkCommand(string(updated), "nft", "-c", "-f", "-"); err != nil {
		return err
	}
	if check {
		return nil
	}
	return replaceConfig(nftConfig, cfg, updated)
}

func RemoveHostInclude(path string) error {
	data, err := os.ReadFile(path)
	if os.IsNotExist(err) {
		return nil
	}
	if err != nil {
		return err
	}
	updated := bytes.Replace(data, []byte("\n"+managedInclude+"\n"), []byte{}, 1)
	if bytes.Equal(data, updated) {
		return nil
	}
	return replaceConfig(path, data, updated)
}

func replaceConfig(path string, before, after []byte) error {
	info, err := os.Lstat(path)
	if err != nil || !info.Mode().IsRegular() {
		return errors.New("refusing to replace nonstandard nftables configuration")
	}
	f, err := os.CreateTemp(filepath.Dir(path), ".bft-nft-*")
	if err != nil {
		return err
	}
	defer os.Remove(f.Name())
	_, err = f.Write(after)
	if err = errors.Join(err, f.Chmod(info.Mode().Perm()), f.Sync(), f.Close()); err != nil {
		return err
	}
	original, err := os.ReadFile(path)
	if err != nil || !bytes.Equal(original, before) {
		return errors.New("nftables configuration changed during setup")
	}
	return os.Rename(f.Name(), path)
}
