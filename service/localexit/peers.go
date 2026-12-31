package localexit

import (
	"crypto/ecdh"
	"crypto/rand"
	"encoding/base64"
	"encoding/hex"
	"errors"
	"fmt"
	"math/big"
	"net/netip"
	"slices"
	"strings"
	"unicode"
	"unicode/utf8"
)

const MaxSources = 32

type PeerDraft struct {
	SmoothDownloads []string `json:"smoothDownloads,omitempty"`
	AllowSSH        bool     `json:"allowSSH,omitempty"`
	RequestedIPv4   string   `json:"requestedIPv4,omitempty"`
	Name            string   `json:"name"`
	PublicKey       string   `json:"publicKey"`
	Sources         []string `json:"sources"`
}

type Peer struct {
	PeerDraft
	slot       int
	secret     string
	ID         string `json:"id"`
	TunnelIPv4 string `json:"tunnelIPv4"`
	Disabled   bool   `json:"disabled"`
}

// EditPeer returns a candidate inventory. Existing peers and the draft remain
// unchanged until the caller has applied and persisted the candidate.
func EditPeer(peers []Peer, previousID string, draft PeerDraft, tunnel netip.Prefix, exitKey string) ([]Peer, Peer, error) {
	var p Peer
	if !tunnel.IsValid() || !tunnel.Addr().Is4() || !tunnel.Addr().IsPrivate() ||
		tunnel.Bits() < 24 || tunnel.Bits() > 30 || !usableIPv4(tunnel, tunnel.Addr()) {
		return nil, p, errors.New("local Exit tunnel pool must be a usable private IPv4 address with a /24 through /30 prefix")
	}
	draft.Name = strings.TrimSpace(draft.Name)
	draft.PublicKey = strings.TrimSpace(draft.PublicKey)
	if utf8.RuneCountInString(draft.Name) > 48 || strings.ContainsFunc(draft.Name, unicode.IsControl) {
		return nil, p, errors.New("device name must be at most 48 characters with no control characters")
	}
	key, err := base64.StdEncoding.Strict().DecodeString(draft.PublicKey)
	if err != nil || len(key) != 32 || base64.StdEncoding.EncodeToString(key) != draft.PublicKey {
		return nil, p, errors.New("enter a valid BFT Local WireGuard public key")
	}
	if draft.PublicKey == exitKey {
		return nil, p, errors.New("enter the BFT Local public key rather than the Exit public key")
	}
	keyPair := ecdh.X25519()
	public, err := keyPair.NewPublicKey(key)
	if err != nil {
		return nil, p, errors.New("invalid WireGuard public key")
	}
	validationKey, err := keyPair.NewPrivateKey(make([]byte, 32))
	if err != nil {
		return nil, p, err
	}
	if _, err := validationKey.ECDH(public); err != nil {
		return nil, p, errors.New("invalid WireGuard public key")
	}
	if len(draft.Sources) > MaxSources {
		return nil, p, errors.New("a Peer can have at most 32 source addresses")
	}

	index := -1
	usedTunnel := make(map[netip.Addr]bool)
	usedSources := make(map[netip.Addr]bool)
	for i, existing := range peers {
		if previousID != "" && existing.ID == previousID {
			index, p = i, existing
			if existing.slot != 0 {
				own, err := PublicKey([]byte(existing.secret))
				if err != nil {
					return nil, p, err
				}
				if draft.PublicKey == own {
					return nil, p, errors.New("use the BFT Local public key, not the Exit public key")
				}
			}
			usedTunnel[netipAddr(existing.TunnelIPv4)] = true
			continue
		}
		if existing.PublicKey == draft.PublicKey {
			return nil, p, errors.New("this public key already belongs to a Peer; edit that Peer to add devices")
		}
		usedTunnel[netipAddr(existing.TunnelIPv4)] = true
		for _, source := range existing.Sources {
			if prefix, err := netip.ParsePrefix(source); err == nil {
				usedSources[prefix.Addr()] = true
			}
		}
	}
	if previousID != "" && index < 0 {
		return nil, p, errors.New("Peer no longer exists")
	}
	canonical := make([]string, 0, len(draft.Sources))
	for _, source := range draft.Sources {
		value := strings.TrimSpace(source)
		if !strings.Contains(value, "/") {
			value += "/32"
		}
		prefix, err := netip.ParsePrefix(value)
		if err != nil || !prefix.Addr().Is4() || !prefix.Addr().IsPrivate() || prefix.Bits() != 32 || tunnel.Contains(prefix.Addr()) {
			return nil, p, fmt.Errorf("each source must be a private IPv4 /32 outside the tunnel pool: %q", source)
		}
		if usedSources[prefix.Addr()] || usedTunnel[prefix.Addr()] {
			return nil, p, fmt.Errorf("source address %s is already registered", prefix)
		}
		usedSources[prefix.Addr()] = true
		canonical = append(canonical, prefix.String())
	}

	requested := strings.TrimSpace(draft.RequestedIPv4)
	draft.RequestedIPv4 = ""
	if requested != "" && requested != p.TunnelIPv4 {
		a := netipAddr(requested)
		if index < 0 || !usableIPv4(tunnel, a) || a == tunnel.Addr() || usedTunnel[a] || usedSources[a] {
			return nil, p, fmt.Errorf("choose an unused tunnel IPv4 in %s excluding gateway %s", tunnel.Masked(), tunnel.Addr())
		}
		p.TunnelIPv4 = requested
	}
	if index < 0 {
		if len(peers) >= 128 {
			return nil, p, errors.New("local Exit supports at most 128 Peers")
		}
		p.TunnelIPv4, err = randomTunnelIPv4(tunnel, usedTunnel, usedSources)
		if err != nil {
			return nil, p, err
		}
		var id [12]byte
		if _, err := rand.Read(id[:]); err != nil {
			return nil, p, fmt.Errorf("generate local Exit Peer ID: %w", err)
		}
		p.ID = "local-" + hex.EncodeToString(id[:])
		if err := p.NewIdentity(peers); err != nil {
			return nil, p, err
		}
	}
	if draft.Name == "" {
		draft.Name = "Peer " + p.TunnelIPv4
	}
	if len(draft.SmoothDownloads) > 0 && p.slot == 0 {
		return nil, p, errors.New("smooth downloads require a dedicated Peer interface")
	}
	selected := map[string]bool{}
	for _, src := range draft.SmoothDownloads {
		if !slices.Contains(canonical, src) || selected[src] {
			return nil, p, errors.New("select each download address once from this Peer")
		}
		selected[src] = true
	}
	draft.Sources = canonical
	p.PeerDraft = draft
	candidate := slices.Clone(peers)
	if index < 0 {
		candidate = append(candidate, p)
	} else {
		candidate[index] = p
	}
	return candidate, p, nil
}

func usableIPv4(pool netip.Prefix, addr netip.Addr) bool {
	return pool.Contains(addr) && pool.Masked().Addr() != addr && pool.Contains(addr.Next())
}

var privateTunnelRange = netip.MustParsePrefix("10.0.0.0/8")

func netipAddr(value string) netip.Addr {
	addr, _ := netip.ParseAddr(value)
	return addr
}

func randomTunnelIPv4(tunnel netip.Prefix, usedTunnel, usedSources map[netip.Addr]bool) (string, error) {
	var free []netip.Addr
	for a := tunnel.Masked().Addr().Next(); usableIPv4(tunnel, a); a = a.Next() {
		if a != tunnel.Addr() && !usedTunnel[a] && !usedSources[a] {
			free = append(free, a)
		}
	}
	if len(free) == 0 {
		return "", errors.New("local Exit tunnel pool exhausted")
	}
	i, err := rand.Int(rand.Reader, big.NewInt(int64(len(free))))
	if err != nil {
		return "", err
	}
	return free[i.Int64()].String(), nil
}
