package deploy

import (
	"encoding/json"
	"h-ui/model/constant"
)

const HopOwner = "BFT Relay port hopping"

// Accept the legacy unmarked table only with the original single NAT chain
// and exclusively tagged rules. Never delete a mixed or unfamiliar table.
func OwnsHopTable(data string) bool {
	type item struct {
		Family, Table, Name, Chain, Comment, Type, Hook, Policy string
		Prio                                                    int
	}
	var doc struct{ Nftables []map[string]json.RawMessage }
	if json.Unmarshal([]byte(data), &doc) != nil {
		return false
	}
	table, chain := false, false
	for _, row := range doc.Nftables {
		for kind, raw := range row {
			if kind == "metainfo" {
				continue
			}
			var v item
			if json.Unmarshal(raw, &v) != nil || v.Family != "inet" {
				return false
			}
			switch kind {
			case "table":
				if table || v.Name != constant.Hysteria2PortHoppingTable || v.Comment != "" && v.Comment != HopOwner {
					return false
				}
				table = true
			case "chain":
				if chain || v.Table != constant.Hysteria2PortHoppingTable || v.Name != "prerouting" || v.Type != "nat" || v.Hook != "prerouting" || v.Prio != -100 || v.Policy != "accept" || v.Comment != "" {
					return false
				}
				chain = true
			case "rule":
				if v.Table != constant.Hysteria2PortHoppingTable || v.Chain != "prerouting" || v.Comment != constant.Hysteria2PortHoppingComment {
					return false
				}
			default:
				return false
			}
		}
	}
	return table && chain
}
