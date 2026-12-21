package localexit

import (
	"fmt"
	"os"
	"os/exec"
	"strings"
)

func runAPT(args ...string) error {
	cmd := exec.Command("apt-get", args...)
	cmd.Stdout, cmd.Stderr = os.Stdout, os.Stderr
	cmd.Env = append(os.Environ(), "DEBIAN_FRONTEND=noninteractive")
	return cmd.Run()
}
func ensureExitTools(check bool, lookup func(string) (string, error), run func(...string) error) error {
	var missing []string
	for _, dep := range []struct {
		pkg  string
		bins []string
	}{
		{"iproute2", []string{"ip", "ss"}}, {"nftables", []string{"nft"}}, {"wireguard-tools", []string{"wg"}},
	} {
		for _, bin := range dep.bins {
			if _, err := lookup(bin); err != nil {
				missing = append(missing, dep.pkg)
				break
			}
		}
	}
	if len(missing) == 0 {
		return nil
	}
	names := strings.Join(missing, " ")
	if _, err := lookup("apt-get"); err != nil {
		return fmt.Errorf("install missing packages manually: %s", names)
	}
	if check {
		return fmt.Errorf("missing packages: %s. Run sudo bft setup-local-exit to install them via APT and initialize the local Exit", names)
	}
	fmt.Println("Installing missing local Exit dependencies via APT:", names)
	if err := run("update"); err != nil {
		return fmt.Errorf("APT update failed; check package sources and retry: %w", err)
	}
	if err := run(append([]string{"install", "-y", "--no-install-recommends", "--no-remove"}, missing...)...); err != nil {
		return fmt.Errorf("could not install %s: %w", names, err)
	}
	return ensureExitTools(true, lookup, run)
}
