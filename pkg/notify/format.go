package notify

import (
	"fmt"
	"math"
	"time"
)

const (
	protoTCP   = 6
	protoUDP   = 17
	protoICMP  = 1
	protoGRE   = 47
	protoESP   = 50
	protoICMP6 = 58
)

var units = []string{"B", "kB", "MB", "GB", "TB", "PB"}

func formatBytes(n uint64) string {
	value, unit := float64(n), 0
	for value >= 1000 && unit < len(units)-1 {
		value /= 1000
		unit++
	}

	if unit == 0 {
		return fmt.Sprintf("%d B", n)
	}

	if value >= 100 {
		return fmt.Sprintf("%.0f %s", value, units[unit])
	}

	return fmt.Sprintf("%.1f %s", value, units[unit])
}

func formatRate(bps float64) string {
	switch {
	case bps >= 1e9:
		return fmt.Sprintf("%.2f Gbit/s", bps/1e9)
	case bps >= 1e6:
		return fmt.Sprintf("%.1f Mbit/s", bps/1e6)
	case bps >= 1e3:
		return fmt.Sprintf("%.0f kbit/s", bps/1e3)
	default:
		return fmt.Sprintf("%.0f bit/s", bps)
	}
}

func change(current, previous uint64) (string, string) {
	if previous == 0 {
		return "", ""
	}

	delta := (float64(current) - float64(previous)) / float64(previous) * 100
	switch {
	case math.Abs(delta) < 1:
		return "about the same", ""
	case delta > 0:
		return fmt.Sprintf("+%.0f%% vs previous", delta), "up"
	default:
		return fmt.Sprintf("%.0f%% vs previous", delta), "down"
	}
}

func share(part, total uint64) float64 {
	if total == 0 {
		return 0
	}

	return float64(part) / float64(total)
}

func percentOf(part, total uint64) string {
	return fmt.Sprintf("%.0f%%", share(part, total)*100)
}

func protoName(proto uint8) string {
	switch proto {
	case protoTCP:
		return "tcp"
	case protoUDP:
		return "udp"
	case protoICMP:
		return "icmp"
	case protoICMP6:
		return "icmpv6"
	case protoGRE:
		return "gre"
	case protoESP:
		return "esp"
	default:
		return fmt.Sprintf("proto %d", proto)
	}
}

func formatDay(t time.Time) string {
	return t.Format("Mon 2 Jan 2006")
}

func formatStamp(t time.Time) string {
	return t.Format("2 Jan 2006 15:04 MST")
}

func ordinal(n int) string {
	if n%100 >= 11 && n%100 <= 13 {
		return fmt.Sprintf("%dth", n)
	}

	switch n % 10 {
	case 1:
		return fmt.Sprintf("%dst", n)
	case 2:
		return fmt.Sprintf("%dnd", n)
	case 3:
		return fmt.Sprintf("%drd", n)
	default:
		return fmt.Sprintf("%dth", n)
	}
}
