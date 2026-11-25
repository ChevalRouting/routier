package managers

import (
	"context"

	"github.com/ChevalRouting/routier/pkg/config"
	"github.com/ChevalRouting/routier/pkg/friends"
	"github.com/ChevalRouting/routier/pkg/render"
	"github.com/ChevalRouting/routier/pkg/svc"
)

func BootFirewall() error {
	content, err := render.BootFirewall()
	if err != nil {
		return err
	}

	return svc.LoadBootFirewall(content)
}

func Boot(ctx context.Context, cfg *config.Config, vars map[string]friends.Vars) error {
	_, _ = ClearPending()

	if err := applyBoot(ctx, cfg, vars); err != nil {
		svc.WithdrawFailedBoot(cfg)
		return err
	}

	return nil
}

func applyBoot(ctx context.Context, cfg *config.Config, vars map[string]friends.Vars) error {
	outputs, err := render.All(cfg, render.WithFriends(vars))
	if err != nil {
		return err
	}

	_, _, err = ApplyConfig(ctx, cfg, outputs, ApplyOptions{
		ReloadAll: true,
		Source:    "boot",
	})
	return err
}
