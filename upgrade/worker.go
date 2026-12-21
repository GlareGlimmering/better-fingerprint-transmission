package upgrade

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strings"
)

// Only the verified, root-private staging directory crosses the session boundary.
// The worker and its recovery executable survive replacement of the live binary.
type activationPlan struct {
	Current, Target, HealthURL, KernelDigest string
	SourcePanel, SourceKernel                string
}

type checkpoint struct {
	Snapshot string
	Active   bool
}

func atomicRecord(path string, content []byte) error {
	tmp, err := os.CreateTemp(filepath.Dir(path), ".record-*")
	if err != nil {
		return err
	}
	defer os.Remove(tmp.Name())
	if _, err = tmp.Write(content); err == nil {
		err = tmp.Sync()
	}
	closeErr := tmp.Close()
	if err != nil {
		return err
	}
	if closeErr != nil {
		return closeErr
	}
	return os.Rename(tmp.Name(), path)
}

func refreshStoppedDB(database string, snap snapshot, deps Dependencies) error {
	dest := snap.Files[database]
	if dest == "" {
		return errors.New("missing SQLite snapshot")
	}
	stopped := filepath.Join(snap.Dir, "h_ui.db.stopped")
	if err := deps.BackupDatabase(database, stopped); err != nil {
		return fmt.Errorf("snapshot stopped SQLite database: %w", err)
	}
	if err := os.Chmod(stopped, 0600); err != nil {
		return err
	}
	return os.Rename(stopped, dest)
}

func armRecovery(opts Options, snap snapshot, active bool) error {
	if opts.jobDir == "" {
		return nil
	}
	data, _ := json.Marshal(checkpoint{snap.Dir, active})
	return atomicRecord(filepath.Join(opts.jobDir, "checkpoint.json"), data)
}

var stageName = regexp.MustCompile("^\\.upgrade-download-[0-9]+$")

func unitName(dir string) string {
	return "bft-upgrade-" + strings.TrimPrefix(filepath.Base(dir), ".upgrade-download-") + ".service"
}

func dispatchActivation(dir string, opts Options, digest string, source *migrationSourcePair, deps Dependencies, handedOff *bool) error {
	if filepath.Dir(dir) != DefaultOptions().InstallDir || !stageName.MatchString(filepath.Base(dir)) || digest == "" {
		return errors.New("systemd activation requires a verified pair and standard installation")
	}
	plan := activationPlan{Current: opts.CurrentVersion, Target: opts.Version, HealthURL: opts.HealthURL, KernelDigest: digest}
	if source != nil {
		plan.SourcePanel = source.panelSHA
		plan.SourceKernel = source.kernelSHA
	}
	content, _ := json.Marshal(plan)
	if err := atomicRecord(filepath.Join(dir, "plan.json"), content); err != nil {
		return err
	}
	worker := filepath.Join(dir, "worker")
	if err := copyFile("/proc/self/exe", worker, 0700); err != nil {
		return err
	}
	unit := unitName(dir)
	path := filepath.Join("/run/systemd/system", unit)
	body := fmt.Sprintf("[Unit]\nDescription=BFT upgrade %s\n[Service]\nType=oneshot\nWorkingDirectory=/usr/local/h-ui\nEnvironment=HUI_DATA=/usr/local/h-ui/\nUMask=0077\nTimeoutStartSec=20min\nTimeoutStopSec=10min\nExecStart=%s upgrade-worker activate\nExecStopPost=%s upgrade-worker recover\n", opts.Version, worker, worker)
	if err := os.MkdirAll(filepath.Dir(path), 0755); err != nil {
		return err
	}
	if err := atomicRecord(path, []byte(body)); err != nil {
		return err
	}
	if out, err := deps.Command("systemctl", "daemon-reload"); err != nil {
		os.Remove(path)
		return fmt.Errorf("load upgrade unit: %w: %s", err, out)
	}
	fmt.Fprintf(opts.Output, "Independent maintenance job: %s. Reconnect and check journalctl -u %s if SSH disconnects.\n", unit, unit)
	// A disconnected client cannot tell whether PID 1 accepted the request.
	// Only ExecStopPost may clean up once the job is submitted.
	*handedOff = true
	out, err := deps.Command("systemctl", "start", unit)
	if logs, e := deps.Command("journalctl", "--no-pager", "-u", unit, "-o", "cat", "-n", "30"); e == nil {
		fmt.Fprint(opts.Output, string(logs))
	}
	if err != nil {
		return fmt.Errorf("check journalctl -u %s for activation and recovery status: %w: %s", unit, err, out)
	}
	return nil
}

// RunWorker accepts no caller-supplied paths or shell fragments.
func RunWorker(ctx context.Context, action string) error {
	opts := DefaultOptions()
	deps := DefaultDependencies()
	exe, err := os.Executable()
	if err != nil {
		return err
	}
	dir := filepath.Dir(exe)
	if deps.EUID != 0 || filepath.Base(exe) != "worker" || filepath.Dir(dir) != opts.InstallDir || !stageName.MatchString(filepath.Base(dir)) || os.Getenv("INVOCATION_ID") == "" {
		return errors.New("requires an independent BFT systemd upgrade job")
	}
	opts.jobDir = dir
	lock := filepath.Join(opts.InstallDir, ".migrate-v1.lock")
	if action == "recover" {
		if err := finishJob(opts, deps); err != nil {
			return err
		}
		os.Remove(filepath.Join("/run/systemd/system", unitName(dir)))
		return os.RemoveAll(dir)
	}
	if action != "activate" {
		return errors.New("unknown upgrade worker action")
	}
	// Atomic owner identity. Legacy mkdir-based tools also see the held lock.
	if err := os.Symlink(dir, lock); err != nil {
		return fmt.Errorf("acquire upgrade lock: %w", err)
	}
	var p activationPlan
	if err := readRecord(filepath.Join(dir, "plan.json"), &p); err != nil {
		return err
	}
	opts.CurrentVersion, opts.Version, opts.HealthURL = p.Current, p.Target, p.HealthURL
	if err := normalizeAndValidate(&opts, &deps); err != nil {
		return err
	}
	current, err := deps.Command(filepath.Join(opts.InstallDir, "h-ui"), "version")
	if err != nil || strings.TrimSpace(string(current)) != "BFT version "+p.Current {
		return errors.New("installed version changed during confirmation; retry")
	}
	var source *migrationSourcePair
	if p.SourcePanel != "" {
		source = &migrationSourcePair{version: p.Current, panelSHA: p.SourcePanel, kernelSHA: p.SourceKernel, paired: true}
	}
	if err := verifyPairChecksum(filepath.Join(dir, BinaryAsset), filepath.Join(dir, ChecksumAsset)); err != nil {
		return err
	}
	return activateVerified(ctx, dir, opts, p.KernelDigest, source, deps)
}

func readRecord(path string, dst any) error {
	data, err := os.ReadFile(path)
	if err != nil {
		return err
	}
	return json.Unmarshal(data, dst)
}

func recoverInterrupted(opts Options, deps Dependencies) error {
	var cp checkpoint
	if err := readRecord(filepath.Join(opts.jobDir, "checkpoint.json"), &cp); err != nil {
		if os.IsNotExist(err) {
			return nil
		} // No stop was requested.
		return err
	}
	var record map[string]string
	if err := readRecord(filepath.Join(cp.Snapshot, "upgrade.json"), &record); err != nil {
		return err
	}
	switch record["status"] {
	case "success", "rolled-back":
		return nil
	case "prepared":
		// The live files are still authoritative, including any shutdown writes.
		if cp.Active {
			if err := restartAndVerifyPrevious(opts, deps); err != nil {
				return err
			}
		}
	case "activating-panel", "activating-pair":
		var manifest snapshotManifest
		if err := readRecord(filepath.Join(cp.Snapshot, "manifest.json"), &manifest); err != nil {
			return err
		}
		snap := snapshot{Dir: cp.Snapshot, Files: manifest.Files, Metadata: manifest.Metadata, Absent: manifest.Absent, ExitActive: manifest.ExitActive}
		binary := filepath.Join(opts.InstallDir, "h-ui")
		if snap.Files[binary] == "" {
			return errors.New("missing previous executable in snapshot")
		}
		if err := rollback(filepath.Join(opts.jobDir, "unused"), binary, cp.Active, snap, opts, deps); err != nil {
			return err
		}
		os.Remove(filepath.Join(opts.InstallDir, ".h-ui-upgrade-previous"))
	default:
		return errors.New("unknown upgrade phase")
	}
	fmt.Fprintf(opts.Output, "Interrupted upgrade recovered %s from %s\n", record["current"], cp.Snapshot)
	return writeUpgradeRecord(cp.Snapshot, record["current"], record["target"], "rolled-back", deps.Now())
}

func finishJob(opts Options, deps Dependencies) error {
	dir := opts.jobDir
	lock := filepath.Join(opts.InstallDir, ".migrate-v1.lock")
	owner, err := os.Readlink(lock)
	if err == nil && owner == dir {
		if err := recoverInterrupted(opts, deps); err != nil {
			return fmt.Errorf("CRITICAL: recovery incomplete; retained %s and lock: %w", dir, err)
		}
		if err := os.Remove(lock); err != nil {
			return err
		}
	} else if err != nil && !os.IsNotExist(err) {
		// A legacy directory lock belongs to another transaction.
		if info, e := os.Lstat(lock); e != nil || !info.IsDir() {
			return err
		}
	}

	return nil
}
