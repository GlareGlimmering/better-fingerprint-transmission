package upgrade

import (
	"fmt"
	"os"
	"path/filepath"
)

func validateCLILink(link, target string) error {
	_, err := os.Lstat(link)
	if os.IsNotExist(err) {
		return nil
	}
	if err != nil {
		return err
	}
	existing, err := os.Readlink(link)
	if err == nil && filepath.Clean(existing) == filepath.Clean(target) {
		return nil
	}
	return fmt.Errorf("refusing to overwrite an existing unrelated command: %s", link)
}

// EnsureCLILink keeps the public CLI pointing at the stable legacy binary path,
// so atomic upgrades and rollbacks do not invalidate the command.
func EnsureCLILink(link, target string) error {
	if err := validateCLILink(link, target); err != nil {
		return err
	}
	if _, err := os.Lstat(link); err == nil {
		return nil
	}
	if err := os.MkdirAll(filepath.Dir(link), 0755); err != nil {
		return err
	}
	return os.Symlink(target, link)
}

func pointsToProgram(link, program string) bool {
	target, err := os.Readlink(link)
	if err != nil {
		return false
	}
	if !filepath.IsAbs(target) {
		target = filepath.Join(filepath.Dir(link), target)
	}
	return filepath.Clean(target) == program
}

func installBFTCommand(opts Options) error {
	program := filepath.Join(opts.InstallDir, "h-ui")
	if err := EnsureCLILink(opts.CLILinkPath, program); err != nil {
		return fmt.Errorf("install bft command: %w", err)
	}
	legacy := filepath.Join(filepath.Dir(opts.CLILinkPath), "hui")
	if legacy != opts.CLILinkPath && pointsToProgram(legacy, program) {
		if err := os.Remove(legacy); err != nil && !os.IsNotExist(err) {
			return fmt.Errorf("remove the legacy BFT command %s: %w", legacy, err)
		}
	}
	return nil
}
