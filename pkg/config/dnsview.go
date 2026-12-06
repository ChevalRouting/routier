package config

import (
	"fmt"
	"net/netip"
	"regexp"
	"slices"
	"strings"
)

const DNSDefaultView = "default"

var dnsViewName = regexp.MustCompile(`^[A-Za-z0-9_-]+$`)

type DNSViewRewrite struct {
	Zone    string
	Owner   string
	Records []DNSRecord
}

type DNSAddressRule struct {
	Prefix    netip.Prefix
	Addresses []string
}

func (s *DNSServer) InheritsZones() bool {
	return s != nil && len(s.Views) > 0 && len(s.Zones) > 0
}

func (v *DNSView) Rewrites() bool {
	return len(v.ExcludeAddresses) > 0 || len(v.Overrides) > 0 || len(v.RewriteAddresses) > 0
}

func DNSViewAddressRules(view DNSView) []DNSAddressRule {
	var rules []DNSAddressRule
	for _, prefix := range DNSViewPrefixes(view.ExcludeAddresses) {
		rules = append(rules, DNSAddressRule{Prefix: prefix})
	}

	for _, rewrite := range view.RewriteAddresses {
		for _, prefix := range DNSViewPrefixes([]string{rewrite.Prefix}) {
			rules = append(rules, DNSAddressRule{Prefix: prefix, Addresses: rewrite.Addresses})
		}
	}

	return rules
}

func DNSViewRewrites(view DNSView, zones []DNSZone) []DNSViewRewrite {
	rules := DNSViewAddressRules(view)
	var out []DNSViewRewrite
	for _, zone := range zones {
		if len(zone.Primaries) > 0 {
			continue
		}

		out = append(out, zoneRewrites(zone, view.Overrides, rules)...)
	}

	return out
}

func zoneRewrites(zone DNSZone, overrides []DNSViewOverride, rules []DNSAddressRule) []DNSViewRewrite {
	replaced := map[string][]DNSRecord{}
	var owners []string
	touched := map[string]bool{}
	touch := func(owner string) { addRewriteOwner(&owners, touched, owner) }

	for _, override := range overrides {
		if NormalizeDNSName(override.Zone) != NormalizeDNSName(zone.Name) {
			continue
		}

		for _, record := range override.Records {
			owner := recordOwner(record.Name, zone.Name)
			replaced[owner] = append(replaced[owner], record)
			touch(owner)
		}
	}

	for _, owner := range mixedAddressOwners(zone, rules) {
		touch(owner)
	}

	out := make([]DNSViewRewrite, 0, len(owners))
	for _, owner := range owners {
		types := map[string]bool{}
		for _, record := range replaced[owner] {
			types[recordType(record)] = true
		}

		var records []DNSRecord
		seen := map[string]bool{}
		for _, record := range zone.Records {
			if recordOwner(record.Name, zone.Name) == owner && !types[recordType(record)] {
				records = appendRuledRecords(records, seen, record, rules)
			}
		}

		out = append(out, DNSViewRewrite{Zone: zone.Name, Owner: owner, Records: append(records, replaced[owner]...)})
	}

	return out
}

func appendRuledRecords(records []DNSRecord, seen map[string]bool, record DNSRecord, rules []DNSAddressRule) []DNSRecord {
	rule, ok := dnsAddressRule(record, rules)
	if !ok {
		return append(records, record)
	}

	for _, address := range rule.Addresses {
		key := recordType(record) + " " + address
		if seen[key] {
			continue
		}

		seen[key] = true
		replacement := record
		replacement.Value = address
		records = append(records, replacement)
	}

	return records
}

func dnsAddressRule(record DNSRecord, rules []DNSAddressRule) (DNSAddressRule, bool) {
	switch recordType(record) {
	case "A", "AAAA":
	default:
		return DNSAddressRule{}, false
	}

	addr, err := netip.ParseAddr(strings.TrimSpace(record.Value))
	if err != nil {
		return DNSAddressRule{}, false
	}

	return bestAddressRule(addr.Unmap(), rules)
}

func bestAddressRule(addr netip.Addr, rules []DNSAddressRule) (DNSAddressRule, bool) {
	best, found := DNSAddressRule{}, false
	for _, rule := range rules {
		if rule.Prefix.Contains(addr) && (!found || rule.Prefix.Bits() > best.Prefix.Bits()) {
			best, found = rule, true
		}
	}

	return best, found
}

func dnsRecordFate(record DNSRecord, rules []DNSAddressRule) string {
	rule, ok := dnsAddressRule(record, rules)
	if !ok {
		return "keep"
	}

	return rule.Prefix.String()
}

func mixedAddressOwners(zone DNSZone, rules []DNSAddressRule) []string {
	if len(rules) == 0 {
		return nil
	}

	fates := map[string]map[string]bool{}
	var keys []string
	for _, record := range zone.Records {
		switch recordType(record) {
		case "A", "AAAA":
		default:
			continue
		}

		key := recordOwner(record.Name, zone.Name) + " " + recordType(record)
		if fates[key] == nil {
			fates[key] = map[string]bool{}
			keys = append(keys, key)
		}

		fates[key][dnsRecordFate(record, rules)] = true
	}

	var owners []string
	for _, key := range keys {
		if len(fates[key]) > 1 {
			owner, _, _ := strings.Cut(key, " ")
			owners = append(owners, owner)
		}
	}

	return owners
}

func addRewriteOwner(owners *[]string, seen map[string]bool, owner string) {
	if !seen[owner] {
		seen[owner] = true
		*owners = append(*owners, owner)
	}
}

func recordType(record DNSRecord) string {
	return strings.ToUpper(strings.TrimSpace(record.Type))
}

func DNSViewPrefixes(values []string) []netip.Prefix {
	var out []netip.Prefix
	for _, value := range values {
		if prefix, err := netip.ParsePrefix(value); err == nil {
			out = append(out, prefix.Masked())
		} else if addr, err := netip.ParseAddr(value); err == nil {
			out = append(out, netip.PrefixFrom(addr, addr.BitLen()))
		}
	}

	return out
}

func validateDNSInheritedView(s *DNSServer, index int, add addfunc) {
	view := s.Views[index]
	path := fmt.Sprintf("dns.server.views[%d]", index)

	if view.Name != "" && !dnsViewName.MatchString(view.Name) {
		add("%s: name %q may only contain letters, digits, '-' and '_' when the view inherits the top-level zones", path, view.Name)
	}

	if strings.EqualFold(view.Name, DNSDefaultView) {
		add("%s: name %q is reserved for the view that serves the top-level zones", path, view.Name)
	}

	if len(view.MatchFrom) == 0 || slices.Contains(view.MatchFrom, "any") {
		add("%s: match_from must list the clients of this view; every other client gets the %q view", path, DNSDefaultView)
	}

	if view.Rewrites() && !view.Recurses(s.Recurses()) {
		add("%s: exclude_addresses and overrides rewrite recursive answers; enable recursion for this view", path)
	}

	top := map[string]DNSZone{}
	for _, zone := range s.Zones {
		top[NormalizeDNSName(zone.Name)] = zone
	}

	for j, zone := range view.Zones {
		if _, ok := top[NormalizeDNSName(zone.Name)]; ok {
			add("%s.zones[%d]: zone %q is already a top-level zone; change it through overrides", path, j, zone.Name)
		}
	}

	for j, value := range view.ExcludeAddresses {
		validateDNSViewPrefix(value, fmt.Sprintf("%s.exclude_addresses[%d]", path, j), add)
	}

	rules := DNSViewAddressRules(view)
	validateDNSAddressRules(view, rules, path, add)

	for j, override := range view.Overrides {
		validateDNSViewOverride(override, top, rules, fmt.Sprintf("%s.overrides[%d]", path, j), add)
	}

	for _, rewrite := range DNSViewRewrites(view, s.Zones) {
		var types []string
		for _, record := range rewrite.Records {
			types = append(types, recordType(record))
		}

		if slices.Contains(types, "CNAME") && len(types) > 1 {
			add("%s: owner %q in zone %q has a CNAME alongside other records in this view", path, rewrite.Owner, rewrite.Zone)
		}
	}
}

func validateDNSViewPrefix(value, path string, add addfunc) {
	prefixes := DNSViewPrefixes([]string{value})
	switch {
	case len(prefixes) == 0:
		add("%s: %q is not a valid IP or CIDR", path, value)
	case prefixes[0].Bits() == 0:
		add("%s: %q must not cover the whole address family", path, value)
	}
}

func validateDNSAddressRules(view DNSView, rules []DNSAddressRule, path string, add addfunc) {
	seen := map[netip.Prefix]bool{}
	for _, rule := range rules {
		if seen[rule.Prefix] {
			add("%s: prefix %s appears more than once in exclude_addresses and rewrite_addresses", path, rule.Prefix)
		}

		seen[rule.Prefix] = true
	}

	for j, rewrite := range view.RewriteAddresses {
		base := fmt.Sprintf("%s.rewrite_addresses[%d]", path, j)
		validateDNSViewPrefix(rewrite.Prefix, base+".prefix", add)
		prefixes := DNSViewPrefixes([]string{rewrite.Prefix})
		if len(rewrite.Addresses) == 0 {
			add("%s: at least one address is required", base)
		}

		for k, value := range rewrite.Addresses {
			addr, err := netip.ParseAddr(value)
			if err != nil {
				add("%s.addresses[%d]: %q is not a valid IP address", base, k, value)
				continue
			}

			if len(prefixes) > 0 && addr.Unmap().Is4() != prefixes[0].Addr().Is4() {
				add("%s.addresses[%d]: %s is not in the same address family as %s", base, k, value, rewrite.Prefix)
			}

			if rule, ok := bestAddressRule(addr.Unmap(), rules); ok {
				add("%s.addresses[%d]: %s is inside %s, which this view also rewrites", base, k, value, rule.Prefix)
			}
		}
	}
}

func validateDNSViewOverride(override DNSViewOverride, top map[string]DNSZone, rules []DNSAddressRule, path string, add addfunc) {
	zone, ok := top[NormalizeDNSName(override.Zone)]
	switch {
	case override.Zone == "":
		add("%s: zone is required", path)
		return
	case !ok:
		add("%s: zone %q is not a top-level zone", path, override.Zone)
		return
	case len(zone.Primaries) > 0:
		add("%s: zone %q is a secondary zone; its records come from the primary", path, override.Zone)
		return
	}

	if len(override.Records) == 0 {
		add("%s: at least one record is required", path)
	}

	validateDNSRecords(DNSZone{Name: zone.Name, Records: override.Records}, path, add)

	for i, record := range override.Records {
		if rule, ok := dnsAddressRule(record, rules); ok {
			add("%s.records[%d]: %s is inside %s from exclude_addresses or rewrite_addresses", path, i, record.Value, rule.Prefix)
		}
	}
}
