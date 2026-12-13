package upgrade

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"h-ui/deploy"
)

func TestLocalExitSnapshotRecovery(t *testing.T) {
	for _, state := range []string{"active", "inactive"} {
		t.Run(state, func(t *testing.T) {
			f := newUpgradeFixture(t, "")
			dir := filepath.Join(filepath.Dir(f.opts.StateDir), "bft-relay-exit")
			unit := filepath.Join(filepath.Dir(f.opts.SystemdUnitPath), deploy.ExitService)
			if err := os.Mkdir(dir, 0700); err != nil {
				t.Fatal(err)
			}
			files := map[string]string{unit: deploy.LocalExitUnit, filepath.Join(dir, "peers.json"): "previous peers", filepath.Join(dir, "settings.json"): "previous settings", filepath.Join(dir, "wireguard.key"): "test-only"}
			for p, v := range files {
				if err := os.WriteFile(p, []byte(v), 0644); err != nil {
					t.Fatal(err)
				}
			}
			original := f.deps.Command
			action := ""
			f.deps.Command = func(name string, args ...string) ([]byte, error) {
				if args[len(args)-1] == deploy.ExitService {
					switch args[0] {
					case "show":
						return []byte("FragmentPath=" + unit + "\nNeedDaemonReload=no\nActiveState=" + state), nil
					case "is-active":
						if state == "inactive" {
							return []byte(state), errors.New("inactive")
						}
						return []byte(state), nil
					default:
						action = args[0]
						return nil, nil
					}
				}
				return original(name, args...)
			}
			snap, err := createSnapshot(f.opts, f.opts.Version, f.deps)
			if err != nil {
				t.Fatal(err)
			}
			for p := range files {
				info, err := os.Stat(snap.Files[p])
				if err != nil || (p != unit && info.Mode().Perm() != 0600) {
					t.Fatalf("backup mode %s", p)
				}
				if err := os.WriteFile(p, []byte("candidate"), 0600); err != nil {
					t.Fatal(err)
				}
			}
			binary := filepath.Join(f.opts.InstallDir, "h-ui")
			if err := rollback(binary+".previous", binary, false, snap, f.opts, f.deps); err != nil {
				t.Fatal(err)
			}
			if state == "active" && action != "reload-or-restart" || state == "inactive" && action != "stop" {
				t.Fatal(action)
			}
			for p, v := range files {
				b, err := os.ReadFile(p)
				if err != nil || string(b) != v {
					t.Fatalf("incorrect restore %s", p)
				}
			}
			if err := os.WriteFile(unit, []byte("unrelated"), 0644); err != nil {
				t.Fatal(err)
			}
			if _, err := createSnapshot(f.opts, "different", f.deps); err == nil || !strings.Contains(err.Error(), "customized") {
				t.Fatal(err)
			}
		})
	}
}
