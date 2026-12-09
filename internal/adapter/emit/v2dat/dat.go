package v2dat

import (
	"net/netip"
	"strconv"

	"github.com/humaux/route-kit/internal/domain/routing"
)

const (
	domainPlain      uint64 = 0
	domainRootDomain uint64 = 2
	domainFull       uint64 = 3
)

type Category struct {
	Code  string
	Rules []routing.Rule
}

func EncodeGeoSiteList(categories []Category) []byte {
	var list []byte
	for _, c := range categories {
		list = appendBytesField(list, 1, encodeGeoSite(c.Code, c.Rules))
	}
	return list
}

func EncodeGeoIPList(categories []Category) []byte {
	var list []byte
	for _, c := range categories {
		list = appendBytesField(list, 1, encodeGeoIP(c.Code, c.Rules))
	}
	return list
}

func encodeGeoSite(code string, rules []routing.Rule) []byte {
	var b []byte
	b = appendBytesField(b, 1, []byte(code))
	seen := make(map[string]struct{}, len(rules))
	for _, r := range rules {
		var kind uint64
		switch r.Kind {
		case routing.MatchSuffix:
			kind = domainRootDomain
		case routing.MatchExact:
			kind = domainFull
		case routing.MatchKeyword:
			kind = domainPlain
		case routing.MatchCIDR, routing.MatchPort:
			continue
		}
		value := routing.Normalize(r.Value)
		if value == "" {
			continue
		}
		key := strconv.FormatUint(kind, 10) + ":" + value
		if _, ok := seen[key]; ok {
			continue
		}
		seen[key] = struct{}{}
		b = appendBytesField(b, 2, encodeDomain(kind, value))
	}
	return b
}

func encodeDomain(kind uint64, value string) []byte {
	var b []byte
	b = appendVarintField(b, 1, kind)
	return appendBytesField(b, 2, []byte(value))
}

func encodeGeoIP(code string, rules []routing.Rule) []byte {
	var b []byte
	b = appendBytesField(b, 1, []byte(code))
	for _, r := range rules {
		if r.Kind != routing.MatchCIDR {
			continue
		}
		b = appendBytesField(b, 2, encodeCIDR(r.CIDR))
	}
	return b
}

func encodeCIDR(p netip.Prefix) []byte {
	var b []byte
	b = appendBytesField(b, 1, p.Addr().AsSlice())
	return appendVarintField(b, 2, uint64(p.Bits()))
}
