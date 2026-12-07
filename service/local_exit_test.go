package service

import (
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"h-ui/service/localexit"
)

func TestLocalExitPeerChangeRestoresOldState(t *testing.T) {
	for _, stage := range []string{"reload", "routes", "restore"} {
		t.Run(stage, func(t *testing.T) {
			path := filepath.Join(t.TempDir(), "peers.json")
			old := []localexit.Peer{{ID: "previous"}}
			next := []localexit.Peer{{ID: "candidate"}}
			if err := localexit.SavePeers(path, old); err != nil {
				t.Fatal(err)
			}
			var observed []string
			reload := func() error {
				loaded, err := localexit.LoadPeers(path)
				if err != nil {
					t.Fatal(err)
				}
				observed = append(observed, loaded[0].ID)
				if stage == "reload" && len(observed) == 1 || stage == "restore" && len(observed) == 2 {
					return errors.New("injected Exit reload failure")
				}
				return nil
			}
			apply := func() error {
				if stage == "reload" {
					t.Fatal("applied routes after Exit reload failed")
				}
				return errors.New("injected Relay apply failure")
			}
			err := applyLocalExitPeerChange(path, old, next, reload, apply)
			if err == nil || !slices.Equal(observed, []string{"candidate", "previous"}) {
				t.Fatalf("rollback did not restore previous peers: %v %v", err, observed)
			}
			if stage == "restore" && !strings.Contains(err.Error(), "restore local Exit runtime") {
				t.Fatalf("rollback error was lost: %v", err)
			}
		})
	}
}

func TestRotateLocalExitKeyRestoresPreviousIdentity(t *testing.T) {
	path := filepath.Join(t.TempDir(), localexit.PrivateKeyFile)
	old, err := localexit.GeneratePrivateKey()
	if err != nil {
		t.Fatal(err)
	}
	next, err := localexit.GeneratePrivateKey()
	if err != nil {
		t.Fatal(err)
	}
	previous, err := localexit.PublicKey(old)
	if err != nil {
		t.Fatal(err)
	}
	candidate, err := localexit.PublicKey(next)
	if err != nil || candidate == previous {
		t.Fatal("new WireGuard identity was not generated", err)
	}
	if err := os.WriteFile(path, old, 0600); err != nil {
		t.Fatal(err)
	}
	var observed []string
	err = rotateLocalExitKey(path, old, next, func() error {
		data, err := os.ReadFile(path)
		if err != nil {
			return err
		}
		key, err := localexit.PublicKey(data)
		if err != nil {
			return err
		}
		observed = append(observed, key)
		if len(observed) == 1 {
			return errors.New("injected reload failure")
		}
		return nil
	})
	if err == nil || !slices.Equal(observed, []string{candidate, previous}) {
		t.Fatalf("rotation rollback did not reload the previous identity: %v", err)
	}
	if err := rotateLocalExitKey(path, old, next, func() error { return nil }); err != nil {
		t.Fatal(err)
	}
	info, err := os.Stat(path)
	if err != nil || info.Mode().Perm() != 0600 {
		t.Fatal("rotated key permissions changed", err)
	}
}
