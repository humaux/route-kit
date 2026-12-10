package v2dat

import (
	"strings"

	"github.com/humaux/route-kit/internal/domain/routing"
	"github.com/humaux/route-kit/internal/port"
)

var geoSiteSets = []string{"private", "ai-block", "ai", "reject", "proxy", "direct"}

type Bundle struct{}

func NewBundle() *Bundle { return &Bundle{} }

func (b *Bundle) EmitBundle(rulesBySet map[string][]routing.Rule) ([]port.EmitOutput, error) {
	sites := make([]Category, 0, len(geoSiteSets))
	for _, id := range geoSiteSets {
		sites = append(sites, Category{Code: strings.ToUpper("rk-" + id), Rules: rulesBySet[id]})
	}
	ips := []Category{
		{Code: "RK-AI-IP", Rules: rulesBySet["ai-ip"]},
		{Code: "RK-CN-IP", Rules: rulesBySet["cn-ip"]},
	}
	routingJSON, err := EncodeRouting(rulesBySet)
	if err != nil {
		return nil, err
	}
	return []port.EmitOutput{
		{Name: GeoSiteFile, Data: EncodeGeoSiteList(sites)},
		{Name: GeoIPFile, Data: EncodeGeoIPList(ips)},
		{Name: RoutingFile, Data: routingJSON},
	}, nil
}
