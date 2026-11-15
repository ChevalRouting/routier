package nat

import (
	"context"
	"os/exec"
	"time"
)

func nat64Available(ctx context.Context) bool {
	if _, err := exec.LookPath("jool"); err != nil {
		return false
	}

	ctx, cancel := context.WithTimeout(ctx, 2*time.Second)
	defer cancel()

	return exec.CommandContext(ctx, "modinfo", "-F", "filename", "jool").Run() == nil
}
