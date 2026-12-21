package localexit

import (
	"os"
	"strings"
	"testing"
)

func TestMissingWG(t *testing.T) {
	var calls []string
	lookup := func(tool string) (string, error) {
		if tool == "wg" && len(calls) < 2 {
			return "", os.ErrNotExist
		}
		return tool, nil
	}
	run := func(args ...string) error { calls = append(calls, strings.Join(args, " ")); return nil }
	if ensureExitTools(true, lookup, run) == nil || len(calls) != 0 {
		t.Fatal("check must not install")
	}
	if err := ensureExitTools(false, lookup, run); err != nil {
		t.Fatal(err)
	}
	if err := ensureExitTools(false, lookup, run); err != nil || len(calls) != 2 || calls[0] != "update" || calls[1] != "install -y --no-install-recommends --no-remove wireguard-tools" {
		t.Fatal(calls, err)
	}
}
