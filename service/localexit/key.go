package localexit

import (
	"crypto/ecdh"
	"crypto/rand"
	"encoding/base64"
	"errors"
	"fmt"
	"strconv"
	"strings"
)

const PrivateKeyFile = "wireguard.key"

func PublicKey(private []byte) (string, error) {
	raw, err := base64.StdEncoding.Strict().DecodeString(strings.TrimSpace(string(private)))
	key, keyErr := ecdh.X25519().NewPrivateKey(raw)
	if err != nil || keyErr != nil {
		return "", errors.New("invalid local Exit WireGuard private key")
	}
	return base64.StdEncoding.EncodeToString(key.PublicKey().Bytes()), nil
}

func GeneratePrivateKey() ([]byte, error) {
	key, err := ecdh.X25519().GenerateKey(rand.Reader)
	if err != nil {
		return nil, err
	}
	raw := key.Bytes()
	raw[0] &= 248
	raw[31] = (raw[31] & 127) | 64
	return []byte(base64.StdEncoding.EncodeToString(raw) + "\n"), nil
}

// Slot zero is the legacy shared interface, kept until explicit rotation.
const MaxSlot = 128

func (p Peer) Endpoint() string { return fmt.Sprintf("127.0.0.1:%d", Port+p.slot) }
func (p Peer) device() string {
	if p.slot == 0 {
		return Device
	}
	return "bft-ex-" + strconv.Itoa(p.slot)
}
func (p Peer) Setup(master []byte) (string, error) {
	if p.slot != 0 {
		master = []byte(p.secret)
	}
	key, err := PublicKey(master)
	if err != nil {
		return "", err
	}
	if !netipAddr(p.TunnelIPv4).Is4() {
		return "", errors.New("invalid Peer tunnel IPv4")
	}
	return key + ":" + p.TunnelIPv4, nil
}

func (p *Peer) NewIdentity(peers []Peer) error {
	key, err := GeneratePrivateKey()
	if err != nil {
		return err
	}
	if p.slot == 0 {
		used := map[int]bool{}
		for _, other := range peers {
			used[other.slot] = true
		}
		for i := 1; i <= MaxSlot; i++ {
			if !used[i] {
				p.slot = i
				break
			}
		}
		if p.slot == 0 {
			return errors.New("no free local Exit slot")
		}
	}
	p.secret = strings.TrimSpace(string(key))
	return nil
}

func (p Peer) ApplyIdentity() error {
	if p.slot == 0 || p.Disabled {
		return errors.New("cannot rotate inactive or shared interface")
	}
	owned, err := ownedLinks()
	if err != nil || !owned[p.device()] {
		return errors.New("local Exit interface is not managed")
	}
	_, err = networkCommand(p.secret+"\n", "wg", "set", p.device(), "private-key", "/dev/stdin")
	if err != nil {
		return err
	}
	pub, err := PublicKey([]byte(p.secret))
	if err != nil {
		return err
	}
	actual, err := networkCommand("", "wg", "show", p.device(), "public-key")
	if err != nil || strings.TrimSpace(string(actual)) != pub {
		return errors.New("could not verify local Exit identity")
	}
	return nil
}
