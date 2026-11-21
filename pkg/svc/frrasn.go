package svc

import (
	"os"
	"strings"
)

func defaultBGPASN(conf string) string {
	for line := range strings.SplitSeq(conf, "\n") {
		fields := strings.Fields(line)
		if len(fields) == 3 && fields[0] == "router" && fields[1] == "bgp" {
			return fields[2]
		}
	}

	return ""
}

func bgpASNChanged() bool {
	rendered, err := os.ReadFile("/etc/frr/frr.conf")
	if err != nil {
		return false
	}

	running, err := runCombined([]string{"vtysh", "-c", "show running-config"}, 0)
	if err != nil {
		return false
	}

	want, have := defaultBGPASN(string(rendered)), defaultBGPASN(string(running))
	return want != "" && have != "" && want != have
}
