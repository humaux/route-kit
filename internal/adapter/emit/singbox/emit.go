package singbox

import (
	"bytes"
	"encoding/json"
	"sort"

	"github.com/humaux/route-kit/internal/domain/routing"
)

const ruleSetVersion = 1

type ruleSetFile struct {
	Version int        `json:"version"`
	Rules   []headless `json:"rules"`
}

type headless struct {
	Domain        []string `json:"domain,omitempty"`
	DomainSuffix  []string `json:"domain_suffix,omitempty"`
	DomainKeyword []string `json:"domain_keyword,omitempty"`
	IPCidr        []string `json:"ip_cidr,omitempty"`
	Port          []uint16 `json:"port,omitempty"`
}

func Emit(rules []routing.Rule) []byte {
	var domains, domainSuffixes, domainKeywords, ipCidrs []string
	seenDomain := make(map[string]struct{})
	seenSuffix := make(map[string]struct{})
	seenKeyword := make(map[string]struct{})
	seenCIDR := make(map[string]struct{})
	seenPort := make(map[uint16]struct{})
	var ports []uint16

	for _, r := range rules {
		switch r.Kind {
		case routing.MatchExact:
			v := routing.Normalize(r.Value)
			if v == "" {
				continue
			}
			if _, ok := seenDomain[v]; ok {
				continue
			}
			seenDomain[v] = struct{}{}
			domains = append(domains, v)
		case routing.MatchSuffix:
			v := routing.Normalize(r.Value)
			if v == "" {
				continue
			}
			if _, ok := seenSuffix[v]; ok {
				continue
			}
			seenSuffix[v] = struct{}{}
			domainSuffixes = append(domainSuffixes, v)
		case routing.MatchKeyword:
			v := r.Value
			if v == "" {
				continue
			}
			if _, ok := seenKeyword[v]; ok {
				continue
			}
			seenKeyword[v] = struct{}{}
			domainKeywords = append(domainKeywords, v)
		case routing.MatchCIDR:
			s := r.CIDR.String()
			if _, ok := seenCIDR[s]; ok {
				continue
			}
			seenCIDR[s] = struct{}{}
			ipCidrs = append(ipCidrs, s)
		case routing.MatchPort:
			if _, ok := seenPort[r.Port]; ok {
				continue
			}
			seenPort[r.Port] = struct{}{}
			ports = append(ports, r.Port)
		}
	}

	sort.Strings(domains)
	sort.Strings(domainSuffixes)
	sort.Strings(domainKeywords)
	sort.Strings(ipCidrs)
	sort.Slice(ports, func(i, j int) bool { return ports[i] < ports[j] })

	var headlessRules []headless
	if len(domains) > 0 || len(domainSuffixes) > 0 || len(domainKeywords) > 0 || len(ipCidrs) > 0 {
		headlessRules = append(headlessRules, headless{
			Domain:        nilIfEmpty(domains),
			DomainSuffix:  nilIfEmpty(domainSuffixes),
			DomainKeyword: nilIfEmpty(domainKeywords),
			IPCidr:        nilIfEmpty(ipCidrs),
		})
	}
	if len(ports) > 0 {
		headlessRules = append(headlessRules, headless{
			Port: ports,
		})
	}
	if len(headlessRules) == 0 {
		headlessRules = []headless{}
	}

	rs := ruleSetFile{
		Version: ruleSetVersion,
		Rules:   headlessRules,
	}

	data, err := json.MarshalIndent(rs, "", "  ")
	if err != nil {
		return nil
	}
	var buf bytes.Buffer
	buf.Write(data)
	buf.WriteByte('\n')
	return buf.Bytes()
}

func nilIfEmpty(s []string) []string {
	if len(s) == 0 {
		return nil
	}
	return s
}

func FileName(setID string) string {
	return "sing-box/" + setID + ".json"
}

type SingBoxEmitter struct{}

func NewEmitter() *SingBoxEmitter { return &SingBoxEmitter{} }

func (s *SingBoxEmitter) Emit(setID string, rules []routing.Rule) (string, []byte) {
	return FileName(setID), Emit(rules)
}
