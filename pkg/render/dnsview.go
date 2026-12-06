package render

import (
	"fmt"
	"hash/fnv"
	"net/netip"
	"strconv"
	"strings"

	"github.com/ChevalRouting/routier/pkg/config"
)

const (
	namedViewDir      = "views/"
	DNSViewPolicyZone = "routier.rpz"
)

type bindACL struct {
	Name    string
	Entries []string
}

type bindView struct {
	Name      string
	Match     []string
	Recursion bool
	Upstreams []string
	Forward   []config.DNSForward
	Policy    string
	Zones     []bindViewZone
	Extra     []string
}

type bindViewZone struct {
	config.DNSZone
	File    string
	InView  string
	Signed  bool
	Dynamic bool
	Policy  bool
}

func ZoneViewFromName(name string) (string, string) {
	base := strings.TrimPrefix(name, namedZonePfx)
	view := ""
	if rest, ok := strings.CutPrefix(base, namedViewDir); ok {
		view, base, _ = strings.Cut(rest, "/")
	}

	return view, strings.TrimSuffix(strings.TrimSuffix(base, namedZoneSufx), ".")
}

func viewPolicyRelPath(view string) string {
	return namedViewDir + view + "/" + ZoneFileName(DNSViewPolicyZone)
}

func bindViewACLName(view string) string {
	return "routier_view_" + view
}

func DNSZoneView(cfg *config.Config) string {
	if dnsServer(cfg).InheritsZones() {
		return config.DNSDefaultView
	}

	return ""
}

func NamedZoneView(cfg *config.Config, outputName string) string {
	if view, _ := ZoneViewFromName(outputName); view != "" {
		return view
	}

	return DNSZoneView(cfg)
}

func DNSViewZoneFiles(cfg *config.Config) map[string]bool {
	files := map[string]bool{}
	for _, output := range renderDNSViewPolicies(dnsServer(cfg)) {
		files[strings.TrimPrefix(output.Name, namedZonePfx)] = true
	}

	return files
}

func renderDNSViewPolicies(s *config.DNSServer) []Output {
	if !s.InheritsZones() {
		return nil
	}

	var out []Output
	for _, view := range s.Views {
		if !view.Rewrites() {
			continue
		}

		rel := viewPolicyRelPath(view.Name)
		out = append(out, Output{Name: namedZonePfx + rel, Dest: namedZoneDest + rel, Content: renderPolicyZone(view, s.Zones)})
	}

	return out
}

func renderPolicyZone(view config.DNSView, zones []config.DNSZone) string {
	origin := config.NormalizeDNSName(DNSViewPolicyZone)
	ttls := map[string]int{}
	for _, zone := range zones {
		ttls[config.NormalizeDNSName(zone.Name)] = zoneTTL(zone)
	}

	var ips []zoneLine
	for _, rule := range config.DNSViewAddressRules(view) {
		ips = append(ips, rpzIPLines(rule)...)
	}

	var body strings.Builder
	current := ""
	var group []zoneLine
	flush := func() { writePolicyGroup(&body, current, group) }
	for _, rewrite := range config.DNSViewRewrites(view, zones) {
		zone := config.NormalizeDNSName(rewrite.Zone)
		if zone != current {
			flush()
			current, group = zone, nil
		}

		for _, record := range rewrite.Records {
			ttl := record.TTL
			if ttl <= 0 {
				ttl = ttls[zone]
			}

			group = append(group, zoneLine{owner: rewrite.Owner + "." + origin, ttl: strconv.Itoa(ttl), rtype: strings.ToUpper(strings.TrimSpace(record.Type)), data: recordData(record)})
		}
	}

	flush()

	h := fnv.New32a()
	hashFields(h, body.String())
	for _, l := range ips {
		hashFields(h, l.owner, l.rtype, l.data)
	}

	var b strings.Builder
	_, _ = fmt.Fprintf(&b, "; routier:%s view %s\n", origin, view.Name)
	_, _ = fmt.Fprintf(&b, "$ORIGIN %s\n", origin)
	_, _ = fmt.Fprintf(&b, "$TTL %d\n", defaultSOAMinimum)
	head := []zoneLine{
		{owner: "@", rtype: "SOA", data: fmt.Sprintf("localhost. hostmaster.localhost. ( %d %d %d %d %d )", h.Sum32(), defaultSOARefresh, defaultSOARetry, defaultSOAExpire, defaultSOAMinimum)},
		{owner: "@", rtype: "NS", data: "localhost."},
	}

	for _, l := range formatZoneLines(append(head, ips...)) {
		_, _ = b.WriteString(l + "\n")
	}

	_, _ = b.WriteString(body.String())

	return b.String()
}

func writePolicyGroup(b *strings.Builder, origin string, lines []zoneLine) {
	if len(lines) == 0 {
		return
	}

	_, _ = fmt.Fprintf(b, "$ORIGIN %s\n", origin)
	for _, l := range formatZoneLines(lines) {
		_, _ = b.WriteString(l + "\n")
	}
}

func rpzIPLines(rule config.DNSAddressRule) []zoneLine {
	owner, ok := rpzIPOwner(rule.Prefix)
	if !ok {
		return nil
	}

	if len(rule.Addresses) == 0 {
		return []zoneLine{{owner: owner, rtype: "CNAME", data: "*."}}
	}

	rtype := "AAAA"
	if rule.Prefix.Addr().Is4() {
		rtype = "A"
	}

	lines := make([]zoneLine, 0, len(rule.Addresses))
	for _, address := range rule.Addresses {
		lines = append(lines, zoneLine{owner: owner, rtype: rtype, data: address})
	}

	return lines
}

func rpzIPOwner(prefix netip.Prefix) (string, bool) {
	if prefix.Bits() < 1 {
		return "", false
	}

	addr := prefix.Addr()
	if addr.Is4() {
		octets := addr.As4()
		return fmt.Sprintf("%d.%d.%d.%d.%d.rpz-ip", prefix.Bits(), octets[3], octets[2], octets[1], octets[0]), true
	}

	raw := addr.As16()
	words := make([]string, 8)
	for i := range words {
		words[i] = strconv.FormatUint(uint64(raw[2*i])<<8|uint64(raw[2*i+1]), 16)
	}

	start, length := longestZeroRun(words)
	var labels []string
	for i := 7; i >= 0; i-- {
		switch {
		case length > 1 && i == start+length-1:
			labels = append(labels, "zz")
		case length > 1 && i >= start && i < start+length:
		default:
			labels = append(labels, words[i])
		}
	}

	return strconv.Itoa(prefix.Bits()) + "." + strings.Join(labels, ".") + ".rpz-ip", true
}

func longestZeroRun(words []string) (int, int) {
	bestStart, bestLength := 0, 0
	for i := 0; i < len(words); {
		if words[i] != "0" {
			i++
			continue
		}

		j := i
		for j < len(words) && words[j] == "0" {
			j++
		}

		if j-i > bestLength {
			bestStart, bestLength = i, j-i
		}

		i = j
	}

	return bestStart, bestLength
}

func bindViewACLs(cfg *config.Config) []bindACL {
	s := dnsServer(cfg)
	if !s.InheritsZones() {
		return nil
	}

	acls := make([]bindACL, 0, len(s.Views))
	for _, view := range s.Views {
		acls = append(acls, bindACL{Name: bindViewACLName(view.Name), Entries: view.MatchFrom})
	}

	return acls
}

func bindViews(cfg *config.Config) []bindView {
	s := dnsServer(cfg)
	if s == nil || len(s.Views) == 0 {
		return nil
	}

	if !s.InheritsZones() {
		views := make([]bindView, 0, len(s.Views))
		for i := range s.Views {
			views = append(views, explicitBindView(s, &s.Views[i]))
		}

		return views
	}

	views := []bindView{defaultBindView(cfg, s)}
	for i := range s.Views {
		views = append(views, inheritingBindView(cfg, s, &s.Views[i]))
	}

	return views
}

func explicitBindView(s *config.DNSServer, view *config.DNSView) bindView {
	match := view.MatchFrom
	if len(match) == 0 {
		match = []string{"any"}
	}

	zones := make([]bindViewZone, 0, len(view.Zones))
	for _, zone := range view.Zones {
		zones = append(zones, bindViewZone{DNSZone: zone, File: zoneFilePath(zone.Name)})
	}

	return bindView{
		Name:      view.Name,
		Match:     match,
		Recursion: view.Recurses(s.Recurses()),
		Upstreams: view.Upstreams,
		Forward:   view.Forward,
		Zones:     zones,
		Extra:     view.Extra,
	}
}

func defaultBindView(cfg *config.Config, s *config.DNSServer) bindView {
	match := make([]string, 0, len(s.Views)+1)
	for _, view := range s.Views {
		match = append(match, "!"+bindViewACLName(view.Name))
	}

	zones := make([]bindViewZone, 0, len(s.Zones))
	for _, zone := range s.Zones {
		zones = append(zones, bindViewZone{DNSZone: zone, File: zoneFilePath(zone.Name), Signed: zone.DNSSEC, Dynamic: ddnsManagedZone(cfg, zone.Name)})
	}

	for _, name := range ddnsUndeclaredZones(cfg) {
		zones = append(zones, bindViewZone{DNSZone: config.DNSZone{Name: name}, File: zoneFilePath(name), Dynamic: true})
	}

	return bindView{
		Name:      config.DNSDefaultView,
		Match:     append(match, "any"),
		Recursion: s.Recurses(),
		Forward:   s.Forward,
		Zones:     zones,
	}
}

func inheritingBindView(cfg *config.Config, s *config.DNSServer, view *config.DNSView) bindView {
	forward := append([]config.DNSForward{}, view.Forward...)
	for _, inherited := range s.Forward {
		if !forwardDeclared(view.Forward, inherited.Domain) {
			forward = append(forward, inherited)
		}
	}

	zones := make([]bindViewZone, 0, len(view.Zones)+len(s.Zones)+1)
	policy := ""
	if view.Rewrites() {
		policy = DNSViewPolicyZone
		zones = append(zones, bindViewZone{DNSZone: config.DNSZone{Name: DNSViewPolicyZone}, File: namedZoneDest + viewPolicyRelPath(view.Name), Policy: true})
	}

	for _, zone := range view.Zones {
		zones = append(zones, bindViewZone{DNSZone: zone, File: zoneFilePath(zone.Name)})
	}

	names := make([]string, 0, len(s.Zones))
	for _, zone := range s.Zones {
		names = append(names, zone.Name)
	}

	for _, name := range append(names, ddnsUndeclaredZones(cfg)...) {
		zones = append(zones, bindViewZone{DNSZone: config.DNSZone{Name: name}, InView: config.DNSDefaultView})
	}

	return bindView{
		Name:      view.Name,
		Match:     []string{bindViewACLName(view.Name)},
		Recursion: view.Recurses(s.Recurses()),
		Upstreams: view.Upstreams,
		Forward:   forward,
		Policy:    policy,
		Zones:     zones,
		Extra:     view.Extra,
	}
}

func forwardDeclared(forwards []config.DNSForward, domain string) bool {
	for _, forward := range forwards {
		if config.NormalizeDNSName(forward.Domain) == config.NormalizeDNSName(domain) {
			return true
		}
	}

	return false
}
