//go:build linux

package netlink

import (
	"github.com/ChevalRouting/routier/pkg/config"
	"github.com/ChevalRouting/routier/pkg/daemon/dhcpcd"
	"github.com/rs/zerolog/log"
)

func Reconcile(cfg *config.Config, dryRun bool) error {
	if err := reconcileLinks(cfg, dryRun); err != nil {
		return err
	}

	return ReconcileAddressesAndRoutes(cfg, dryRun)
}

func ReconcileAddressesAndRoutes(cfg *config.Config, dryRun bool) error {
	if err := reconcileAddrs(cfg, dryRun); err != nil {
		return err
	}

	if err := reconcileProxyNeighbors(cfg, dryRun); err != nil {
		log.Warn().Err(err).Msg("proxy neighbor reconcile")
	}

	if err := dhcpcd.Reconcile(cfg, dryRun); err != nil {
		return err
	}

	return reconcileRoutes(cfg, dryRun)
}
