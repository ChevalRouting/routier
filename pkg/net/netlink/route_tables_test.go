//go:build linux

package netlink

import (
	"testing"

	"github.com/ChevalRouting/routier/pkg/config"
	vnl "github.com/vishvananda/netlink"
	"golang.org/x/sys/unix"
)

func TestManagedRouteTablesIncludeVRFs(t *testing.T) {
	cfg := &config.Config{VRFs: map[string]*config.VRFConfig{"infra": {Table: 2110}, "empty": {}}}

	tables := managedRouteTables(cfg)
	if !tables[unix.RT_TABLE_MAIN] || !tables[2110] || len(tables) != 2 {
		t.Fatalf("tables = %v", tables)
	}
}

func TestKeepManagedRoutesDropsForeignTables(t *testing.T) {
	routes := []vnl.Route{{Table: unix.RT_TABLE_MAIN}, {Table: 2110}, {Table: 4242}}

	kept := keepManagedRoutes(routes, map[int]bool{unix.RT_TABLE_MAIN: true, 2110: true})
	if len(kept) != 2 || kept[0].Table != unix.RT_TABLE_MAIN || kept[1].Table != 2110 {
		t.Fatalf("kept = %+v", kept)
	}
}
