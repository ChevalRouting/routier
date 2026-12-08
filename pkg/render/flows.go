package render

import (
	"fmt"
	"strings"

	"github.com/ChevalRouting/routier/pkg/config"
)

func renderFlowsTable(cfg *config.Config) string {
	if !cfg.Monitoring.FlowsEnabled() {
		return ""
	}

	devices := cfg.FlowDevices()
	if len(devices) == 0 {
		return ""
	}

	set := nftNameSet(devices)
	ingress := "iifname " + set
	egress := "oifname " + set + " iifname != " + set
	chains := []flowChain{
		{hook: "forward", matches: []string{ingress, egress}},
		{hook: "input", matches: []string{ingress}},
		{hook: "output", matches: []string{"oifname " + set}},
	}

	var b strings.Builder
	_, _ = b.WriteString("table inet routier_flows {\n")
	for _, chain := range chains {
		_, _ = fmt.Fprintf(&b, "\tchain sample_%s {\n", chain.hook)
		_, _ = fmt.Fprintf(&b, "\t\ttype filter hook %s priority filter - 10; policy accept;\n", chain.hook)
		for _, match := range chain.matches {
			_, _ = fmt.Fprintf(&b, "\t\t%s\n", sampleRule(cfg, match))
		}

		_, _ = b.WriteString("\t}\n")
	}

	_, _ = b.WriteString("}\n")
	return b.String()
}

type flowChain struct {
	hook    string
	matches []string
}

func sampleRule(cfg *config.Config, match string) string {
	if rate := cfg.Monitoring.Flows.SamplingRate(); rate > 1 {
		match += fmt.Sprintf(" numgen random mod %d 0", rate)
	}

	return fmt.Sprintf("%s log group %d snaplen %d comment \"routier: sflow sampling\"", match, config.FlowLogGroup, config.FlowSnaplen)
}

func nftNameSet(names []string) string {
	quoted := make([]string, len(names))
	for i, name := range names {
		quoted[i] = fmt.Sprintf("%q", name)
	}

	if len(quoted) == 1 {
		return quoted[0]
	}

	return "{ " + strings.Join(quoted, ", ") + " }"
}
