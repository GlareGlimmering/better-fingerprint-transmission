package deploy

import (
	_ "embed"
	"strings"
)

//go:embed bft-relay-exit.service
var LocalExitUnit string

const ExitService = "bft-relay-exit.service"

func ManagedExitUnit(s string) bool {
	normalize := func(s string) string { return strings.TrimSpace(strings.ReplaceAll(s, "\r\n", "\n")) }
	standard := normalize(LocalExitUnit)
	bundled := strings.Replace(standard, "Environment=PATH=", "Environment=PATH=/var/lib/bft-relay-exit/bin:", 1)
	return normalize(s) == standard || normalize(s) == bundled
}
