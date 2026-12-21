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
	legacy := func(unit string) string {
		return strings.Replace(unit, "RuntimeDirectory=bft-relay-exit\nRuntimeDirectoryMode=0700\n", "", 1)
	}
	actual := normalize(s)
	actual = strings.Replace(actual, "After=network-online.target nftables.service\n", "After=network-online.target nftables.service ssh.socket ssh.service sshd.service\n", 1)
	return actual == standard || actual == bundled || actual == legacy(standard) || actual == legacy(bundled)
}
