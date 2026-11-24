package render

import "github.com/ChevalRouting/routier/pkg/config"

const bootVRRPRule = "meta l4proto 112 accept\n"

func BootFirewall() (string, error) {
	cfg, err := config.Default()
	if err != nil {
		return "", err
	}

	cfg.Nftables.Chains["input"].Rules += bootVRRPRule
	return renderRoutierTable(cfg)
}
