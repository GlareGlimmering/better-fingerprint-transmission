package localexit

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
)

// Disk-only fields. Peer cannot serialize a private key into an API response.
type storedPeer struct {
	Peer
	Slot    int    `json:"slot,omitempty"`
	Private string `json:"exitPrivateKey,omitempty"`
}

const inventoryLimit = 256 * 1024

// LoadPeers treats an uninitialized state directory as an empty inventory.
// Invalid state is reported so the caller cannot replace it with an empty list.
func LoadPeers(path string) ([]Peer, error) {
	f, err := os.Open(path)
	if errors.Is(err, os.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	defer f.Close()
	data, err := io.ReadAll(io.LimitReader(f, inventoryLimit+1))
	if err != nil {
		return nil, err
	}
	if len(data) > inventoryLimit {
		return nil, errors.New("local Exit Peer inventory exceeds its size limit")
	}
	decoder := json.NewDecoder(bytes.NewReader(data))
	decoder.DisallowUnknownFields()
	var stored []storedPeer
	if err := decoder.Decode(&stored); err != nil {
		return nil, fmt.Errorf("decode local Exit Peer inventory: %w", err)
	}
	if decoder.Decode(new(any)) != io.EOF {
		return nil, errors.New("local Exit Peer inventory contains trailing data")
	}
	peers := make([]Peer, 0, len(stored))
	seen := map[int]bool{}
	ids := map[string]bool{}
	for _, record := range stored {
		p := record.Peer
		p.slot, p.secret = record.Slot, record.Private
		if p.ID == "" || ids[p.ID] || p.slot < 0 || p.slot > MaxSlot || seen[p.slot] || (p.slot == 0) != (p.secret == "") {
			return nil, errors.New("invalid or duplicate local Exit identity")
		}
		ids[p.ID] = true
		if p.slot != 0 {
			if _, err := PublicKey([]byte(p.secret)); err != nil {
				return nil, err
			}
			seen[p.slot] = true
		}
		peers = append(peers, p)
	}
	return peers, nil
}

// SavePeers atomically replaces the inventory in an existing private directory.
func SavePeers(path string, peers []Peer) error {
	stored := make([]storedPeer, 0, len(peers))
	for _, p := range peers {
		stored = append(stored, storedPeer{p, p.slot, p.secret})
	}
	data, err := json.Marshal(stored)
	if err != nil {
		return err
	}
	if len(data) > inventoryLimit {
		return errors.New("local Exit Peer inventory exceeds its size limit")
	}
	dir := filepath.Dir(path)
	f, err := os.CreateTemp(dir, ".peers-*")
	if err != nil {
		return err
	}
	defer os.Remove(f.Name())
	if _, err = f.Write(data); err == nil {
		err = f.Sync()
	}
	if closeErr := f.Close(); err != nil || closeErr != nil {
		return errors.Join(err, closeErr)
	}
	return os.Rename(f.Name(), path)
}
