package svc

import (
	"errors"
	"os"
	"path/filepath"
	"time"

	"github.com/ChevalRouting/routier/pkg/config"
	"github.com/rs/zerolog/log"
)

var bootFirewallPath = "/run/routier/boot.nft"

func LoadBootFirewall(content string) error {
	if _, err := runCombined([]string{"nft", "list", "table", "inet", "routier"}, 0); err == nil {
		return nil
	}

	if err := os.MkdirAll(filepath.Dir(bootFirewallPath), 0o755); err != nil {
		return err
	}

	if err := os.WriteFile(bootFirewallPath, []byte(content), 0o600); err != nil {
		return err
	}

	log.Info().Msg("load boot firewall")
	return runCmdOutput([]string{"nft", "-f", bootFirewallPath}, 0)
}

func bootFirewallActive() bool {
	_, err := os.Stat(bootFirewallPath)
	return err == nil
}

func clearBootFirewall() error {
	if err := os.Remove(bootFirewallPath); err != nil && !errors.Is(err, os.ErrNotExist) {
		return err
	}

	return nil
}

func WithdrawFailedBoot(cfg *config.Config) {
	if cfg.HA == nil || len(cfg.HA.VRRP) == 0 || !bootFirewallActive() {
		return
	}

	for _, name := range []string{"keepalived", "frr"} {
		log.Warn().Str("service", name).Msg("boot failed, stopping so the HA peer takes over")
		if err := runCmdOutput([]string{"rc-service", name, "stop"}, 90*time.Second); err != nil {
			log.Error().Err(err).Str("service", name).Msg("stop after failed boot")
		}
	}
}
