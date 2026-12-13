package service

import (
	"errors"
	"path/filepath"
	"reflect"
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

func TestPeerRotationRestoresIdentity(t *testing.T) {
	path := filepath.Join(t.TempDir(), "peers.json")
	old := []localexit.Peer{{ID: "one", TunnelIPv4: "10.1.1.2"}, {ID: "two", TunnelIPv4: "10.1.1.3"}}
	for i := range old {
		if err := old[i].NewIdentity(old); err != nil {
			t.Fatal(err)
		}
	}
	next := slices.Clone(old)
	if err := next[0].NewIdentity(old); err != nil {
		t.Fatal(err)
	}
	var calls []string
	err := changePeerIdentity(path, old, next, 0, func(p localexit.Peer) error {
		setup, err := p.Setup(nil)
		if err != nil {
			t.Fatal(err)
		}
		calls = append(calls, setup)
		if len(calls) == 1 {
			return errors.New("injected")
		}
		return nil
	})
	if err == nil || len(calls) != 2 || calls[0] == calls[1] {
		t.Fatal("rollback not applied")
	}
	saved, err := localexit.LoadPeers(path)
	if err != nil || !reflect.DeepEqual(saved, old) {
		t.Fatal("previous keys not restored")
	}
}
