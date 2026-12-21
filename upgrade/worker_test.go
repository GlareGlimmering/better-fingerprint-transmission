package upgrade

import (
	"os"
	"path/filepath"
	"testing"
)

func TestFinishInterruptedSystemdJob(t *testing.T) {
	for _, phase := range []string{"prepared", "activating-panel", "activating-pair", "success", "rolled-back"} {
		t.Run(phase, func(t *testing.T) {
			f := newUpgradeFixture(t, healthyPanel(t, func() int { return 200 }).URL)
			opts := f.opts
			opts.jobDir = t.TempDir()
			lock := filepath.Join(opts.InstallDir, ".migrate-v1.lock")
			must := func(err error) {
				t.Helper()
				if err != nil {
					t.Fatal(err)
				}
			}
			must(os.Symlink(opts.jobDir, lock))
			if unlock, err := lockUpgrade(opts.InstallDir); err == nil {
				unlock()
				t.Fatal("legacy lock allowed concurrent upgrade")
			}
			db := filepath.Join(opts.DataDir, "data", "h_ui.db")
			must(os.MkdirAll(filepath.Dir(db), 0700))
			must(os.WriteFile(db, []byte("initial"), 0600))
			snap, err := createSnapshot(opts, newVersion, f.deps)
			must(err)
			must(armRecovery(opts, snap, true))
			must(os.WriteFile(db, []byte("final shutdown write"), 0600))
			expectedDB, expectedBinary, starts := "final shutdown write", "old-binary", 1
			binary := filepath.Join(opts.InstallDir, "h-ui")
			if phase != "prepared" {
				must(refreshStoppedDB(db, snap, f.deps))
				must(writeUpgradeRecord(snap.Dir, oldVersion, newVersion, phase, f.deps.Now()))
				must(os.WriteFile(db, []byte("live"), 0600))
				must(os.WriteFile(binary, []byte("live"), 0755))
				if phase == "success" || phase == "rolled-back" {
					expectedDB, expectedBinary, starts = "live", "live", 0
				}
			}
			must(finishJob(opts, f.deps))
			must(finishJob(opts, f.deps))
			if _, err := os.Lstat(lock); !os.IsNotExist(err) {
				t.Fatal("stale lock")
			}
			for path, want := range map[string]string{db: expectedDB, binary: expectedBinary} {
				b, err := os.ReadFile(path)
				must(err)
				if string(b) != want {
					t.Fatalf("%s = %q want %q", path, b, want)
				}
			}
			if f.startCall != starts {
				t.Fatalf("starts=%d want %d", f.startCall, starts)
			}
		})
	}
}

func TestJobPreservesForeignAndUnrecoverableLocks(t *testing.T) {
	f := newUpgradeFixture(t, "")
	opts := f.opts
	opts.jobDir = t.TempDir()
	lock := filepath.Join(opts.InstallDir, ".migrate-v1.lock")
	if err := os.Symlink(opts.jobDir, lock); err != nil {
		t.Fatal(err)
	}
	other := opts
	other.jobDir = t.TempDir()
	if err := finishJob(other, f.deps); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(opts.jobDir, "checkpoint.json"), []byte("{"), 0600); err != nil {
		t.Fatal(err)
	}
	if finishJob(opts, f.deps) == nil {
		t.Fatal("accepted corrupt state")
	}
	if owner, err := os.Readlink(lock); err != nil || owner != opts.jobDir {
		t.Fatal("lost lock")
	}
}
