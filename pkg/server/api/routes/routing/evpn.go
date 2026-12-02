package routing

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/netip"
	"sort"
	"strconv"
	"strings"

	"github.com/ChevalRouting/routier/pkg/daemon/vtysh"
	"github.com/ChevalRouting/routier/pkg/types"
	"github.com/rs/zerolog/log"
)

const maxVNI = 1<<24 - 1

type frrArpCacheEntry struct {
	Type           string `json:"type"`
	State          string `json:"state"`
	MAC            string `json:"mac"`
	RemoteVTEP     string `json:"remoteVtep"`
	RemoteES       string `json:"remoteEs"`
	LocalSequence  uint32 `json:"localSequence"`
	RemoteSequence uint32 `json:"remoteSequence"`
	DefaultGateway bool   `json:"defaultGateway"`
	IsDuplicate    bool   `json:"isDuplicate"`
}

// @Summary  EVPN neighbor (ARP/ND) cache of a VNI from zebra
// @Description Local and remote neighbors zebra knows for the VNI, including inactive remote entries that are absent from the kernel neighbor table. A VNI that zebra does not know, or that has no neighbors, answers an empty list.
// @Tags routing
// @Produce json
// @Param vni query int true "VNI (1-16777215)" minimum(1) maximum(16777215)
// @Success 200 {object} types.Response[types.EVPNArpCacheResponse]
// @Failure 400 {object} types.Response[any]
// @Failure 502 {object} types.Response[any]
// @Security BearerAuth
// @Router /api/routing/evpn/arp-cache [get]
func EVPNArpCache(w http.ResponseWriter, r *http.Request) {
	vni, ok := parseVNI(r.URL.Query().Get("vni"))
	if !ok {
		types.Err(http.StatusBadRequest, "vni must be an integer between 1 and 16777215").Write(w)
		return
	}

	out, err := vtysh.EVPNArpCacheJSON(vni)
	if err != nil {
		types.Error(log.Logger, w, types.Wrap(http.StatusBadGateway, err, "failed to query EVPN ARP cache"))
		return
	}

	entries, err := parseEVPNArpCache(out)
	if err != nil {
		types.Error(log.Logger, w, types.Wrap(http.StatusBadGateway, err, "failed to parse EVPN ARP cache"))
		return
	}

	types.OK(w, types.EVPNArpCacheResponse{VNI: vni, Entries: entries})
}

func parseVNI(raw string) (uint32, bool) {
	n, err := strconv.ParseUint(raw, 10, 32)
	if err != nil || n < 1 || n > maxVNI {
		return 0, false
	}

	return uint32(n), true
}

func parseEVPNArpCache(out []byte) ([]types.EVPNArpCacheEntry, error) {
	entries := []types.EVPNArpCacheEntry{}
	if len(bytes.TrimSpace(out)) == 0 {
		return entries, nil
	}

	var table map[string]json.RawMessage
	if err := json.Unmarshal(out, &table); err != nil {
		return nil, err
	}

	for key, raw := range table {
		addr, err := netip.ParseAddr(key)
		if err != nil {
			continue
		}

		var row frrArpCacheEntry
		if err := json.Unmarshal(raw, &row); err != nil {
			continue
		}

		entry, ok := evpnArpCacheEntry(addr, row)
		if ok {
			entries = append(entries, entry)
		}
	}

	sort.Slice(entries, func(i, j int) bool { return lessEntryIP(entries[i].IP, entries[j].IP) })
	return entries, nil
}

func evpnArpCacheEntry(addr netip.Addr, row frrArpCacheEntry) (types.EVPNArpCacheEntry, bool) {
	kind := strings.ToLower(row.Type)
	if kind != "local" && kind != "remote" {
		return types.EVPNArpCacheEntry{}, false
	}

	state := "inactive"
	if strings.EqualFold(row.State, "active") {
		state = "active"
	}

	entry := types.EVPNArpCacheEntry{
		IP:             addr.String(),
		Type:           kind,
		State:          state,
		MAC:            strings.ToLower(row.MAC),
		LocalSeq:       row.LocalSequence,
		RemoteSeq:      row.RemoteSequence,
		DefaultGateway: row.DefaultGateway,
		Duplicate:      row.IsDuplicate,
	}
	if kind == "remote" {
		entry.VTEP = row.RemoteVTEP
		entry.ES = row.RemoteES
	}

	return entry, true
}

func lessEntryIP(a, b string) bool {
	return netip.MustParseAddr(a).Less(netip.MustParseAddr(b))
}
