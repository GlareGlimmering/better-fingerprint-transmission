package localexit

import (
	"crypto/ecdh"
	"crypto/rand"
	"encoding/base64"
	"errors"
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
