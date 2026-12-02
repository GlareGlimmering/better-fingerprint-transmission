package upgrade

import (
	"context"
	"errors"
	"fmt"
	"os/exec"
	"runtime"
	"strings"
)

// ControlPanelService serializes operator commands with paired upgrades.
func ControlPanelService(ctx context.Context, action string) error {
	switch action {
	case "start", "restart", "stop":
	default:
		return errors.New("unsupported BFT service action")
	}
	if runtime.GOOS != "linux" || currentEUID() != 0 {
		return errors.New("BFT service commands require root on Linux with systemd")
	}
	opts := DefaultOptions()
	unlock, err := lockUpgrade(opts.InstallDir)
	if err != nil {
		return err
	}
	defer unlock()
	output, err := exec.CommandContext(ctx, "systemctl", action, opts.ServiceName).CombinedOutput()
	if err != nil {
		return fmt.Errorf("%s BFT service: %w: %s", action, err, strings.TrimSpace(string(output)))
	}
	return nil
}
