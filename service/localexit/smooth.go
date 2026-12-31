package localexit

import (
	"fmt"
	"strings"
)

// Only run on a newly created, dedicated WireGuard device. Removing the
// device also removes its queue and filters. Never touch the WAN qdisc.
func shapeDownloads(p Peer, check bool) error {
	if p.Disabled || len(p.SmoothDownloads) == 0 {
		return nil
	}
	if p.slot == 0 {
		return fmt.Errorf("shared Exit interface cannot be shaped")
	}
	if check {
		_, err := networkCommand("", "tc", "-V")
		return err
	}
	dev := p.device()
	var b strings.Builder
	fmt.Fprintf(&b, "qdisc add dev %s root handle ab25: prio bands 2 priomap 0 0 0 0 0 0 0 0 0 0 0 0 0 0 0 0\n", dev)
	fmt.Fprintf(&b, "qdisc add dev %s parent ab25:2 handle ab26: tbf rate 40mbit burst 12000 latency 100ms\n", dev)
	for _, src := range p.SmoothDownloads {
		fmt.Fprintf(&b, "filter add dev %s parent ab25: protocol ip pref 10 u32 match ip dst %s flowid ab25:2\n", dev, src)
	}
	_, err := networkCommand(b.String(), "tc", "-batch", "-")
	return err
}
