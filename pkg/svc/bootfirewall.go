package svc

import (
	"os"
	"path/filepath"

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
