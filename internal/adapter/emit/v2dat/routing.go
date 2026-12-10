package v2dat

import (
	"encoding/json"
	"sort"
	"strconv"
	"strings"

	"github.com/humaux/route-kit/internal/domain/routing"
)

const (
	GeoSiteFile = "route-kit-geosite.dat"
	GeoIPFile   = "route-kit-geoip.dat"
	RoutingFile = "route-kit-v2rayn-routing.json"
)

type ruleItem struct {
	Remarks     string   `json:"remarks,omitempty"`
	OutboundTag string   `json:"outboundTag"`
	Port        string   `json:"port,omitempty"`
	Domain      []string `json:"domain,omitempty"`
	IP          []string `json:"ip,omitempty"`
}

func outboundTag(a routing.Action) string {
	switch a {
	case routing.ActionDirect:
		return "direct"
	case routing.ActionProxy:
		return "proxy"
	case routing.ActionReject:
		return "block"
	}
	return ""
}

func EncodeRouting(rulesBySet map[string][]routing.Rule) ([]byte, error) {
	items := buildRouting(rulesBySet)
	out, err := json.MarshalIndent(items, "", "  ")
	if err != nil {
		return nil, err
	}
	return append(out, '\n'), nil
}

func buildRouting(rulesBySet map[string][]routing.Rule) []ruleItem {
	var items []ruleItem
	for _, sd := range routing.Sets {
		tag := outboundTag(sd.Action)
		switch sd.ID {
		case "ai-ip":
			items = append(items, ruleItem{
				Remarks:     "route-kit ai-ip",
				OutboundTag: tag,
				IP:          []string{"ext:" + GeoIPFile + ":rk-ai-ip"},
			})
		case "cn-ip":
			items = append(items, ruleItem{
				Remarks:     "route-kit cn-ip",
				OutboundTag: tag,
				IP:          []string{"ext:" + GeoIPFile + ":rk-cn-ip"},
			})
		case "webrtc-guard":
			items = append(items, webrtcItems(rulesBySet[sd.ID], tag)...)
		default:
			items = append(items, ruleItem{
				Remarks:     "route-kit " + sd.ID,
				OutboundTag: tag,
				Domain:      []string{"ext:" + GeoSiteFile + ":rk-" + sd.ID},
			})
		}
	}
	items = append(items, ruleItem{
		Remarks:     "route-kit final",
		OutboundTag: outboundTag(routing.FinalAction),
		Port:        "0-65535",
	})
	return items
}

func webrtcItems(rules []routing.Rule, tag string) []ruleItem {
	var ports []int
	seenPort := make(map[uint16]struct{})
	var domains []string
	for _, r := range rules {
		switch r.Kind {
		case routing.MatchPort:
			if _, ok := seenPort[r.Port]; !ok {
				seenPort[r.Port] = struct{}{}
				ports = append(ports, int(r.Port))
			}
		case routing.MatchKeyword:
			domains = append(domains, "keyword:"+routing.Normalize(r.Value))
		case routing.MatchSuffix:
			domains = append(domains, "domain:"+routing.Normalize(r.Value))
		case routing.MatchExact:
			domains = append(domains, "full:"+routing.Normalize(r.Value))
		case routing.MatchCIDR:
			continue
		}
	}
	var items []ruleItem
	if len(ports) > 0 {
		sort.Ints(ports)
		parts := make([]string, 0, len(ports))
		for _, p := range ports {
			parts = append(parts, strconv.Itoa(p))
		}
		items = append(items, ruleItem{
			Remarks:     "route-kit webrtc-guard ports",
			OutboundTag: tag,
			Port:        strings.Join(parts, ","),
		})
	}
	if len(domains) > 0 {
		items = append(items, ruleItem{
			Remarks:     "route-kit webrtc-guard domains",
			OutboundTag: tag,
			Domain:      domains,
		})
	}
	return items
}
